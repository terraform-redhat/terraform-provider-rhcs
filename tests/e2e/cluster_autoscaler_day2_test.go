// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	cmsv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/ci"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/cms"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
	. "github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/log"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/profilehandler"
)

var _ = Describe("Cluster Autoscaler", ci.Day2, ci.FeatureClusterAutoscaler, func() {
	defer GinkgoRecover()

	var (
		profileHandler                   profilehandler.ProfileHandler
		caService                        exec.ClusterAutoscalerService
		clusterAutoScalerBodyForRecreate *cmsv1.ClusterAutoscaler
		clusterAutoscalerStatusBefore    int
	)

	BeforeEach(func() {
		var err error
		profileHandler, err = profilehandler.NewProfileHandlerFromYamlFile()
		Expect(err).NotTo(HaveOccurred())
		caRetrieveBody, _ := cms.RetrieveClusterAutoscaler(cms.RHCSConnection, clusterID)
		clusterAutoscalerStatusBefore = caRetrieveBody.Status()
		if clusterAutoscalerStatusBefore == http.StatusOK {
			clusterAutoScalerBodyForRecreate = caRetrieveBody.Body()
		}
	})
	AfterEach(func() {
		By("Recover clusterautoscaler")
		if profileHandler.Profile().IsHCP() {
			// An HCP cluster keeps its autoscaler for the cluster's lifetime and destroying the
			// resource only removes it from state, so restoring the saved values is the cleanup.
			if clusterAutoScalerBodyForRecreate == nil {
				return
			}
			recreateAutoscaler, err := cms.PatchClusterAutoscaler(cms.RHCSConnection, clusterID, clusterAutoScalerBodyForRecreate)
			Expect(err).NotTo(HaveOccurred())
			Expect(recreateAutoscaler.Status()).To(Equal(http.StatusOK))
			return
		}
		clusterAutoscalerAfter, _ := cms.RetrieveClusterAutoscaler(cms.RHCSConnection, clusterID)
		if (clusterAutoscalerAfter.Status() == clusterAutoscalerStatusBefore) && clusterAutoscalerStatusBefore != http.StatusNotFound {
			recreateAutoscaler, err := cms.PatchClusterAutoscaler(cms.RHCSConnection, clusterID, clusterAutoScalerBodyForRecreate)
			Expect(err).NotTo(HaveOccurred())
			Expect(recreateAutoscaler.Status()).To(Equal(http.StatusOK))
		} else if clusterAutoscalerAfter.Status() == http.StatusOK && clusterAutoscalerStatusBefore == http.StatusNotFound {
			deleteAutoscaler, err := cms.DeleteClusterAutoscaler(cms.RHCSConnection, clusterID)
			Expect(err).NotTo(HaveOccurred())
			Expect(deleteAutoscaler.Status()).To(Equal(http.StatusNoContent))
		} else if clusterAutoscalerAfter.Status() == http.StatusNotFound && clusterAutoscalerStatusBefore == http.StatusOK {
			recreateAutoscaler, err := cms.CreateClusterAutoscaler(cms.RHCSConnection, clusterID, clusterAutoScalerBodyForRecreate)
			Expect(err).NotTo(HaveOccurred())
			Expect(recreateAutoscaler.Status()).To(Equal(http.StatusCreated))
		}
	})
	It("can be added/destroyed to Classic cluster - [id:69137]", ci.High, func() {
		if profileHandler.Profile().IsHCP() {
			Skip("Test can run only on Classic cluster")
		}

		var err error
		caService, err = profileHandler.Services().GetClusterAutoscalerService()
		Expect(err).NotTo(HaveOccurred())

		By("Delete clusterautoscaler when it exists in cluster")
		if clusterAutoscalerStatusBefore == http.StatusOK {
			caDeleteBody, err := cms.DeleteClusterAutoscaler(cms.RHCSConnection, clusterID)
			Expect(err).NotTo(HaveOccurred())
			Expect(caDeleteBody.Status()).To(Equal(http.StatusNoContent))
		}

		By("Create clusterautoscaler")
		max := 1
		min := 0
		resourceRange := &exec.ResourceRange{
			Max: new(max),
			Min: new(min),
		}
		maxNodesTotal := 24
		resourceLimits := &exec.ResourceLimits{
			Cores:         resourceRange,
			MaxNodesTotal: new(maxNodesTotal),
			Memory:        resourceRange,
		}
		delayAfterAdd := "3h"
		delayAfterDelete := "3h"
		delayAfterFailure := "3h"
		unneededTime := "1h"
		utilizationThreshold := "0.5"
		enabled := true
		scaleDown := &exec.ScaleDown{
			DelayAfterAdd:        new(delayAfterAdd),
			DelayAfterDelete:     new(delayAfterDelete),
			DelayAfterFailure:    new(delayAfterFailure),
			UnneededTime:         new(unneededTime),
			UtilizationThreshold: new(utilizationThreshold),
			Enabled:              new(enabled),
		}
		balanceSimilarNodeGroups := true
		skipNodesWithLocalStorage := true
		logVerbosity := 1
		maxPodGracePeriod := 10
		podPriorityThreshold := -10
		ignoreDaemonsetsUtilization := true
		maxNodeProvisionTime := "1h"
		balancingIgnoredLabels := []string{"l1", "l2"}
		ClusterAutoscalerArgs := &exec.ClusterAutoscalerArgs{
			Cluster:                     &clusterID,
			BalanceSimilarNodeGroups:    new(balanceSimilarNodeGroups),
			SkipNodesWithLocalStorage:   new(skipNodesWithLocalStorage),
			LogVerbosity:                new(logVerbosity),
			MaxPodGracePeriod:           new(maxPodGracePeriod),
			PodPriorityThreshold:        new(podPriorityThreshold),
			IgnoreDaemonsetsUtilization: new(ignoreDaemonsetsUtilization),
			MaxNodeProvisionTime:        new(maxNodeProvisionTime),
			BalancingIgnoredLabels:      new(balancingIgnoredLabels),
			ResourceLimits:              resourceLimits,
			ScaleDown:                   scaleDown,
		}
		_, err = caService.Apply(ClusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())
		_, err = caService.Output()
		Expect(err).ToNot(HaveOccurred())

		By("Verify the parameters of the createdautoscaler")
		caOut, err := caService.Output()
		Expect(err).ToNot(HaveOccurred())
		caResponse, err := cms.RetrieveClusterAutoscaler(cms.RHCSConnection, clusterID)
		Expect(err).ToNot(HaveOccurred())
		Expect(caResponse.Body().BalanceSimilarNodeGroups()).To(Equal(caOut.BalanceSimilarNodeGroups))
		Expect(caResponse.Body().SkipNodesWithLocalStorage()).To(Equal(caOut.SkipNodesWithLocalStorage))
		Expect(caResponse.Body().LogVerbosity()).To(Equal(caOut.LogVerbosity))
		Expect(caResponse.Body().MaxPodGracePeriod()).To(Equal(caOut.MaxPodGracePeriod))
		Expect(caResponse.Body().PodPriorityThreshold()).To(Equal(caOut.PodPriorityThreshold))
		Expect(caResponse.Body().IgnoreDaemonsetsUtilization()).To(Equal(caOut.IgnoreDaemonsetsUtilization))
		Expect(caResponse.Body().MaxNodeProvisionTime()).To(Equal(caOut.MaxNodeProvisionTime))
		Expect(caResponse.Body().BalancingIgnoredLabels()).To(Equal(caOut.BalancingIgnoredLabels))
		Expect(caResponse.Body().ResourceLimits().MaxNodesTotal()).To(Equal(caOut.MaxNodesTotal))
		Expect(caResponse.Body().ScaleDown().DelayAfterAdd()).To(Equal(caOut.DelayAfterAdd))
		Expect(caResponse.Body().ScaleDown().DelayAfterDelete()).To(Equal(caOut.DelayAfterDelete))
		Expect(caResponse.Body().ScaleDown().DelayAfterFailure()).To(Equal(caOut.DelayAfterFailure))
		Expect(caResponse.Body().ScaleDown().UnneededTime()).To(Equal(caOut.UnneededTime))
		Expect(caResponse.Body().ScaleDown().UtilizationThreshold()).To(Equal(caOut.UtilizationThreshold))
		Expect(caResponse.Body().ScaleDown().Enabled()).To(Equal(caOut.Enabled))
	})

	It("can be created/edited/deleted to HCP cluster - [id:72524][id:72525]", ci.High, func() {
		if !profileHandler.Profile().IsHCP() {
			Skip("Test can run only on Hosted cluster")
		}

		var err error
		caService, err = profileHandler.Services().GetClusterAutoscalerService()
		Expect(err).NotTo(HaveOccurred())

		// The Phase-2 settings need Clusters Service support on OpenShift 4.20 or newer. They run
		// unconditionally on those clusters: a backend that has not shipped the allowlist yet is
		// expected to fail the case (ROSAENG-76355). Below 4.20 the Phase-2 blocks are skipped:
		// the CI HCP profiles run 4.20 or newer, so pre-4.20 behavior is not exercised here.
		supportsPhase2, err := cms.SupportsHCPAutoscalerSettings(cms.RHCSConnection, clusterID)
		Expect(err).NotTo(HaveOccurred())

		noDrift := func(args *exec.ClusterAutoscalerArgs) {
			planOutput, err := caService.Plan(args)
			Expect(err).NotTo(HaveOccurred())
			Expect(planOutput).To(ContainSubstring("No changes. Your infrastructure matches the configuration."))
		}
		retrieveAutoscalerBody := func() *cmsv1.ClusterAutoscaler {
			caResponse, err := cms.RetrieveClusterAutoscaler(cms.RHCSConnection, clusterID)
			Expect(err).NotTo(HaveOccurred())
			Expect(caResponse.Status()).To(Equal(http.StatusOK))
			return caResponse.Body()
		}

		By("Adopt the values the API persists for a cluster-only configuration")
		clusterAutoscalerArgs := &exec.ClusterAutoscalerArgs{
			Cluster: new(clusterID),
		}
		_, err = caService.Apply(clusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())
		noDrift(clusterAutoscalerArgs)
		_, backendDefaultPersisted := retrieveAutoscalerBody().GetMaxPodGracePeriod()
		Expect(backendDefaultPersisted).To(BeTrue(), "the autoscaler should persist a default max_pod_grace_period")

		By("Set every autoscaler attribute")
		maxNodesTotal := 10
		maxPodGracePeriod := 600
		podPriorityThreshold := -10
		maxNodeProvisionTime := "1h"
		balancingIgnoredLabels := []string{"topology.ebs.csi.aws.com/zone"}
		expanders := []string{"Priority", "LeastWaste"}
		maxFreeDifferenceRatio := "0.1"
		kubeClientQPS := 200
		kubeClientBurst := 300

		clusterAutoscalerArgs = &exec.ClusterAutoscalerArgs{
			Cluster:              new(clusterID),
			MaxPodGracePeriod:    new(maxPodGracePeriod),
			PodPriorityThreshold: new(podPriorityThreshold),
			MaxNodeProvisionTime: new(maxNodeProvisionTime),
			ResourceLimits: &exec.ResourceLimits{
				MaxNodesTotal: new(maxNodesTotal),
			},
		}
		if supportsPhase2 {
			clusterAutoscalerArgs.BalancingIgnoredLabels = &balancingIgnoredLabels
			clusterAutoscalerArgs.Expanders = &expanders
			clusterAutoscalerArgs.MaxFreeDifferenceRatio = new(maxFreeDifferenceRatio)
			clusterAutoscalerArgs.KubeClientQPS = new(kubeClientQPS)
			clusterAutoscalerArgs.KubeClientBurst = new(kubeClientBurst)
			clusterAutoscalerArgs.ScaleDown = &exec.ScaleDown{
				Enabled:              new(true),
				UnneededTime:         new("10m"),
				UtilizationThreshold: new("0.5"),
				DelayAfterAdd:        new("1m"),
				DelayAfterDelete:     new("2m"),
				DelayAfterFailure:    new("3m"),
			}
		}
		_, err = caService.Apply(clusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())
		noDrift(clusterAutoscalerArgs)

		By("Verify the autoscaler attributes in OCM")
		caBody := retrieveAutoscalerBody()
		Expect(caBody.MaxPodGracePeriod()).To(Equal(maxPodGracePeriod))
		Expect(caBody.PodPriorityThreshold()).To(Equal(podPriorityThreshold))
		Expect(caBody.MaxNodeProvisionTime()).To(Equal(maxNodeProvisionTime))
		Expect(caBody.ResourceLimits().MaxNodesTotal()).To(Equal(maxNodesTotal))
		if supportsPhase2 {
			Expect(caBody.BalancingIgnoredLabels()).To(Equal(balancingIgnoredLabels))
			Expect(caBody.Expanders()).To(Equal(expanders))
			Expect(caBody.MaxFreeDifferenceRatio()).To(Equal(maxFreeDifferenceRatio))
			Expect(caBody.KubeClientQPS()).To(Equal(kubeClientQPS))
			Expect(caBody.KubeClientBurst()).To(Equal(kubeClientBurst))
			scaleDown := caBody.ScaleDown()
			Expect(scaleDown).NotTo(BeNil())
			Expect(scaleDown.Enabled()).To(BeTrue())
			Expect(scaleDown.UnneededTime()).To(Equal("10m"))
			Expect(scaleDown.UtilizationThreshold()).To(Equal("0.5"))
			Expect(scaleDown.DelayAfterAdd()).To(Equal("1m"))
			Expect(scaleDown.DelayAfterDelete()).To(Equal("2m"))
			Expect(scaleDown.DelayAfterFailure()).To(Equal("3m"))
		}

		By("Edit the autoscaler settings")
		maxNodesTotal = 20
		maxPodGracePeriod = 650
		podPriorityThreshold = 3
		maxNodeProvisionTime = "60m"
		clusterAutoscalerArgs.MaxPodGracePeriod = new(maxPodGracePeriod)
		clusterAutoscalerArgs.PodPriorityThreshold = new(podPriorityThreshold)
		clusterAutoscalerArgs.MaxNodeProvisionTime = new(maxNodeProvisionTime)
		clusterAutoscalerArgs.ResourceLimits = &exec.ResourceLimits{
			MaxNodesTotal: new(maxNodesTotal),
		}
		if supportsPhase2 {
			expanders = []string{"LeastWaste", "Priority"}
			clusterAutoscalerArgs.Expanders = &expanders
		}
		_, err = caService.Apply(clusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())
		noDrift(clusterAutoscalerArgs)

		By("Verify the edited autoscaler attributes in OCM")
		caBody = retrieveAutoscalerBody()
		Expect(caBody.MaxPodGracePeriod()).To(Equal(maxPodGracePeriod))
		Expect(caBody.PodPriorityThreshold()).To(Equal(podPriorityThreshold))
		Expect(caBody.MaxNodeProvisionTime()).To(Equal(maxNodeProvisionTime))
		Expect(caBody.ResourceLimits().MaxNodesTotal()).To(Equal(maxNodesTotal))
		if supportsPhase2 {
			Expect(caBody.Expanders()).To(Equal(expanders))
		}

		if supportsPhase2 {
			By("Apply the full expanders list with Random last")
			expanders = []string{"Priority", "LeastWaste", "Random"}
			clusterAutoscalerArgs.Expanders = &expanders
			_, err = caService.Apply(clusterAutoscalerArgs)
			Expect(err).ToNot(HaveOccurred())
			noDrift(clusterAutoscalerArgs)
			Expect(retrieveAutoscalerBody().Expanders()).To(Equal(expanders))

			By("Round-trip the kube_client_qps disable value and a non-canonical ratio")
			kubeClientQPS = -1
			clusterAutoscalerArgs.KubeClientQPS = new(kubeClientQPS)
			// "0.10" is in range and within the precision limit, so it must apply without drift:
			// the plan compares the configured value against the one the API returns. A failure
			// here means the API canonicalizes the ratio and users writing "0.10" would drift.
			clusterAutoscalerArgs.MaxFreeDifferenceRatio = new("0.10")
			_, err = caService.Apply(clusterAutoscalerArgs)
			Expect(err).ToNot(HaveOccurred())
			noDrift(clusterAutoscalerArgs)
			caBody = retrieveAutoscalerBody()
			Expect(caBody.KubeClientQPS()).To(Equal(kubeClientQPS))
			Expect(caBody.MaxFreeDifferenceRatio()).To(Equal("0.10"))
		}

		By("Remove configured settings and keep the remote values")
		removedMaxPodGracePeriod := retrieveAutoscalerBody().MaxPodGracePeriod()
		clusterAutoscalerArgs.MaxPodGracePeriod = nil
		clusterAutoscalerArgs.BalancingIgnoredLabels = nil
		_, err = caService.Apply(clusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())
		noDrift(clusterAutoscalerArgs)
		caBody = retrieveAutoscalerBody()
		Expect(caBody.MaxPodGracePeriod()).To(Equal(removedMaxPodGracePeriod))
		if supportsPhase2 {
			Expect(caBody.BalancingIgnoredLabels()).To(Equal(balancingIgnoredLabels))
		}

		if supportsPhase2 {
			By("Disable scale down with a sparse configuration")
			clusterAutoscalerArgs.ScaleDown = &exec.ScaleDown{Enabled: new(false)}
			_, err = caService.Apply(clusterAutoscalerArgs)
			Expect(err).ToNot(HaveOccurred())
			noDrift(clusterAutoscalerArgs)
			scaleDown := retrieveAutoscalerBody().ScaleDown()
			Expect(scaleDown).NotTo(BeNil())
			Expect(scaleDown.Enabled()).To(BeFalse())
			Expect(scaleDown.UnneededTime()).To(BeEmpty())
			Expect(scaleDown.UtilizationThreshold()).To(BeEmpty())
			Expect(scaleDown.DelayAfterAdd()).To(BeEmpty())
			Expect(scaleDown.DelayAfterDelete()).To(BeEmpty())
			Expect(scaleDown.DelayAfterFailure()).To(BeEmpty())

			By("Reject other scale down settings while scale down is disabled")
			clusterAutoscalerArgs.ScaleDown = &exec.ScaleDown{Enabled: new(false), UnneededTime: new("10m")}
			_, err = caService.Apply(clusterAutoscalerArgs)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("scale down cannot be disabled while unneeded_time is set"))
			clusterAutoscalerArgs.ScaleDown = &exec.ScaleDown{Enabled: new(false)}
		}

		By("Destroy the resource and keep the autoscaler in OCM")
		beforeDestroy := retrieveAutoscalerBody()
		destroyOutput, err := caService.Destroy()
		Expect(err).ToNot(HaveOccurred())
		Expect(destroyOutput).To(ContainSubstring("Cannot delete Hosted CP cluster autoscaler"))
		caAfterDestroy := retrieveAutoscalerBody()
		Expect(caAfterDestroy.MaxPodGracePeriod()).To(Equal(beforeDestroy.MaxPodGracePeriod()))
		Expect(caAfterDestroy.ResourceLimits().MaxNodesTotal()).To(Equal(maxNodesTotal))

		By("Import the autoscaler and confirm a clean plan")
		_, err = caService.Import("rhcs_hcp_cluster_autoscaler", clusterID)
		Expect(err).ToNot(HaveOccurred())
		noDrift(clusterAutoscalerArgs)

		By("Update the imported autoscaler")
		maxNodesTotal = 25
		clusterAutoscalerArgs.ResourceLimits = &exec.ResourceLimits{
			MaxNodesTotal: new(maxNodesTotal),
		}
		_, err = caService.Apply(clusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())
		noDrift(clusterAutoscalerArgs)
		Expect(retrieveAutoscalerBody().ResourceLimits().MaxNodesTotal()).To(Equal(maxNodesTotal))

		By("Destroy the imported resource from state")
		_, err = caService.Destroy()
		Expect(err).ToNot(HaveOccurred())
	})

	It("can reset the autoscaler to its defaults on destroy", ci.High, func() {
		if !profileHandler.Profile().IsHCP() {
			Skip("Test can run only on Hosted cluster")
		}

		var err error
		caService, err = profileHandler.Services().GetClusterAutoscalerService()
		Expect(err).NotTo(HaveOccurred())

		// The reset call needs the Clusters Service autoscaler reset API, shipped with the
		// Phase-2 settings on OpenShift 4.20 or newer.
		supportsPhase2, err := cms.SupportsHCPAutoscalerSettings(cms.RHCSConnection, clusterID)
		Expect(err).NotTo(HaveOccurred())
		if !supportsPhase2 {
			Skip("Resetting the HCP autoscaler to its defaults requires OpenShift 4.20 or newer")
		}

		retrieveAutoscalerBody := func() *cmsv1.ClusterAutoscaler {
			caResponse, err := cms.RetrieveClusterAutoscaler(cms.RHCSConnection, clusterID)
			Expect(err).NotTo(HaveOccurred())
			Expect(caResponse.Status()).To(Equal(http.StatusOK))
			return caResponse.Body()
		}

		// Reset once up front to capture the backend defaults, so the post-destroy state is
		// compared against the real defaults instead of merely "something else than 749".
		By("Capture the backend defaults with a first reset")
		caDeleteBody, err := cms.DeleteClusterAutoscaler(cms.RHCSConnection, clusterID)
		Expect(err).NotTo(HaveOccurred())
		// Any 2xx counts: the reset endpoint's exact success status is not pinned by the API model.
		Expect(caDeleteBody.Status()).To(BeNumerically("<", http.StatusBadRequest))
		defaultBody := retrieveAutoscalerBody()
		defaultMaxPodGracePeriod, defaultMaxPodGracePeriodSet := defaultBody.GetMaxPodGracePeriod()
		var defaultMaxNodesTotal *int
		if defaultBody.ResourceLimits() != nil {
			if value, exists := defaultBody.ResourceLimits().GetMaxNodesTotal(); exists {
				defaultMaxNodesTotal = &value
			}
		}

		// Values that the defaults cannot plausibly already be, so a reset is distinguishable
		// from a state-only destroy that leaves the remote values alone. Integers avoid the
		// string canonicalization the one-setting case already covers.
		maxPodGracePeriod := 749
		maxNodesTotal := 3
		// Guard the sentinels against colliding with a backend default, so the post-destroy
		// comparison cannot pass vacuously through a state-only destroy.
		if defaultMaxPodGracePeriodSet {
			Expect(defaultMaxPodGracePeriod).ToNot(Equal(maxPodGracePeriod))
		}
		if defaultMaxNodesTotal != nil {
			Expect(*defaultMaxNodesTotal).ToNot(Equal(maxNodesTotal))
		}
		clusterAutoscalerArgs := &exec.ClusterAutoscalerArgs{
			Cluster:           new(clusterID),
			MaxPodGracePeriod: new(maxPodGracePeriod),
			ResourceLimits: &exec.ResourceLimits{
				MaxNodesTotal: new(maxNodesTotal),
			},
			ResetOnDestroy: new(true),
		}
		_, err = caService.Apply(clusterAutoscalerArgs)
		Expect(err).ToNot(HaveOccurred())

		By("Confirm the configured values before destroying")
		caBody := retrieveAutoscalerBody()
		Expect(caBody.MaxPodGracePeriod()).To(Equal(maxPodGracePeriod))
		Expect(caBody.ResourceLimits().MaxNodesTotal()).To(Equal(maxNodesTotal))

		By("Destroy the resource and reset the autoscaler")
		destroyOutput, err := caService.Destroy()
		Expect(err).ToNot(HaveOccurred())
		Expect(destroyOutput).ToNot(ContainSubstring("Cannot delete Hosted CP cluster autoscaler"))

		By("Confirm the autoscaler still exists with its defaults restored")
		caBody = retrieveAutoscalerBody()
		if defaultMaxPodGracePeriodSet {
			value, exists := caBody.GetMaxPodGracePeriod()
			Expect(exists).To(BeTrue())
			Expect(value).To(Equal(defaultMaxPodGracePeriod))
		} else {
			_, exists := caBody.GetMaxPodGracePeriod()
			Expect(exists).To(BeFalse())
		}
		if defaultBody.ResourceLimits() != nil {
			Expect(caBody.ResourceLimits()).NotTo(BeNil())
		} else {
			Expect(caBody.ResourceLimits()).To(BeNil())
		}
		if defaultMaxNodesTotal != nil {
			value, exists := caBody.ResourceLimits().GetMaxNodesTotal()
			Expect(exists).To(BeTrue())
			Expect(value).To(Equal(*defaultMaxNodesTotal))
		}
	})

	It("can be validated against HCP cluster - [id:72526]", ci.Medium, func() {
		if !profileHandler.Profile().IsHCP() {
			Skip("Test can run only on Hosted cluster")
		}

		var err error
		caService, err = profileHandler.Services().GetClusterAutoscalerService()
		Expect(err).NotTo(HaveOccurred())

		defaultClusterAutoscalerArgs := func() *exec.ClusterAutoscalerArgs {
			return &exec.ClusterAutoscalerArgs{
				Cluster:        new(clusterID),
				ResourceLimits: &exec.ResourceLimits{},
			}
		}

		By("Try to create autoscaler with empty cluster ID")
		args := defaultClusterAutoscalerArgs()
		args.Cluster = helper.EmptyStringPointer
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Attribute cluster cluster ID may not be empty/blank string, got:"))

		By("Try to create autoscaler with wrong cluster ID")
		args = defaultClusterAutoscalerArgs()
		args.Cluster = new("wrong")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Cluster 'wrong' not found"))

		By("Create Autoscaler")
		args = defaultClusterAutoscalerArgs()
		_, err = caService.Apply(args)
		Expect(err).ToNot(HaveOccurred())

		By("Try to edit autoscaler with other cluster ID")
		clustersResp, err := cms.ListClusters(cms.RHCSConnection)
		Expect(err).ToNot(HaveOccurred())
		var otherClusterID string
		for _, cluster := range clustersResp.Items().Slice() {
			if cluster.ID() != clusterID {
				otherClusterID = cluster.ID()
				break
			}
		}
		if otherClusterID != "" {
			args = defaultClusterAutoscalerArgs()
			args.Cluster = new(otherClusterID)
			_, err = caService.Apply(args)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("Attribute cluster, cannot be changed from"))
		} else {
			Logger.Info("No other cluster accessible for testing this change")
		}

		By("Try to edit autoscaler `max_node_provision_time` with negative value")
		args = defaultClusterAutoscalerArgs()
		args.MaxNodeProvisionTime = new("-1h")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Only positive durations are allowed"))

		// The Phase-2 validators run before any API request, so they can be checked on any
		// cluster version even though the API only stores the values on 4.20 or newer.
		By("Try to edit autoscaler `expanders` with an unsupported value")
		args = defaultClusterAutoscalerArgs()
		args.Expanders = &[]string{"priority"}
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("must be one of"))

		By("Try to edit autoscaler `expanders` with a duplicate value")
		args = defaultClusterAutoscalerArgs()
		args.Expanders = &[]string{"Priority", "Priority"}
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Duplicate List Value"))

		By("Try to edit autoscaler `expanders` with Random not last")
		args = defaultClusterAutoscalerArgs()
		args.Expanders = &[]string{"Random", "Priority"}
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("must be the last entry"))

		By("Try to edit autoscaler `expanders` with too many entries")
		args = defaultClusterAutoscalerArgs()
		args.Expanders = &[]string{"Priority", "LeastWaste", "Random", "Priority"}
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("at least 1 elements and at most 3 elements"))

		By("Try to edit autoscaler `max_free_difference_ratio` out of range")
		args = defaultClusterAutoscalerArgs()
		args.MaxFreeDifferenceRatio = new("1.5")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("is out of range"))

		By("Try to edit autoscaler `max_free_difference_ratio` with a non numeric value")
		args = defaultClusterAutoscalerArgs()
		args.MaxFreeDifferenceRatio = new("ten")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("cannot be parsed to a float value"))

		By("Try to edit autoscaler `max_free_difference_ratio` with more than two decimal places")
		args = defaultClusterAutoscalerArgs()
		args.MaxFreeDifferenceRatio = new("0.123")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("must have at most 2 decimal places"))

		By("Try to edit autoscaler `kube_client_qps` out of range")
		args = defaultClusterAutoscalerArgs()
		args.KubeClientQPS = new(1001)
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Attribute kube_client_qps value must be between -1 and 1000"))

		By("Try to edit autoscaler `kube_client_burst` out of range")
		args = defaultClusterAutoscalerArgs()
		args.KubeClientBurst = new(0)
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Attribute kube_client_burst value must be between 1 and 2000"))

		By("Try to edit autoscaler with scale down disabled and another scale down setting")
		args = defaultClusterAutoscalerArgs()
		args.ScaleDown = &exec.ScaleDown{Enabled: new(false), UnneededTime: new("10m")}
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("scale down cannot be disabled while unneeded_time is set"))
	})

	It("can be validated against Classic cluster - [id:76199]", ci.Medium, func() {
		if profileHandler.Profile().IsHCP() {
			Skip("Test can run only on Classic cluster")
		}

		defaultClusterAutoscalerArgs := func() *exec.ClusterAutoscalerArgs {
			max := 1
			min := 0
			resourceRange := &exec.ResourceRange{
				Max: new(max),
				Min: new(min),
			}
			return &exec.ClusterAutoscalerArgs{
				Cluster: new(clusterID),
				ResourceLimits: &exec.ResourceLimits{
					Cores:  resourceRange,
					Memory: resourceRange,
				},
				ScaleDown: &exec.ScaleDown{},
			}
		}

		var err error
		caService, err = profileHandler.Services().GetClusterAutoscalerService()
		Expect(err).NotTo(HaveOccurred())

		if clusterAutoscalerStatusBefore == http.StatusOK {
			By("Delete current cluster autoscaler")
			caDeleteBody, err := cms.DeleteClusterAutoscaler(cms.RHCSConnection, clusterID)
			Expect(err).NotTo(HaveOccurred())
			Expect(caDeleteBody.Status()).To(Equal(http.StatusNoContent))
		}

		By("Try to create autoscaler with empty cluster ID")
		args := defaultClusterAutoscalerArgs()
		args.Cluster = helper.EmptyStringPointer
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Attribute cluster cluster ID may not be empty/blank string, got:"))

		By("Try to create autoscaler with wrong cluster ID")
		args = defaultClusterAutoscalerArgs()
		args.Cluster = new("wrong")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Cluster 'wrong' not found"))

		By("Create Autoscaler")
		args = defaultClusterAutoscalerArgs()
		_, err = caService.Apply(args)
		Expect(err).ToNot(HaveOccurred())

		By("Try to edit autoscaler with other cluster ID")
		clustersResp, err := cms.ListClusters(cms.RHCSConnection)
		Expect(err).ToNot(HaveOccurred())
		var otherClusterID string
		for _, cluster := range clustersResp.Items().Slice() {
			if cluster.ID() != clusterID {
				otherClusterID = cluster.ID()
				break
			}
		}
		if otherClusterID != "" {
			args = defaultClusterAutoscalerArgs()
			args.Cluster = new(otherClusterID)
			_, err = caService.Apply(args)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("Attribute cluster, cannot be changed from"))
		} else {
			Logger.Info("No other cluster accessible for testing this change")
		}

		By("Try to edit autoscaler `max_node_provision_time` with negative value")
		args = defaultClusterAutoscalerArgs()
		args.MaxNodeProvisionTime = new("-1h")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Only positive durations are allowed"))

		By("Try to edit autoscaler `unneeded_time` with negative value")
		args = defaultClusterAutoscalerArgs()
		args.ScaleDown.UnneededTime = new("-1h")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Only positive durations are allowed"))

		By("Try to edit autoscaler `delay_after_add` with negative value")
		args = defaultClusterAutoscalerArgs()
		args.ScaleDown.DelayAfterAdd = new("-3h")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Only positive durations are allowed"))

		By("Try to edit autoscaler `delay_after_delete` with negative value")
		args = defaultClusterAutoscalerArgs()
		args.ScaleDown.DelayAfterDelete = new("-3h")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Only positive durations are allowed"))

		By("Try to edit autoscaler `delay_after_failure` with negative value")
		args = defaultClusterAutoscalerArgs()
		args.ScaleDown.DelayAfterFailure = new("-3h")
		_, err = caService.Apply(args)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Only positive durations are allowed"))
	})
})
