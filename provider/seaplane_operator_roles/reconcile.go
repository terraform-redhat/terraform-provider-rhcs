// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"fmt"

	public "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
)

// desiredRole is the resolved desired state for a single operator role.
type desiredRole struct {
	Spec         public.OperatorRoleSpec
	Name         string
	TrustPolicy  string
	PolicyARNs   []string
	IsWorkerRole bool
}

// resolveDesired renders the full desired role set for a prefix from the
// discovery definition set. Trust policies are built from the discovery's
// service-account subjects and the OIDC issuer URL — never hand-written JSON.
func resolveDesired(specs []public.OperatorRoleSpec, definitionVersion, prefix, accountID, partition, issuerURL string) ([]desiredRole, error) {
	roles := make([]desiredRole, 0, len(specs))
	for _, spec := range specs {
		name := roleName(prefix, spec.Name)
		var trustPolicy string
		if isWorkerRole(spec) {
			trustPolicy = buildEC2TrustPolicy()
		} else {
			var err error
			trustPolicy, err = buildWebIdentityTrustPolicy(partition, accountID, issuerURL, spec)
			if err != nil {
				return nil, fmt.Errorf("building trust policy for role %q: %w", name, err)
			}
		}
		roles = append(roles, desiredRole{
			Spec:         spec,
			Name:         name,
			TrustPolicy:  trustPolicy,
			PolicyARNs:   spec.ManagedPolicyArns,
			IsWorkerRole: isWorkerRole(spec),
		})
	}
	return roles, nil
}

// reconcileActions is the set of repairs the provider performs on refresh to
// converge observed AWS state with the resolved definition set.
type reconcileActions struct {
	CreateRole            bool
	UpdateTrustPolicy     bool
	AttachPolicies        []string
	UpdateTags            map[string]string
	EnsureInstanceProfile bool
	ForeignRole           bool
}

// planReconcile diffs one observed role against its desired state and returns
// the repair actions. observed may be nil (role missing in AWS).
func planReconcile(role desiredRole, observed *RoleSummary, prefix, definitionVersion string) reconcileActions {
	actions := reconcileActions{}
	if observed == nil {
		actions.CreateRole = true
		actions.AttachPolicies = append(actions.AttachPolicies, role.PolicyARNs...)
		return actions
	}
	if tagged, ok := observed.Tags[TagRolePrefix]; ok && tagged != prefix {
		actions.ForeignRole = true
		return actions
	}
	if normalizePolicyDoc(observed.TrustPolicy) != normalizePolicyDoc(role.TrustPolicy) {
		actions.UpdateTrustPolicy = true
	}
	attached := make(map[string]bool, len(observed.AttachedPolicies))
	for _, policy := range observed.AttachedPolicies {
		attached[policy.ARN] = true
	}
	for _, policyARN := range role.PolicyARNs {
		if !attached[policyARN] {
			actions.AttachPolicies = append(actions.AttachPolicies, policyARN)
		}
	}
	expectedTags := roleTags(prefix, definitionVersion)
	updateTags := map[string]string{}
	for key, value := range expectedTags {
		if observed.Tags[key] != value {
			updateTags[key] = value
		}
	}
	actions.UpdateTags = updateTags
	if role.IsWorkerRole {
		for _, profile := range observed.InstanceProfiles {
			if profile.Name == role.Name {
				return actions
			}
		}
		actions.EnsureInstanceProfile = true
	}
	return actions
}

func normalizePolicyDoc(doc string) string {
	out := make([]byte, 0, len(doc))
	for i := 0; i < len(doc); i++ {
		c := doc[i]
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
