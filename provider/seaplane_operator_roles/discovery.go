// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"context"
	"fmt"

	public "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
	seaplane "github.com/openshift-online/rosa-seaplane-api/clientset"
	"github.com/openshift-online/rosa-seaplane-api/clientset/platform"
)

// fetchDiscovery reads the canonical definition set from the platform's
// RoleDiscovery endpoint (seaplane_discovery/role_policy_mapping). This is
// the single source of truth — no per-client hardcoding. The list must
// contain exactly one discovery document; roles outside the operator/worker
// kinds (e.g. installer roles, handled by separate setup) are filtered out.
func fetchDiscovery(ctx context.Context, seaplaneClient *seaplane.Clientset) (*public.RoleDiscovery, error) {
	if seaplaneClient == nil {
		return nil, fmt.Errorf("seaplane client not initialized — seaplane_url must be set in the provider configuration")
	}
	discoveries, err := seaplaneClient.SeaplaneV1alpha1().RoleDiscoveries().List(ctx, platform.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list role discoveries from platform: %w", err)
	}
	if len(discoveries.Items) != 1 {
		return nil, fmt.Errorf("expected one role discovery from platform, got %d", len(discoveries.Items))
	}
	discovery := &discoveries.Items[0]
	discovery.Spec.Roles = operatorAndWorkerRoles(discovery)
	if len(discovery.Spec.Roles) == 0 {
		return nil, fmt.Errorf(
			"operator role discovery returned no roles (version %s) — platform misconfiguration",
			discovery.Spec.Version)
	}
	return discovery, nil
}
