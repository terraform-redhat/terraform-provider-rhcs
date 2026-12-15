// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// NewInMemoryIAMClient returns an in-memory IAMRoleClient. It is selected by
// newClient when the provider runs under the subsystem test runner
// (IS_TEST=true), the same switch used by the htpasswd and cluster
// resources, so plan/apply tests exercise the full reconcile flow without
// calling AWS.
func NewInMemoryIAMClient() IAMRoleClient {
	return &inMemoryIAMClient{
		accountID: "123456789012",
		roles:     map[string]*fakeRole{},
	}
}

// inMemoryIAMClient implements IAMRoleClient with in-memory storage. It is
// process-local: each Terraform invocation gets a fresh, empty role set,
// which the reconcile-on-read apply() re-materializes from the discovery
// document — mirroring how a real AWS account converges back to the
// desired state.
type inMemoryIAMClient struct {
	mu        sync.Mutex
	accountID string
	roles     map[string]*fakeRole
}

type fakeRole struct {
	trustPolicy         string
	permissionsBoundary string
	tags                map[string]string
	policies            map[string]bool
	instanceProfiles    map[string]bool
}

func (c *inMemoryIAMClient) roleARN(name string) string {
	return fmt.Sprintf("arn:aws:iam::%s:role/%s", c.accountID, name)
}

func (c *inMemoryIAMClient) CallerIdentity(context.Context) (string, string, string, error) {
	return c.accountID, "aws", "arn:aws:iam::" + c.accountID + ":user/subsystem-test", nil
}

func (c *inMemoryIAMClient) GetRole(_ context.Context, name string) (*RoleSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	role, ok := c.roles[name]
	if !ok {
		return nil, nil
	}
	return c.summary(name, role), nil
}

func (c *inMemoryIAMClient) CreateRole(
	_ context.Context, name, trustPolicy, permissionsBoundary string, tags map[string]string,
) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.roles[name]; ok {
		return "", fmt.Errorf("fake IAM: role %q already exists", name)
	}
	c.roles[name] = &fakeRole{
		trustPolicy:         trustPolicy,
		permissionsBoundary: permissionsBoundary,
		tags:                copyStringMap(tags),
		policies:            map[string]bool{},
		instanceProfiles:    map[string]bool{},
	}
	return c.roleARN(name), nil
}

func (c *inMemoryIAMClient) UpdateTrustPolicy(_ context.Context, name, trustPolicy string) error {
	return c.mutate(name, func(role *fakeRole) { role.trustPolicy = trustPolicy })
}

func (c *inMemoryIAMClient) UpdatePermissionsBoundary(_ context.Context, name, permissionsBoundary string) error {
	return c.mutate(name, func(role *fakeRole) { role.permissionsBoundary = permissionsBoundary })
}

func (c *inMemoryIAMClient) TagRole(_ context.Context, name string, tags map[string]string) error {
	return c.mutate(name, func(role *fakeRole) {
		for key, value := range tags {
			role.tags[key] = value
		}
	})
}

func (c *inMemoryIAMClient) AttachPolicy(_ context.Context, roleName, policyARN string) error {
	return c.mutate(roleName, func(role *fakeRole) { role.policies[policyARN] = true })
}

func (c *inMemoryIAMClient) DetachPolicy(_ context.Context, roleName, policyARN string) error {
	return c.mutate(roleName, func(role *fakeRole) { delete(role.policies, policyARN) })
}

func (c *inMemoryIAMClient) EnsureInstanceProfile(
	_ context.Context, roleName, instanceProfileName string, _ map[string]string,
) error {
	return c.mutate(roleName, func(role *fakeRole) { role.instanceProfiles[instanceProfileName] = true })
}

func (c *inMemoryIAMClient) DeleteInstanceProfile(_ context.Context, roleName, instanceProfileName string) error {
	return c.mutate(roleName, func(role *fakeRole) { delete(role.instanceProfiles, instanceProfileName) })
}

func (c *inMemoryIAMClient) DeleteRole(_ context.Context, name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.roles, name)
	return nil
}

func (c *inMemoryIAMClient) ListRolesByPrefix(_ context.Context, prefix string) ([]RoleSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []RoleSummary
	for name, role := range c.roles {
		if strings.HasPrefix(name, prefix+"-") {
			out = append(out, *c.summary(name, role))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// summary renders the deterministic RoleSummary for a stored role.
// Attached policies and instance profiles are sorted so assertions and
// reconcile diffs are stable.
func (c *inMemoryIAMClient) summary(name string, role *fakeRole) *RoleSummary {
	policyARNs := make([]string, 0, len(role.policies))
	for arn := range role.policies {
		policyARNs = append(policyARNs, arn)
	}
	sort.Strings(policyARNs)
	attached := make([]AttachedPolicy, 0, len(policyARNs))
	for _, arn := range policyARNs {
		attached = append(attached, AttachedPolicy{ARN: arn, Name: arn})
	}

	profileNames := make([]string, 0, len(role.instanceProfiles))
	for profile := range role.instanceProfiles {
		profileNames = append(profileNames, profile)
	}
	sort.Strings(profileNames)
	profiles := make([]InstanceProfileSummary, 0, len(profileNames))
	for _, profile := range profileNames {
		profiles = append(profiles, InstanceProfileSummary{
			Name: profile,
			ARN:  fmt.Sprintf("arn:aws:iam::%s:instance-profile/%s", c.accountID, profile),
		})
	}

	return &RoleSummary{
		Name:             name,
		ARN:              c.roleARN(name),
		TrustPolicy:      role.trustPolicy,
		Tags:             copyStringMap(role.tags),
		AttachedPolicies: attached,
		InstanceProfiles: profiles,
		PermissionsBound: role.permissionsBoundary,
	}
}

// mutate applies f to the stored role, erroring when it does not exist.
func (c *inMemoryIAMClient) mutate(name string, f func(*fakeRole)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	role, ok := c.roles[name]
	if !ok {
		return fmt.Errorf("fake IAM: role %q not found", name)
	}
	f(role)
	return nil
}

func copyStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
