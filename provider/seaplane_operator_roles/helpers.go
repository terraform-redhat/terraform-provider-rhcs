// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
	public "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
)

// Tag constants applied to every operator role. Values match the rosa CLI
// and the seaplane IAM CFN template so `rosa list operator-roles` keeps
// working.
const (
	TagRedHatManaged      = "red-hat-managed"
	TagHypershiftPolicies = "rosa_hcp_policies"
	TagRolePrefix         = "rosa_role_prefix"
	TagManagedPolicies    = "rosa_managed_policies"
	TagDefinitionVersion  = "rosa_definition_version"
)

const discoveryName = "operator-roles"

const rolePrefixTag = TagRolePrefix

// roleDefinition is the discovery API's role spec.
type roleDefinition = public.OperatorRoleSpec

// stringList converts a Go string slice to Terraform string values.
func stringList(values []string) []types.String {
	if len(values) == 0 {
		return nil
	}
	result := make([]types.String, 0, len(values))
	for _, value := range values {
		result = append(result, types.StringValue(value))
	}
	return result
}

// isWorkerRole returns true when the spec is the worker instance role.
func isWorkerRole(spec public.OperatorRoleSpec) bool {
	return spec.Kind == public.OperatorRoleKindWorker
}

// roleTags returns the discovery tags applied to every role created from
// the definition set, including the applied definition version tag for
// drift detection (D6 reconciliation).
func roleTags(prefix, definitionVersion string) map[string]string {
	return map[string]string{
		TagRedHatManaged:     "true",
		TagHypershiftPolicies: "true",
		TagRolePrefix:        prefix,
		TagManagedPolicies:   "true",
		TagDefinitionVersion: definitionVersion,
	}
}

// roleName builds the full IAM role name for a prefix and suffix.
func roleName(prefix, suffix string) string {
	return prefix + "-" + suffix
}
