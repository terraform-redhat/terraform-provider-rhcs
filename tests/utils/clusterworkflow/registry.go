// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"context"
	"encoding/json"
	"fmt"

	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"
	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
	spplatform "github.com/openshift-online/rosa-seaplane-api/clientset/platform"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/cms"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/profilehandler"
)

// RegistryWorkflow applies registry configuration through Terraform and reads
// it from the backend API. Restore reapplies the original Terraform variables.
type RegistryWorkflow struct {
	Apply   func(*exec.RegistryConfig) error
	Read    func(context.Context) (*exec.RegistryConfig, error)
	Restore func() error
}

func NewRegistryWorkflow(ctx context.Context, profile profilehandler.ProfileHandler) (*RegistryWorkflow, error) {
	switch profile.Profile().GetClusterType() {
	case constants.SEAPLANE:
		backend, err := newExistingSeaplaneBackend(profile)
		if err != nil {
			return nil, err
		}
		seaplane := backend.Lifecycle.(*seaplaneBackend)
		original := seaplane.args
		return &RegistryWorkflow{
			Apply: func(config *exec.RegistryConfig) error {
				args := *original
				if err := setSeaplaneRegistryArgs(&args, config); err != nil {
					return err
				}
				_, err := seaplane.service.Apply(&args)
				return err
			},
			Read: func(ctx context.Context) (*exec.RegistryConfig, error) {
				cluster, err := seaplane.client.SeaplaneV1alpha1().Clusters().Get(
					ctx, *original.ClusterName, spplatform.GetOptions{},
				)
				if err != nil {
					return nil, err
				}
				return seaplaneRegistryConfig(cluster), nil
			},
			Restore: func() error {
				_, err := seaplane.service.Apply(original)
				return err
			},
		}, nil
	case constants.ROSA_HCP:
		service, err := profile.Services().GetClusterService()
		if err != nil {
			return nil, err
		}
		original, err := service.ReadTFVars()
		if err != nil {
			return nil, err
		}
		output, err := service.Output()
		if err != nil {
			return nil, err
		}
		return &RegistryWorkflow{
			Apply: func(config *exec.RegistryConfig) error {
				args := *original
				args.RegistryConfig = config
				_, err := service.Apply(&args)
				return err
			},
			Read: func(_ context.Context) (*exec.RegistryConfig, error) {
				response, err := cms.RetrieveClusterDetail(cms.RHCSConnection, output.ClusterID)
				if err != nil {
					return nil, err
				}
				return hcpRegistryConfig(response.Body().RegistryConfig()), nil
			},
			Restore: func() error {
				_, err := service.Apply(original)
				return err
			},
		}, nil
	default:
		return nil, fmt.Errorf("registry workflow requires an HCP or Seaplane profile")
	}
}

func setSeaplaneRegistryArgs(args *exec.SeaplaneClusterArgs, config *exec.RegistryConfig) error {
	if config.PlatformAllowlistID != nil {
		return fmt.Errorf("platform allowlist IDs are not supported by Seaplane")
	}
	args.AllowedRegistries = nil
	args.BlockedRegistries = nil
	args.InsecureRegistries = nil
	args.AllowedRegistriesForImport = nil
	if config.RegistrySources != nil {
		args.AllowedRegistries = config.RegistrySources.AllowedRegistries
		args.BlockedRegistries = config.RegistrySources.BlockedRegistries
		args.InsecureRegistries = config.RegistrySources.InsecureRegistries
	}
	args.RegistryAdditionalTrustedCA = config.AdditionalTrustedCA
	if config.AllowedRegistriesForImport != nil {
		locations := make([]v1alpha1.RegistryLocation, 0, len(*config.AllowedRegistriesForImport))
		for _, location := range *config.AllowedRegistriesForImport {
			if location.DomainName == nil {
				return fmt.Errorf("registry import location requires a domain name")
			}
			item := v1alpha1.RegistryLocation{DomainName: *location.DomainName}
			if location.Insecure != nil {
				item.Insecure = *location.Insecure
			}
			locations = append(locations, item)
		}
		encoded, err := json.Marshal(locations)
		if err != nil {
			return err
		}
		value := string(encoded)
		args.AllowedRegistriesForImport = &value
	}
	return nil
}

func seaplaneRegistryConfig(cluster *v1alpha1.Cluster) *exec.RegistryConfig {
	config := &exec.RegistryConfig{
		RegistrySources:     &exec.RegistrySources{},
		AdditionalTrustedCA: &cluster.Spec.RegistryAdditionalTrustedCA,
	}
	configuration := cluster.Spec.HostedCluster.Configuration
	if configuration == nil || configuration.Image == nil {
		return config
	}
	image := configuration.Image
	if sources := image.RegistrySources; sources != nil {
		config.RegistrySources.AllowedRegistries = &sources.AllowedRegistries
		config.RegistrySources.BlockedRegistries = &sources.BlockedRegistries
		config.RegistrySources.InsecureRegistries = &sources.InsecureRegistries
	}
	locations := make([]exec.AllowedRegistryForImport, 0, len(image.AllowedRegistriesForImport))
	for _, location := range image.AllowedRegistriesForImport {
		locations = append(locations, exec.GetAllowedRegistryForImport(location.DomainName, location.Insecure))
	}
	config.AllowedRegistriesForImport = &locations
	return config
}

func hcpRegistryConfig(registry *cmv1.ClusterRegistryConfig) *exec.RegistryConfig {
	config := &exec.RegistryConfig{RegistrySources: &exec.RegistrySources{}}
	if registry == nil {
		return config
	}
	certificates := registry.AdditionalTrustedCa()
	config.AdditionalTrustedCA = &certificates
	if sources := registry.RegistrySources(); sources != nil {
		allowed, blocked, insecure := sources.AllowedRegistries(), sources.BlockedRegistries(), sources.InsecureRegistries()
		config.RegistrySources = &exec.RegistrySources{
			AllowedRegistries: &allowed, BlockedRegistries: &blocked, InsecureRegistries: &insecure,
		}
	}
	locations := make([]exec.AllowedRegistryForImport, 0, len(registry.AllowedRegistriesForImport()))
	for _, location := range registry.AllowedRegistriesForImport() {
		locations = append(locations, exec.GetAllowedRegistryForImport(location.DomainName(), location.Insecure()))
	}
	config.AllowedRegistriesForImport = &locations
	if allowlist := registry.PlatformAllowlist(); allowlist != nil {
		id := allowlist.ID()
		config.PlatformAllowlistID = &id
	}
	return config
}
