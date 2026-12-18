// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/ci"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/clusterworkflow"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/profilehandler"
)

var _ = Describe("Seaplane zero-egress clusters", ci.SeaplaneValidated, func() {
	It("creates a zero-egress cluster and rejects flipping the property at plan time", func(ctx SpecContext) {
		profileHandler, err := profilehandler.NewProfileHandlerFromYamlFile()
		Expect(err).NotTo(HaveOccurred())
		Expect(profileHandler.Profile().GetClusterType()).To(Equal(constants.SEAPLANE))
		if !profileHandler.Profile().IsZeroEgress() {
			Skip("Test requires the Seaplane zero-egress profile (sp-zero-egress)")
		}

		workspace := profileHandler.Profile().GetName() + "-zero-egress"
		backend, err := clusterworkflow.New(profileHandler, "", workspace)
		Expect(err).NotTo(HaveOccurred())

		DeferCleanup(func() {
			destroyer, err := clusterworkflow.NewDestroyer(profileHandler, "", workspace)
			Expect(err).NotTo(HaveOccurred())
			Expect(destroyer.Destroy(context.Background())).To(Succeed())
		})

		clusterID, err := exec.CreateAndWaitReady(ctx, backend.Lifecycle)
		if err != nil && strings.Contains(err.Error(), "platform-configured image mirrors") {
			Skip("Region does not have platform-configured image mirrors; skipping zero-egress cluster creation")
		}
		Expect(err).NotTo(HaveOccurred())
		Expect(clusterID).NotTo(BeEmpty())

		clusterService, err := exec.NewSeaplaneClusterService(workspace)
		Expect(err).NotTo(HaveOccurred())
		output, err := clusterService.Output()
		Expect(err).NotTo(HaveOccurred())
		Expect(output.Properties).To(HaveKeyWithValue("zero_egress", "true"))

		// The zero_egress property is immutable after creation; flipping it
		// must fail at plan time before any API write.
		args, err := clusterService.ReadTFVars()
		Expect(err).NotTo(HaveOccurred())
		Expect(args.Properties).NotTo(BeNil())
		(*args.Properties)["zero_egress"] = "false"
		_, err = clusterService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("zero_egress"))
		Expect(err.Error()).To(ContainSubstring("immutable"))
	})
})
