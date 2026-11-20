// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
)

func TestIsSeaplaneOIDCAlreadyExistsError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "already exists", err: errors.New("OIDCCONFIGS-MGMT-CREATE-010: An OIDC config with this name already exists"), want: true},
		{name: "referenced", err: errors.New("OIDCCONFIGS-MGMT-DELETE-003: Cannot delete OIDC config referenced by clusters"), want: true},
		{name: "unrelated", err: errors.New("connection reset by peer"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isSeaplaneOIDCAlreadyExistsError(tt.err); got != tt.want {
				t.Fatalf("isSeaplaneOIDCAlreadyExistsError() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestSeaplaneOIDCConfigOutput(t *testing.T) {
	existing := &v1alpha1.OidcConfig{
		ObjectMeta: metav1.ObjectMeta{Name: "sp-basic.oidc", UID: "oidc-123"},
		Spec:       v1alpha1.OidcConfigSpec{IssuerUrl: "https://issuer.example"},
		Status: v1alpha1.OidcConfigStatus{
			Phase:      v1alpha1.OidcConfigPhaseReady,
			Thumbprint: "thumb-123",
		},
	}
	got := seaplaneOIDCConfigOutput(existing)
	if got.OidcConfigID != "oidc-123" || got.Name != "sp-basic.oidc" ||
		got.IssuerURL != "https://issuer.example" || got.Thumbprint != "thumb-123" {
		t.Fatalf("unexpected OIDC output: %+v", got)
	}
}
