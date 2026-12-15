// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	public "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
)

type fakeIAMClient struct {
	accountID string
	partition string
	roles     map[string]*RoleSummary
	created   []string
	attached  map[string][]string
	tagged    map[string]map[string]string
}

func newFakeIAMClient() *fakeIAMClient {
	return &fakeIAMClient{
		accountID: "123456789012",
		partition: "aws",
		roles:     map[string]*RoleSummary{},
		attached:  map[string][]string{},
		tagged:    map[string]map[string]string{},
	}
}

func (f *fakeIAMClient) CallerIdentity(_ context.Context) (string, string, string, error) {
	return f.accountID, f.partition, fmt.Sprintf("arn:%s:iam::%s:user/test", f.partition, f.accountID), nil
}
func (f *fakeIAMClient) GetRole(_ context.Context, name string) (*RoleSummary, error) {
	if r, ok := f.roles[name]; ok {
		cp := *r
		return &cp, nil
	}
	return nil, nil
}
func (f *fakeIAMClient) CreateRole(_ context.Context, name, trustPolicy, permissionsBoundary string, tags map[string]string) (string, error) {
	arn := fmt.Sprintf("arn:%s:iam::%s:role/%s", f.partition, f.accountID, name)
	f.roles[name] = &RoleSummary{Name: name, ARN: arn, TrustPolicy: trustPolicy, Tags: tags, PermissionsBound: permissionsBoundary}
	f.created = append(f.created, name)
	return arn, nil
}
func (f *fakeIAMClient) UpdateTrustPolicy(_ context.Context, name, trustPolicy string) error {
	f.roles[name].TrustPolicy = trustPolicy
	return nil
}
func (f *fakeIAMClient) UpdatePermissionsBoundary(_ context.Context, name, permissionsBoundary string) error {
	f.roles[name].PermissionsBound = permissionsBoundary
	return nil
}
func (f *fakeIAMClient) TagRole(_ context.Context, name string, tags map[string]string) error {
	if f.roles[name].Tags == nil {
		f.roles[name].Tags = map[string]string{}
	}
	for k, v := range tags {
		f.roles[name].Tags[k] = v
	}
	return nil
}
func (f *fakeIAMClient) AttachPolicy(_ context.Context, roleName, policyARN string) error {
	f.attached[roleName] = append(f.attached[roleName], policyARN)
	return nil
}
func (f *fakeIAMClient) DetachPolicy(_ context.Context, _, _ string) error { return nil }
func (f *fakeIAMClient) EnsureInstanceProfile(_ context.Context, _, _ string, _ map[string]string) error {
	return nil
}
func (f *fakeIAMClient) DeleteInstanceProfile(_ context.Context, _, _ string) error { return nil }
func (f *fakeIAMClient) DeleteRole(_ context.Context, name string) error {
	delete(f.roles, name)
	return nil
}
func (f *fakeIAMClient) ListRolesByPrefix(_ context.Context, prefix string) ([]RoleSummary, error) {
	return nil, nil
}

func TestResolveDesiredFromDiscovery(t *testing.T) {
	specs := []public.RoleSpec{
		{Name: "ingress", ServiceAccounts: []string{"system:serviceaccount:openshift-ingress-operator:ingress-operator"}, ManagedPolicyArns: []string{"arn:aws:iam::aws:policy/service-role/ROSAIngressOperatorPolicy"}, Kind: public.RoleKindOperatorRole, Description: "ingress"},
		{Name: "ROSA-Worker-Role", ManagedPolicyArns: []string{"arn:aws:iam::aws:policy/service-role/ROSAWorkerInstancePolicy"}, Kind: public.RoleKindWorker, Description: "worker"},
	}
	desired, err := resolveDesired(specs, "0.1.0", "test-prefix", "123456789012", "aws", "https://oidc.example.com/abcd")
	if err != nil {
		t.Fatalf("resolveDesired: %v", err)
	}
	if len(desired) != 2 {
		t.Fatalf("expected 2 roles, got %d", len(desired))
	}
	if desired[0].Name != "test-prefix-ingress" || desired[0].IsWorkerRole {
		t.Fatalf("unexpected first role: %+v", desired[0])
	}
	if !desired[1].IsWorkerRole || desired[1].Name != "test-prefix-ROSA-Worker-Role" {
		t.Fatalf("unexpected worker role: %+v", desired[1])
	}
}

func TestPlanReconcileCreate(t *testing.T) {
	specs := []public.RoleSpec{
		{Name: "ingress", ServiceAccounts: []string{"system:serviceaccount:openshift-ingress-operator:ingress-operator"}, ManagedPolicyArns: []string{"arn:aws:iam::aws:policy/service-role/ROSAIngressOperatorPolicy"}, Kind: public.RoleKindOperatorRole},
	}
	desired, _ := resolveDesired(specs, "0.1.0", "my-prefix", "123456789012", "aws", "https://oidc.example.com/abcd")
	actions := planReconcile(desired[0], nil, "my-prefix", "0.1.0")
	if !actions.CreateRole || len(actions.AttachPolicies) != 1 {
		t.Fatalf("expected create with 1 attach, got %+v", actions)
	}
}

func TestResourceModelFields(t *testing.T) {
	// Smoke test that the resource model has the expected fields for TF schema.
	m := ResourceModel{
		OperatorRolesPrefix: types.StringValue("my-prefix"),
		OIDCIssuerURL:       types.StringValue("https://oidc.example.com/abcd"),
	}
	if m.OperatorRolesPrefix.ValueString() != "my-prefix" {
		t.Fatalf("unexpected prefix")
	}
}

func TestOperatorAndWorkerRolesFiltersInstaller(t *testing.T) {
	discovery := &public.RoleDiscovery{}
	discovery.Spec.Version = "0.3.1"
	discovery.Spec.Roles = []public.RoleSpec{
		{Name: "ingress", Kind: public.RoleKindOperatorRole},
		{Name: "ROSA-Worker-Role", Kind: public.RoleKindWorker},
		{Name: "rosa-installer", Kind: public.RoleKindInstaller},
	}
	roles := operatorAndWorkerRoles(discovery)
	if len(roles) != 2 {
		t.Fatalf("expected 2 operator/worker roles, got %d: %+v", len(roles), roles)
	}
	for _, role := range roles {
		if role.Kind == public.RoleKindInstaller {
			t.Fatalf("installer role should have been filtered out: %+v", role)
		}
	}
}
