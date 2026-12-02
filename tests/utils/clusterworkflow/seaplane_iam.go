// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
	seaplane "github.com/openshift-online/rosa-seaplane-api/clientset"
	spplatform "github.com/openshift-online/rosa-seaplane-api/clientset/platform"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/log"
)

var seaplaneOIDCProviderARNRE = regexp.MustCompile(`arn:[^"]+:iam::\d+:oidc-provider/[^"]+`)

// ensureSeaplaneOperatorRoleTrustForIssuer reconciles the Seaplane operator
// roles with the OIDC issuer that the current cluster will use. The Terraform
// IAM manifest can return EntityAlreadyExists when roles survive a cluster
// recreate but the IAM workspace state does not. In that case the roles keep
// trusting the old OIDC provider, CAPA cannot assume the node-pool-management
// role, and every nodepool remains in Provisioning until the test's 45-minute
// wait expires. Updating the trust in place is idempotent and lets the cluster
// creation path self-heal those reused roles.
//
// This runs outside Terraform and is deliberately inert on the normal path:
// iamService.Apply has just written assume_role_policy from the same issuer, so
// the expected provider ARN is already present and no UpdateAssumeRolePolicy
// call is made. It only rewrites roles that the IAM workspace does not own (the
// EntityAlreadyExists case), where there is no Terraform state entry to drift.
// When a role is in state, the rewrite targets exactly the ARN and :sub/:aud
// keys the module generates for the same oidc_issuer_url, so a later apply
// converges to the same document instead of conflicting; if that workspace was
// applied with a different issuer, the apply is the source of truth and
// restores its own policy.
func ensureSeaplaneOperatorRoleTrustForIssuer(ctx context.Context, operatorRolesPrefix, issuerURL string) error {
	if operatorRolesPrefix == "" {
		return fmt.Errorf("operator roles prefix is required")
	}
	suffixes := exec.SeaplaneOperatorRoleSuffixes()
	roleNames := make([]string, 0, len(suffixes))
	for _, suffix := range suffixes {
		roleNames = append(roleNames, operatorRolesPrefix+suffix)
	}
	return ensureSeaplaneOperatorRoleTrust(ctx, roleNames, issuerURL)
}

// ensureSeaplaneOperatorRoleTrustForCluster reconciles a reused cluster's
// operator roles with the OIDC issuer exposed by the cluster. This is the
// fast preflight for clusters that already exist in Terraform state, where
// NewSeaplaneCluster is not called again. Like the issuer variant it is a no-op
// when the roles already trust the expected provider, and it only repairs roles
// left on a stale issuer.
func ensureSeaplaneOperatorRoleTrustForCluster(
	ctx context.Context,
	client *seaplane.Clientset,
	cluster *v1alpha1.Cluster,
) error {
	if cluster == nil {
		return fmt.Errorf("cluster is required")
	}
	issuerURL, err := seaplaneClusterOIDCIssuerURL(ctx, client, cluster)
	if err != nil {
		return err
	}
	awsPlatform := cluster.Spec.HostedCluster.Platform.AWS
	if awsPlatform == nil {
		return fmt.Errorf("seaplane cluster %q has no AWS platform configuration", cluster.Name)
	}
	roleARNs := []string{
		awsPlatform.RolesRef.IngressARN,
		awsPlatform.RolesRef.ImageRegistryARN,
		awsPlatform.RolesRef.StorageARN,
		awsPlatform.RolesRef.NetworkARN,
		awsPlatform.RolesRef.KubeCloudControllerARN,
		awsPlatform.RolesRef.NodePoolManagementARN,
		awsPlatform.RolesRef.ControlPlaneOperatorARN,
	}
	roleNames := make([]string, 0, len(roleARNs))
	for _, roleARN := range roleARNs {
		if roleARN == "" {
			continue
		}
		_, _, roleName, err := awsIAMIdentityFromRoleARN(roleARN)
		if err != nil {
			return fmt.Errorf("cluster %q: %w", cluster.Name, err)
		}
		roleNames = append(roleNames, roleName)
	}
	if len(roleNames) == 0 {
		return fmt.Errorf("seaplane cluster %q exposes no operator role ARNs", cluster.Name)
	}
	return ensureSeaplaneOperatorRoleTrust(ctx, roleNames, issuerURL)
}

