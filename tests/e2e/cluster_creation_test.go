// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	v1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/ci"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/cms"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/config"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/openshift"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/profilehandler"
)

var _ = Describe("Create cluster", func() {
	It("CreateClusterByProfile", ci.Day1Prepare,
		func() {
			// Generate/build cluster by profile selected
			profileHandler, err := profilehandler.NewProfileHandlerFromYamlFile()
			Expect(err).ToNot(HaveOccurred())
			clusterID, err := profileHandler.CreateRHCSClusterByProfile(token)
			Expect(err).ToNot(HaveOccurred())
			Expect(clusterID).ToNot(BeEmpty())
			//TODO: implement waiter for  the private cluster once bastion is implemented
			if config.IsWaitForOperators() && !profileHandler.Profile().IsPrivate() {
				// WaitClusterOperatorsToReadyStatus will wait for cluster operators ready
				timeout := 60
				err = openshift.WaitForOperatorsToBeReady(cms.RHCSConnection, clusterID, timeout)
				Expect(err).ToNot(HaveOccurred())
			}
		})

	It("Cluster can be recreated if it was not deleted from tf - [id:66071]", ci.Day3, ci.Medium,
		func() {
			profileHandler, err := profilehandler.NewProfileHandlerFromYamlFile()
			Expect(err).ToNot(HaveOccurred())
			originalClusterID := clusterID

			By("Delete cluster via OCM")
			resp, err := cms.DeleteCluster(cms.RHCSConnection, clusterID)
			Expect(err).ToNot(HaveOccurred())
			Expect(resp.Status()).To(Equal(constants.HTTPNoContent))

			By("Wait for the cluster deleted from OCM")
			err = cms.WaitClusterDeleted(cms.RHCSConnection, clusterID)
			Expect(err).ToNot(HaveOccurred())

			By("Create cluster again")
			clusterService, err := profileHandler.Services().GetClusterService()
			Expect(err).ToNot(HaveOccurred())
			clusterArgs, err := clusterService.ReadTFVars()
			Expect(err).ToNot(HaveOccurred())
			_, err = clusterService.Apply(clusterArgs)
			Expect(err).ToNot(HaveOccurred())
			clusterOutput, err := clusterService.Output()
			Expect(err).ToNot(HaveOccurred())
			Expect(clusterOutput.ClusterID).ToNot(BeEmpty())
			Expect(clusterOutput.ClusterID).ToNot(Equal(originalClusterID))
		})

	It("cluster waiter should fail on error/uninstalling cluster - [id:74472]", ci.Day1Supplemental, ci.Medium,
		func() {
			By("Retrieve random profile")
			profileHandler, err := profilehandler.NewRandomProfileHandler()
			Expect(err).ToNot(HaveOccurred())

			By("Retrieve cluster with error/uninstalling status")
			params := map[string]any{
				"search": "status.state='error' or status.state='uninstalling'",
				"size":   -1,
			}
			resp, err := cms.ListClusters(cms.RHCSConnection, params)
			Expect(err).ToNot(HaveOccurred())
			clusters := resp.Items().Slice()

			if len(clusters) <= 0 {
				Skip("No cluster in 'error' or 'uninstalling' state to launch this case")
			}
			cluster := clusters[0]

			By("Wait for cluster")
			cwService, err := profileHandler.Services().GetClusterWaiterService()
			Expect(err).ToNot(HaveOccurred())
			clusterWaiterArgs := exec.ClusterWaiterArgs{
				Cluster:      new(cluster.ID()),
				TimeoutInMin: new(10),
			}
			_, err = cwService.Apply(&clusterWaiterArgs)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).Should(ContainSubstring(`Waiting for cluster creation finished with error`))
		})

	// FIXME: id:74473 disabled - it was contributing a redundant full real-cluster create/destroy
	// cycle to rosa-day1-supplemental-f3's 2h budget, causing suite timeouts. The happy-path
	// internal-wait-to-ready behavior it exercises is already covered by subsystem tests
	// (subsystem/classic and subsystem/hcp cluster resource tests, "wait_for_create_complete"
	// cases) and by the default wait_for_cluster=true path most other e2e cluster-creation specs
	// already exercise against real infra. Revisit before deleting outright - confirm with
	// whoever owns test-case id:74473 tracking.
	/*
		It("Cluster can be created within internal cluster waiter - [id:74473]", ci.Day1Supplemental, ci.Medium,
			func() {
				By("Retrieve random profile")
				profileHandler, err := profilehandler.NewRandomProfileHandler()
				Expect(err).ToNot(HaveOccurred())

				By("Retrieve creation args")
				defer func() {
					By("Clean resources")
					profileHandler.DestroyRHCSClusterResources(token)
				}()
				clusterArgs, err := profileHandler.GenerateClusterCreationArgs(token)
				Expect(err).ToNot(HaveOccurred())
				clusterArgs.DisableClusterWaiter = new(true)

				By("Create cluster")
				clusterService, err := profileHandler.Services().GetClusterService()
				Expect(err).ToNot(HaveOccurred())
				_, err = clusterService.Apply(clusterArgs)
				Expect(err).ToNot(HaveOccurred())
			})
	*/

	It("Cluster can be created without cluster waiter - [id:74748]", ci.Day1Supplemental, ci.Medium,
		func() {
			By("Retrieve random profile")
			profileHandler, err := profilehandler.NewRandomProfileHandler()
			Expect(err).ToNot(HaveOccurred())

			By("Retrieve creation args")
			defer func() {
				By("Clean resources")
				profileHandler.DestroyRHCSClusterResources(token)
			}()
			clusterArgs, err := profileHandler.GenerateClusterCreationArgs(token)
			Expect(err).ToNot(HaveOccurred())
			clusterArgs.WaitForCluster = new(false)

			By("Create cluster")
			clusterService, err := profileHandler.Services().GetClusterService()
			Expect(err).ToNot(HaveOccurred())
			_, err = clusterService.Apply(clusterArgs)
			Expect(err).ToNot(HaveOccurred())

			By("Verify the cluster was created")
			clusterOut, err := clusterService.Output()
			Expect(err).ToNot(HaveOccurred())
			Expect(clusterOut.ClusterID).ToNot(BeEmpty())
			// Only the cluster's existence is checked. Its lifecycle state is deliberately not
			// asserted: it depends on how far OCM happened to progress, so it is not a stable
			// signal and does not establish whether a waiter ran.
			_, err = cms.RetrieveClusterDetail(cms.RHCSConnection, clusterOut.ClusterID)
			Expect(err).ToNot(HaveOccurred())

			// With wait_for_cluster = false the manifests set count = 0 on rhcs_cluster_wait, so
			// that resource must be absent from the Terraform state. That the cluster resource
			// itself skips the provider's inline readiness waiter is asserted deterministically
			// by the subsystem specs in subsystem/classic/cluster_resource_rosa_create_test.go
			// and subsystem/hcp/cluster_resource_test.go, which count the readiness requests
			// reaching the mocked OCM API. The attribute values read below record the applied
			// configuration; on their own they are not evidence that the waiter was skipped.
			By("Verify the cluster resource recorded the disabled waiter configuration")
			clusterResourceType, clusterResourceName := "rhcs_cluster_rosa_classic", "rosa_sts_cluster"
			if profileHandler.Profile().IsHCP() {
				clusterResourceType, clusterResourceName = "rhcs_cluster_rosa_hcp", "rosa_hcp_cluster"
			}
			// Reading the cluster resource first is a control: it proves the state file exists,
			// parses, and holds resources, so the waiter lookup below can only fail because the
			// waiter resource is absent - not because the state could not be read.
			clusterResource, err := clusterService.GetStateResource(clusterResourceType, clusterResourceName)
			Expect(err).ToNot(HaveOccurred())
			// DigObject rather than DigBool: DigBool reports false for a missing attribute, which
			// would make these assertions pass even if the attribute were renamed or removed.
			Expect(helper.DigObject(clusterResource, "instances", 0, "attributes",
				"wait_for_create_complete")).To(BeFalse())
			if profileHandler.Profile().IsHCP() {
				Expect(helper.DigObject(clusterResource, "instances", 0, "attributes",
					"wait_for_std_compute_nodes_complete")).To(BeFalse())
			}

			By("Verify the standalone cluster waiter resource was not created")
			waiterResourceType, waiterResourceName := "rhcs_cluster_wait", "rosa_cluster"
			_, waiterStateErr := clusterService.GetStateResource(waiterResourceType, waiterResourceName)
			Expect(waiterStateErr).To(HaveOccurred())
			// Match the specific "not found" message: a missing or unparsable state file reports a
			// different error, and must not be mistaken for the waiter being absent.
			Expect(waiterStateErr.Error()).To(ContainSubstring(fmt.Sprintf(
				"no resource named %s of type %s is found", waiterResourceName, waiterResourceType)))
		})

	It("HCP Cluster can be destroyed without waiting - [id:72500]", ci.Day3, ci.High,
		func() {
			profileHandler, err := profilehandler.NewProfileHandlerFromYamlFile()
			Expect(err).ToNot(HaveOccurred())

			By("Retrieve creation args")
			clusterService, err := profileHandler.Services().GetClusterService()
			Expect(err).ToNot(HaveOccurred())
			clusterArgs, err := clusterService.ReadTFVars()
			Expect(err).ToNot(HaveOccurred())
			clusterArgs.DisableWaitingInDestroy = new(true)

			By("Apply changes")
			_, err = clusterService.Apply(clusterArgs)
			Expect(err).ToNot(HaveOccurred())

			By("Destroy cluster")
			_, err = clusterService.Destroy()
			Expect(err).ToNot(HaveOccurred())

			// Give some time for OCM to update
			time.Sleep(5 * time.Second)

			By("Verify cluster is in uninstalling state")
			clusterResp, err := cms.RetrieveClusterDetail(cms.RHCSConnection, clusterID)
			Expect(err).ToNot(HaveOccurred())
			Expect(clusterResp.Body().State()).To(Equal(v1.ClusterStateUninstalling))
		})
})
