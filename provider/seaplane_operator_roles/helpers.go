// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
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

const rolePrefixTag = TagRolePrefix

// Attribute names shared between the resource schema, the data source
// schema, and rolesObjectType. Declared as constants to keep goconst happy
// and to guarantee the three stay in sync.
const (
	attrName              = "name"
	attrSuffix            = "suffix"
	attrARN               = "arn"
	attrIsWorkerRole      = "is_worker_role"
	attrServiceAccounts   = "service_accounts"
	attrManagedPolicyARNs = "managed_policy_arns"
	attrTrustPolicy       = "trust_policy"
)

// tagValueTrue is the string value used for boolean IAM role tags and for
// the IS_TEST flag set by the subsystem Terraform runner.
const tagValueTrue = "true"

// rolesObjectType mirrors the nested object schema of the computed "roles"
// attribute. It is needed to convert the resolved []RoleModel into a
// types.List, which (unlike a plain slice) can hold unknown values at plan
// time.
var rolesObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	attrName:              types.StringType,
	attrSuffix:            types.StringType,
	attrARN:               types.StringType,
	attrIsWorkerRole:      types.BoolType,
	attrServiceAccounts:   types.ListType{ElemType: types.StringType},
	attrManagedPolicyARNs: types.ListType{ElemType: types.StringType},
	attrTrustPolicy:       types.StringType,
}}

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
func isWorkerRole(spec public.RoleSpec) bool {
	return spec.Kind == public.RoleKindWorker
}

// operatorAndWorkerRoles filters the discovery set to the role kinds this
// resource manages. Installer roles are provisioned by separate setup and
// must not be created here (mirrors the rosa CLI behaviour).
func operatorAndWorkerRoles(discovery *public.RoleDiscovery) []public.RoleSpec {
	roles := make([]public.RoleSpec, 0, len(discovery.Spec.Roles))
	for _, role := range discovery.Spec.Roles {
		if role.Kind != public.RoleKindOperatorRole && role.Kind != public.RoleKindWorker {
			continue
		}
		roles = append(roles, role)
	}
	return roles
}

// roleTags returns the discovery tags applied to every role created from
// the definition set, including the applied definition version tag for
// drift detection (D6 reconciliation).
func roleTags(prefix, definitionVersion string) map[string]string {
	return map[string]string{
		TagRedHatManaged:      tagValueTrue,
		TagHypershiftPolicies: tagValueTrue,
		TagRolePrefix:         prefix,
		TagManagedPolicies:    tagValueTrue,
		TagDefinitionVersion:  definitionVersion,
	}
}

// roleName builds the full IAM role name for a prefix and suffix.
func roleName(prefix, suffix string) string {
	return prefix + "-" + suffix
}
