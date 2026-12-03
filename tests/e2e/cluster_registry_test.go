// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/ci"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/clusterworkflow"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/cms"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/profilehandler"
)

var _ = Describe("Edit cluster registry", ci.Day2, ci.FeatureClusterRegistryConfig, func() {
	It("registry config - [id:76500]", ci.High, ci.SeaplaneValidated, func(ctx SpecContext) {
		profile, err := profilehandler.NewProfileHandlerFromYamlFile()
		Expect(err).NotTo(HaveOccurred())
		clusterType := profile.Profile().GetClusterType()
		if clusterType != constants.ROSA_HCP && clusterType != constants.SEAPLANE {
			Skip("Registry configuration requires an HCP or Seaplane cluster")
		}
		workflow, err := clusterworkflow.NewRegistryWorkflow(ctx, profile)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(workflow.Restore()).To(Succeed()) })
		config, err := workflow.Read(ctx)
		Expect(err).NotTo(HaveOccurred())

		By("Allowing image pulls from the required platform registries and a customer registry")
		allowed := []string{
			"image-registry.openshift-image-registry.svc:5000", "quay.io",
			"registry.redhat.io", "registry.access.redhat.com", "allowed.example.com:5000",
		}
		config.RegistrySources.AllowedRegistries = &allowed
		config.RegistrySources.BlockedRegistries = nil
		config.RegistrySources.InsecureRegistries = nil
		Expect(workflow.Apply(config)).To(Succeed())
		actual, err := workflow.Read(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(actual.RegistrySources.AllowedRegistries).NotTo(BeNil())
		Expect(*actual.RegistrySources.AllowedRegistries).To(ConsistOf(allowed))

		By("Switching to a blocked registry policy")
		blocked := []string{"blocked.example.com:5000"}
		config.RegistrySources.AllowedRegistries = nil
		config.RegistrySources.BlockedRegistries = &blocked
		Expect(workflow.Apply(config)).To(Succeed())
		actual, err = workflow.Read(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(actual.RegistrySources.BlockedRegistries).NotTo(BeNil())
		Expect(*actual.RegistrySources.BlockedRegistries).To(Equal(blocked))

		By("Configuring an insecure registry")
		insecure := []string{"insecure.example.com:5000"}
		config.RegistrySources.InsecureRegistries = &insecure
		Expect(workflow.Apply(config)).To(Succeed())
		actual, err = workflow.Read(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(actual.RegistrySources.InsecureRegistries).NotTo(BeNil())
		Expect(*actual.RegistrySources.InsecureRegistries).To(Equal(insecure))

		if clusterType == constants.ROSA_HCP {
			By("Configuring an OCM platform allowlist when available")
			allowlists, err := cms.ListRegistryAllowlists(cms.RHCSConnection)
			Expect(err).NotTo(HaveOccurred())
			if allowlists.Size() > 0 {
				id := allowlists.Items().Slice()[0].ID()
				config.PlatformAllowlistID = &id
				Expect(workflow.Apply(config)).To(Succeed())
				actual, err = workflow.Read(ctx)
				Expect(err).NotTo(HaveOccurred())
				Expect(actual.PlatformAllowlistID).To(Equal(&id))
			}
		}

		By("Trusting a registry CA certificate")
		certificate, err := helper.CreatePEMCertificate()
		Expect(err).NotTo(HaveOccurred())
		registry := "registry.example.com:5000"
		if clusterType == constants.ROSA_HCP {
			registry = "registry.example.com..5000"
		}
		certificates := map[string]string{registry: certificate}
		config.AdditionalTrustedCA = &certificates
		Expect(workflow.Apply(config)).To(Succeed())
		actual, err = workflow.Read(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(actual.AdditionalTrustedCA).NotTo(BeNil())
		Expect((*actual.AdditionalTrustedCA)[registry]).To(Equal(certificate))

		By("Configuring registries allowed for image imports")
		locations := []exec.AllowedRegistryForImport{
			exec.GetAllowedRegistryForImport("import.example.com:5000", true),
			exec.GetAllowedRegistryForImport("secure.example.com", false),
		}
		config.AllowedRegistriesForImport = &locations
		Expect(workflow.Apply(config)).To(Succeed())
		actual, err = workflow.Read(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(actual.AllowedRegistriesForImport).To(Equal(&locations))
	})
})
