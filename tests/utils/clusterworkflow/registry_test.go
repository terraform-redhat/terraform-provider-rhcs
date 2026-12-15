// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"encoding/json"
	"reflect"
	"testing"

	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
)

func TestSeaplaneRegistryArgs(t *testing.T) {
	blocked := []string{"blocked.example.com"}
	insecure := []string{"insecure.example.com:5000"}
	certificates := map[string]string{"registry.example.com:5000": "test CA bundle"}
	locations := []exec.AllowedRegistryForImport{
		exec.GetAllowedRegistryForImport("registry.example.com:5000", true),
		exec.GetAllowedRegistryForImport("secure.example.com", false),
	}
	config := &exec.RegistryConfig{
		RegistrySources:     &exec.RegistrySources{BlockedRegistries: &blocked, InsecureRegistries: &insecure},
		AdditionalTrustedCA: &certificates, AllowedRegistriesForImport: &locations,
	}
	args := &exec.SeaplaneClusterArgs{AllowedRegistries: &blocked}
	if err := setSeaplaneRegistryArgs(args, config); err != nil {
		t.Fatal(err)
	}
	if args.AllowedRegistries != nil || !reflect.DeepEqual(args.BlockedRegistries, &blocked) ||
		!reflect.DeepEqual(args.InsecureRegistries, &insecure) || !reflect.DeepEqual(args.RegistryAdditionalTrustedCA, &certificates) {
		t.Fatal("registry settings were not mapped to Seaplane Terraform arguments")
	}
	var actual []v1alpha1.RegistryLocation
	if err := json.Unmarshal([]byte(*args.AllowedRegistriesForImport), &actual); err != nil {
		t.Fatal(err)
	}
	want := []v1alpha1.RegistryLocation{
		{DomainName: "registry.example.com:5000", Insecure: true},
		{DomainName: "secure.example.com"},
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("import locations = %v, want %v", actual, want)
	}
	cluster := &v1alpha1.Cluster{Spec: v1alpha1.ClusterSpec{
		RegistryAdditionalTrustedCA: certificates,
		HostedCluster: v1alpha1.HostedClusterSpecPassthrough{Configuration: &v1alpha1.ClusterConfiguration{
			Image: &v1alpha1.ImageConfiguration{
				RegistrySources:            &v1alpha1.RegistrySources{BlockedRegistries: blocked, InsecureRegistries: insecure},
				AllowedRegistriesForImport: actual,
			},
		}},
	}}
	read := seaplaneRegistryConfig(cluster)
	if !reflect.DeepEqual(read.RegistrySources.BlockedRegistries, &blocked) ||
		!reflect.DeepEqual(read.RegistrySources.InsecureRegistries, &insecure) ||
		!reflect.DeepEqual(read.AdditionalTrustedCA, &certificates) ||
		!reflect.DeepEqual(read.AllowedRegistriesForImport, &locations) {
		t.Fatal("registry configuration was not read from the Seaplane API fields")
	}
}

func TestSeaplaneRegistryArgsRejectsOCMAllowlistID(t *testing.T) {
	id := "ocm-only-allowlist"
	if err := setSeaplaneRegistryArgs(&exec.SeaplaneClusterArgs{}, &exec.RegistryConfig{PlatformAllowlistID: &id}); err == nil {
		t.Fatal("Seaplane must not silently ignore an OCM platform allowlist ID")
	}
}

func TestSeaplaneRegistryConfigWithoutImageSettings(t *testing.T) {
	config := seaplaneRegistryConfig(&v1alpha1.Cluster{})
	if config.RegistrySources == nil || config.RegistrySources.AllowedRegistries != nil || config.PlatformAllowlistID != nil {
		t.Fatal("an unconfigured cluster must return empty registry sources and no OCM allowlist ID")
	}
}
