// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"encoding/json"
	"fmt"
	"net/url"

	public "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
)

// buildEC2TrustPolicy returns the trust policy for the worker node instance
// role, which is trusted by EC2 (not OIDC web identity).
func buildEC2TrustPolicy() string {
	return `{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Principal": {
      "Service": ["ec2.amazonaws.com"]
    },
    "Action": "sts:AssumeRole"
  }]
}`
}

// buildWebIdentityTrustPolicy returns the OIDC web-identity trust policy for
// an operator role, conditioned on the role's service accounts (sub) and the
// "openshift" audience. Mirrors the rosa CLI's trust-policy construction and
// the server-side operator role discovery definition.
func buildWebIdentityTrustPolicy(partition, accountID, issuerURL string, role public.OperatorRoleSpec) (string, error) {
	if isWorkerRole(role) {
		return "", fmt.Errorf("role %q is the worker role; use EC2 trust", role.Name)
	}
	if len(role.ServiceAccounts) == 0 {
		return "", fmt.Errorf("role %q has no service accounts", role.Name)
	}
	issuerDomain, err := issuerDomain(issuerURL)
	if err != nil {
		return "", err
	}
	subject, err := oidcSubject(role.ServiceAccounts)
	if err != nil {
		return "", fmt.Errorf("building trust policy for role %q: %w", role.Name, err)
	}
	return fmt.Sprintf(`{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Principal": {
      "Federated": "arn:%s:iam::%s:oidc-provider/%s"
    },
    "Action": "sts:AssumeRoleWithWebIdentity",
    "Condition": {
      "StringEquals": {
        "%s:sub": %s,
        "%s:aud": "openshift"
      }
    }
  }]
}`, partition, accountID, issuerDomain, issuerDomain, subject, issuerDomain), nil
}

func oidcSubject(serviceAccounts []string) (string, error) {
	if len(serviceAccounts) == 0 {
		return "", fmt.Errorf("no service accounts configured")
	}
	var subject any
	if len(serviceAccounts) == 1 {
		subject = serviceAccounts[0]
	} else {
		subject = serviceAccounts
	}
	encoded, err := json.Marshal(subject)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func issuerDomain(issuerURL string) (string, error) {
	parsed, err := url.ParseRequestURI(issuerURL)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "https" {
		return "", fmt.Errorf("expected OIDC issuer URL '%s' to use an https:// scheme", issuerURL)
	}
	return parsed.Host + parsed.Path, nil
}