// seaplaneClusterOIDCIssuerURL returns the issuer URL for the cluster's bound
// OIDC config. Some API responses populate hostedCluster.issuerURL directly;
// others only expose the OidcConfig UID, so fall back to the OidcConfig object
// (or the conventional <cluster>.oidc managed-config name).
func seaplaneClusterOIDCIssuerURL(
	ctx context.Context,
	client *seaplane.Clientset,
	cluster *v1alpha1.Cluster,
) (string, error) {
	if cluster == nil {
		return "", fmt.Errorf("cluster is required")
	}
	if issuerURL := strings.TrimSpace(cluster.Spec.HostedCluster.IssuerURL); issuerURL != "" {
		return issuerURL, nil
	}
	if client == nil {
		return "", fmt.Errorf("seaplane cluster %q does not expose an OIDC issuer URL", cluster.Name)
	}
	oidcConfigs := client.SeaplaneV1alpha1().OidcConfigs()
	if cluster.Spec.OidcConfigID != "" {
		listed, err := oidcConfigs.List(ctx, spplatform.ListOptions{Limit: 100})
		if err == nil {
			for i := range listed.Items {
				config := &listed.Items[i]
				if string(config.UID) != cluster.Spec.OidcConfigID {
					continue
				}
				if issuerURL := strings.TrimSpace(config.Spec.IssuerUrl); issuerURL != "" {
					return issuerURL, nil
				}
			}
		}
	}
	config, err := oidcConfigs.Get(ctx, cluster.Name+".oidc", spplatform.GetOptions{})
	if err == nil {
		if issuerURL := strings.TrimSpace(config.Spec.IssuerUrl); issuerURL != "" {
			return issuerURL, nil
		}
	}
	return "", fmt.Errorf("seaplane cluster %q does not expose an OIDC issuer URL", cluster.Name)
}

func ensureSeaplaneOperatorRoleTrust(ctx context.Context, roleNames []string, issuerURL string) error {
	if len(roleNames) == 0 {
		return fmt.Errorf("no operator roles to verify")
	}
	issuerURL = strings.TrimSuffix(strings.TrimSpace(issuerURL), "/")
	providerPath := strings.TrimPrefix(issuerURL, "https://")
	if providerPath == issuerURL || providerPath == "" {
		return fmt.Errorf("OIDC issuer URL %q must start with https://", issuerURL)
	}

	awsConfig, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("load AWS config: %w", err)
	}
	client := iam.NewFromConfig(awsConfig)

	firstRole, err := client.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(roleNames[0])})
	if err != nil {
		return fmt.Errorf("get IAM role %q: %w", roleNames[0], err)
	}
	expectedProviderARN, err := oidcProviderARNForRole(aws.ToString(firstRole.Role.Arn), providerPath)
	if err != nil {
		return err
	}
	if _, err := client.GetOpenIDConnectProvider(ctx, &iam.GetOpenIDConnectProviderInput{
		OpenIDConnectProviderArn: aws.String(expectedProviderARN),
	}); err != nil {
		return fmt.Errorf(
			"OIDC provider %q required by issuer %q is missing; re-apply the Seaplane IAM roles: %w",
			expectedProviderARN,
			issuerURL,
			err,
		)
	}

	for _, roleName := range roleNames {
		if err := ensureIAMRoleTrustsOIDCProvider(ctx, client, roleName, providerPath); err != nil {
			return err
		}
	}
	return nil
}

// ensureIAMRoleTrustsOIDCProvider is a no-op when roleName already trusts
// providerPath. Otherwise it rewrites only the federated provider ARN and the
// matching :sub/:aud condition keys — the same shape the IAM Terraform manifest
// produces for that issuer — so this stays a repair for roles the IAM workspace
// does not track rather than a second source of truth.
func ensureIAMRoleTrustsOIDCProvider(ctx context.Context, client *iam.Client, roleName, providerPath string) error {
	role, err := client.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("get IAM role %q: %w", roleName, err)
	}
	expectedProviderARN, err := oidcProviderARNForRole(aws.ToString(role.Role.Arn), providerPath)
	if err != nil {
		return err
	}
	document := aws.ToString(role.Role.AssumeRolePolicyDocument)
	matches, providers, err := trustPolicyReferencesProvider(document, expectedProviderARN)
	if err != nil {
		return fmt.Errorf("parse trust policy for IAM role %q: %w", roleName, err)
	}
	if matches {
		return nil
	}

	updated, changed, err := rewriteTrustPolicyForOIDCProvider(document, expectedProviderARN, providerPath)
	if err != nil {
		return fmt.Errorf("rewrite trust policy for IAM role %q: %w", roleName, err)
	}
	if !changed {
		return fmt.Errorf(
			"IAM role %q trust policy references %v, expected %q; re-apply the Seaplane IAM roles",
			roleName,
			providers,
			expectedProviderARN,
		)
	}
	if _, err := client.UpdateAssumeRolePolicy(ctx, &iam.UpdateAssumeRolePolicyInput{
		RoleName:       aws.String(roleName),
		PolicyDocument: aws.String(updated),
	}); err != nil {
		return fmt.Errorf("update OIDC trust for IAM role %q: %w", roleName, err)
	}
	log.Logger.Infof("Updated OIDC trust for IAM role %q: %v -> %s", roleName, providers, expectedProviderARN)
	return nil
}

