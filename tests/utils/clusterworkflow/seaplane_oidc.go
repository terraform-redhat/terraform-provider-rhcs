// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"strings"

	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
)

func isSeaplaneOIDCAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "already exists") ||
		strings.Contains(message, "referenced by clusters") ||
		strings.Contains(message, "delete-003") ||
		strings.Contains(message, "failed to delete oidcconfig")
}

func seaplaneOIDCConfigOutput(existing *v1alpha1.OidcConfig) *exec.SeaplaneOidcConfigOutput {
	return &exec.SeaplaneOidcConfigOutput{
		OidcConfigID: string(existing.UID),
		Name:         existing.Name,
		IssuerURL:    existing.Spec.IssuerUrl,
		Phase:        string(existing.Status.Phase),
		Thumbprint:   existing.Status.Thumbprint,
	}
}
