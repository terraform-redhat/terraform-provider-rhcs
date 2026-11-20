// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"encoding/json"
	"net/url"
	"testing"
)

const (
	testOldOIDCProvider = "arn:aws:iam::123456789012:oidc-provider/d1xm12du3yx4ve.cloudfront.net/ada820a039104189bad9189a582bcbea"
	testNewOIDCProvider = "arn:aws:iam::123456789012:oidc-provider/d1xm12du3yx4ve.cloudfront.net/de385fe836fa4fbbbf1b229456f19adf"
	testOIDCPath        = "d1xm12du3yx4ve.cloudfront.net/de385fe836fa4fbbbf1b229456f19adf"
)

func TestAWSIAMIdentityFromRoleARN(t *testing.T) {
	tests := []struct {
		name          string
		roleARN       string
		wantAccountID string
		wantPartition string
		wantRoleName  string
		wantErr       bool
	}{
		{
			name:          "standard role",
			roleARN:       "arn:aws:iam::123456789012:role/sp-basic-node-pool-management",
			wantAccountID: "123456789012",
			wantPartition: "aws",
			wantRoleName:  "sp-basic-node-pool-management",
		},
		{
			name:          "role with path",
			roleARN:       "arn:aws-us-gov:iam::123456789012:role/team/sp-basic-node-pool-management",
			wantAccountID: "123456789012",
			wantPartition: "aws-us-gov",
			wantRoleName:  "sp-basic-node-pool-management",
		},
		{name: "not an arn", roleARN: "sp-basic-node-pool-management", wantErr: true},
		{name: "not an iam role", roleARN: "arn:aws:s3:::bucket", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accountID, partition, roleName, err := awsIAMIdentityFromRoleARN(tt.roleARN)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error for %q", tt.roleARN)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if accountID != tt.wantAccountID || partition != tt.wantPartition || roleName != tt.wantRoleName {
				t.Fatalf(
					"got account=%q partition=%q role=%q, want account=%q partition=%q role=%q",
					accountID,
					partition,
					roleName,
					tt.wantAccountID,
					tt.wantPartition,
					tt.wantRoleName,
				)
			}
		})
	}
}

func TestOIDCProviderARNForRole(t *testing.T) {
	got, err := oidcProviderARNForRole(
		"arn:aws:iam::123456789012:role/sp-basic-node-pool-management",
		testOIDCPath,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != testNewOIDCProvider {
		t.Fatalf("provider ARN = %q, want %q", got, testNewOIDCProvider)
	}
}

func TestTrustPolicyReferencesProvider(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     bool
	}{
		{
			name:     "matches current provider",
			document: url.QueryEscape(trustPolicyDocument(`"`+testNewOIDCProvider+`"`, testOIDCPath)),
			want:     true,
		},
		{
			name:     "stale provider",
			document: url.QueryEscape(trustPolicyDocument(`"`+testOldOIDCProvider+`"`, "d1xm12du3yx4ve.cloudfront.net/ada820a039104189bad9189a582bcbea")),
			want:     false,
		},
		{
			name:     "array contains current provider",
			document: url.QueryEscape(trustPolicyDocument(`["`+testOldOIDCProvider+`","`+testNewOIDCProvider+`"]`, testOIDCPath)),
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, providers, err := trustPolicyReferencesProvider(tt.document, testNewOIDCProvider)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("matches = %t, want %t (providers: %v)", got, tt.want, providers)
			}
		})
	}
}

func TestRewriteTrustPolicyForOIDCProvider(t *testing.T) {
	document := url.QueryEscape(trustPolicyDocument(`"`+testOldOIDCProvider+`"`, "d1xm12du3yx4ve.cloudfront.net/ada820a039104189bad9189a582bcbea"))

	updated, changed, err := rewriteTrustPolicyForOIDCProvider(document, testNewOIDCProvider, testOIDCPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !changed {
		t.Fatal("expected the trust policy to change")
	}

	var policy map[string]any
	if err := json.Unmarshal([]byte(updated), &policy); err != nil {
		t.Fatalf("rewritten policy is not JSON: %v\n%s", err, updated)
	}
	statement := policy["Statement"].([]any)[0].(map[string]any)
	if got := statement["Principal"].(map[string]any)["Federated"]; got != testNewOIDCProvider {
		t.Fatalf("Federated = %v, want %q", got, testNewOIDCProvider)
	}
	condition := statement["Condition"].(map[string]any)["StringEquals"].(map[string]any)
	wantKey := testOIDCPath + ":sub"
	if _, ok := condition[wantKey]; !ok {
		t.Fatalf("condition key %q not found in %v", wantKey, condition)
	}
	if got := condition[wantKey]; got != "system:serviceaccount:kube-system:capa-controller-manager" {
		t.Fatalf("subject = %v, want the original service account", got)
	}

	again, changedAgain, err := rewriteTrustPolicyForOIDCProvider(updated, testNewOIDCProvider, testOIDCPath)
	if err != nil {
		t.Fatalf("unexpected error on second rewrite: %v", err)
	}
	if changedAgain || again != "" {
		t.Fatal("rewriting an already-correct policy should be a no-op")
	}
}

func TestRewriteTrustPolicyForOIDCProviderRejectsMissingStatements(t *testing.T) {
	_, _, err := rewriteTrustPolicyForOIDCProvider(`{"Version":"2012-10-17"}`, testNewOIDCProvider, testOIDCPath)
	if err == nil {
		t.Fatal("expected an error for a policy without Statement")
	}
}

func trustPolicyDocument(federated, providerPath string) string {
	return `{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {"Federated": ` + federated + `},
      "Action": "sts:AssumeRoleWithWebIdentity",
      "Condition": {
        "StringEquals": {
          "` + providerPath + `:sub": "system:serviceaccount:kube-system:capa-controller-manager"
        }
      }
    }
  ]
}`
}