func oidcProviderARNForRole(roleARN, providerPath string) (string, error) {
	accountID, partition, _, err := awsIAMIdentityFromRoleARN(roleARN)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("arn:%s:iam::%s:oidc-provider/%s", partition, accountID, providerPath), nil
}

func awsIAMIdentityFromRoleARN(roleARN string) (accountID, partition, roleName string, err error) {
	parts := strings.Split(roleARN, ":")
	if len(parts) < 6 || parts[0] != "arn" || parts[1] == "" || parts[2] != "iam" || parts[4] == "" || parts[5] == "" {
		return "", "", "", fmt.Errorf("invalid IAM role ARN %q", roleARN)
	}
	partition = parts[1]
	accountID = parts[4]
	roleName = parts[5]
	if idx := strings.LastIndex(roleName, "/"); idx >= 0 {
		roleName = roleName[idx+1:]
	}
	if roleName == "" {
		return "", "", "", fmt.Errorf("invalid IAM role ARN %q", roleARN)
	}
	return accountID, partition, roleName, nil
}

func trustPolicyReferencesProvider(document, expectedARN string) (bool, []string, error) {
	providers, err := oidcProviderARNsFromTrustPolicy(document)
	if err != nil {
		return false, nil, err
	}
	for _, provider := range providers {
		if provider == expectedARN {
			return true, providers, nil
		}
	}
	return false, providers, nil
}

func oidcProviderARNsFromTrustPolicy(document string) ([]string, error) {
	decoded, err := url.QueryUnescape(document)
	if err != nil {
		return nil, err
	}
	matches := seaplaneOIDCProviderARNRE.FindAllString(decoded, -1)
	sort.Strings(matches)
	return slices.Compact(matches), nil
}

// rewriteTrustPolicyForOIDCProvider replaces the old federated OIDC provider
// ARN and the matching :sub/:aud condition keys while preserving the service
// account subjects. It returns changed=false when the policy has no OIDC
// provider principal to rewrite.
func rewriteTrustPolicyForOIDCProvider(document, expectedARN, providerPath string) (string, bool, error) {
	decoded, err := url.QueryUnescape(document)
	if err != nil {
		return "", false, err
	}
	var policy map[string]any
	if err := json.Unmarshal([]byte(decoded), &policy); err != nil {
		return "", false, err
	}
	statements, ok := policy["Statement"].([]any)
	if !ok {
		return "", false, fmt.Errorf("trust policy has no Statement array")
	}

	changed := false
	for _, rawStatement := range statements {
		statement, ok := rawStatement.(map[string]any)
		if !ok {
			continue
		}
		if principal, ok := statement["Principal"].(map[string]any); ok {
			switch federated := principal["Federated"].(type) {
			case string:
				if strings.Contains(federated, ":oidc-provider/") && federated != expectedARN {
					principal["Federated"] = expectedARN
					changed = true
				}
			case []any:
				for i, raw := range federated {
					provider, ok := raw.(string)
					if ok && strings.Contains(provider, ":oidc-provider/") && provider != expectedARN {
						federated[i] = expectedARN
						changed = true
					}
				}
			}
		}
		conditions, ok := statement["Condition"].(map[string]any)
		if !ok {
			continue
		}
		for operator, rawCondition := range conditions {
			condition, ok := rawCondition.(map[string]any)
			if !ok {
				continue
			}
			keys := make([]string, 0, len(condition))
			for key := range condition {
				keys = append(keys, key)
			}
			for _, key := range keys {
				separator := strings.LastIndex(key, ":")
				if separator <= 0 {
					continue
				}
				suffix := key[separator:]
				if suffix != ":sub" && suffix != ":aud" {
					continue
				}
				if key[:separator] == providerPath {
					continue
				}
				condition[providerPath+suffix] = condition[key]
				delete(condition, key)
				changed = true
			}
			conditions[operator] = condition
		}
	}
	if !changed {
		return "", false, nil
	}
	updated, err := json.Marshal(policy)
	if err != nil {
		return "", false, err
	}
	return string(updated), true, nil
}
