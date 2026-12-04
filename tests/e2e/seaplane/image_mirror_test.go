// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/ci"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/config"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/profilehandler"
)

func imageMirrorsAPINotDeployed(err error) bool {
	if err == nil {
		return false
	}
	// A missing route returns a bare 404; a missing cluster returns the
	// structured IMAGE-MIRROR-NOTFOUND-001 error.
	msg := err.Error()
	return strings.Contains(msg, "HTTP 404") && !strings.Contains(msg, "IMAGE-MIRROR-NOTFOUND")
}

var _ = Describe("Seaplane image mirrors", ci.SeaplaneValidated, func() {
	It("creates, updates, refreshes, and deletes a day-2 image mirror",
		ci.Day2, ci.Medium, ci.FeatureImageMirror, func() {
			profileHandler, err := profilehandler.NewProfileHandlerFromYamlFile()
			Expect(err).NotTo(HaveOccurred())
			Expect(profileHandler.Profile().GetClusterType()).To(Equal(constants.SEAPLANE))

			seaplaneURL := os.Getenv("SEAPLANE_URL")
			Expect(seaplaneURL).NotTo(BeEmpty(), "SEAPLANE_URL is required for the image mirror spec")
			awsRegion := config.GetRegion()
			if awsRegion == "" {
				awsRegion = awsRegionRE.FindString(seaplaneURL)
			}
			Expect(awsRegion).NotTo(BeEmpty(), "REGION is required when it cannot be derived from SEAPLANE_URL")

			clusterName := config.GetRHCSClusterName()
			if clusterName == "" {
				clusterName = profileHandler.Profile().GetName()
			}

			mirrorID := helper.GenerateRandomName("img-mirror", 2)
			workspace := helper.GenerateRandomName("sp-imgmirror-"+profileHandler.Profile().GetName(), 2)
			service, err := exec.NewSeaplaneImageMirrorService(workspace)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(func() {
				_, _ = service.Destroy()
				_ = service.DeleteTFVars()
			})

			source := "registry.example.com/team/app"
			initialMirrors := []string{"mirror.example.com/team/app"}
			_, err = service.Apply(exec.NewSeaplaneImageMirrorArgs(
				seaplaneURL, awsRegion, clusterName, mirrorID, source, initialMirrors))
			if imageMirrorsAPINotDeployed(err) {
				Skip("Seaplane image_mirrors API is not deployed yet (openshift-online/rosa-seaplane-api#731)")
			}
			Expect(err).NotTo(HaveOccurred())

			state, err := service.Output()
			Expect(err).NotTo(HaveOccurred())
			Expect(state.ID).To(Equal(mirrorID))
			Expect(state.ClusterName).To(Equal(clusterName))
			Expect(state.Type).To(Equal("digest"))
			Expect(state.Source).To(Equal(source))
			Expect(state.Mirrors).To(Equal(initialMirrors))
			Expect(state.CreationTimestamp).NotTo(BeEmpty())

			updatedMirrors := []string{"mirror2.example.com/team/app", "mirror3.example.com/team/app"}
			_, err = service.Apply(exec.NewSeaplaneImageMirrorArgs(
				seaplaneURL, awsRegion, clusterName, mirrorID, source, updatedMirrors))
			Expect(err).NotTo(HaveOccurred())
			state, err = service.Output()
			Expect(err).NotTo(HaveOccurred())
			Expect(state.Mirrors).To(Equal(updatedMirrors))
			Expect(state.LastUpdateTimestamp).NotTo(BeEmpty())

			// A no-op apply exercises refresh against the Platform API.
			_, err = service.Apply(exec.NewSeaplaneImageMirrorArgs(
				seaplaneURL, awsRegion, clusterName, mirrorID, source, updatedMirrors))
			Expect(err).NotTo(HaveOccurred())
		})
})
