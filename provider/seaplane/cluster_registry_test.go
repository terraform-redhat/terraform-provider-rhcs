// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
	"github.com/openshift-online/rosa-seaplane-api/clientset/pathbind"
)

func TestClusterRegistrySchema(t *testing.T) {
	schema := clusterSchema(t)
	for _, name := range []string{"allowed_registries", "blocked_registries", "insecure_registries"} {
		attribute, ok := schema.Attributes[name]
		if !ok || !attribute.IsOptional() || attribute.IsRequired() || attribute.IsComputed() {
			t.Fatalf("%s must be an optional registry input", name)
		}
		if !attribute.GetType().Equal(types.ListType{ElemType: types.StringType}) {
			t.Fatalf("%s must be a list of strings", name)
		}
	}
	if !schema.Attributes["allowed_registries_for_import"].GetType().Equal(types.StringType) {
		t.Fatal("allowed_registries_for_import must accept JSON as a string")
	}
	if !schema.Attributes["registry_additional_trusted_ca"].GetType().Equal(types.MapType{ElemType: types.StringType}) {
		t.Fatal("registry_additional_trusted_ca must be a map of strings")
	}
}

func TestClusterRegistryPassthrough(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		input ClusterStateNative
	}{
		{name: "omitted"},
		{
			name: "allow policy",
			input: ClusterStateNative{
				AllowedRegistries: []string{"quay.io", "registry.redhat.io", "registry.access.redhat.com", "image-registry.openshift-image-registry.svc:5000"},
			},
		},
		{
			name: "registry settings",
			input: ClusterStateNative{
				BlockedRegistries:           []string{"blocked.example.com"},
				InsecureRegistries:          []string{"insecure.example.com:5000"},
				AllowedRegistriesForImport:  `[{"domainName":"registry.example.com:5000","insecure":true},{"domainName":"secure.example.com"}]`,
				RegistryAdditionalTrustedCA: map[string]string{"registry.example.com:5000": "test CA bundle"},
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var cluster v1alpha1.Cluster
			if err := pathbind.Expand(context.Background(), &testCase.input, &cluster); err != nil {
				t.Fatal(err)
			}
			if testCase.name == "omitted" && cluster.Spec.HostedCluster.Configuration != nil {
				t.Fatal("omitted registry settings must not allocate cluster configuration")
			}
			var actual ClusterStateNative
			if err := pathbind.Flatten(context.Background(), &cluster, &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.AllowedRegistries, testCase.input.AllowedRegistries) ||
				!reflect.DeepEqual(actual.BlockedRegistries, testCase.input.BlockedRegistries) ||
				!reflect.DeepEqual(actual.InsecureRegistries, testCase.input.InsecureRegistries) ||
				!reflect.DeepEqual(actual.RegistryAdditionalTrustedCA, testCase.input.RegistryAdditionalTrustedCA) {
				t.Fatal("registry policy lists and CA map did not survive expansion and flattening")
			}
			if testCase.input.AllowedRegistriesForImport != "" {
				var want, got any
				if err := json.Unmarshal([]byte(testCase.input.AllowedRegistriesForImport), &want); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(actual.AllowedRegistriesForImport), &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("registry import locations = %v, want %v", got, want)
				}
			}
		})
	}
}

func TestClusterRegistryInvalidImportJSON(t *testing.T) {
	input := ClusterStateNative{AllowedRegistriesForImport: "invalid JSON"}
	if err := pathbind.Expand(context.Background(), &input, &v1alpha1.Cluster{}); err == nil {
		t.Fatal("malformed registry import JSON must fail expansion")
	}
}
