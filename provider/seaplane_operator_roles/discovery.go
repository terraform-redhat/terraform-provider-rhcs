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
// OperatorRoleDiscovery singleton. This is the single source of truth —
// no per-client hardcoding.
func fetchDiscovery(ctx context.Context, seaplaneClient *seaplane.Clientset) (*public.OperatorRoleDiscovery, error) {
	if seaplaneClient == nil {
		return nil, fmt.Errorf("seaplane client not initialized — seaplane_url must be set in the provider configuration")
	}
	discovery, err := seaplaneClient.SeaplaneV1alpha1().OperatorRoleDiscoveries().Get(ctx, discoveryName, platform.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get operator role discovery from platform: %w", err)
	}
	if len(discovery.Spec.Roles) == 0 {
		return nil, fmt.Errorf("operator role discovery returned no roles (version %s) — platform misconfiguration", discovery.Spec.Version)
	}
	return discovery, nil
}
