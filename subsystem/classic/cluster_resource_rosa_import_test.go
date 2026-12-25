/*
Copyright (c) 2021 Red Hat, Inc.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

  http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package classic

import (
	"fmt"
	"net/http"
	"strings"

	. "github.com/onsi/ginkgo/v2/dsl/core"             // nolint
	. "github.com/onsi/gomega"                         // nolint
	. "github.com/onsi/gomega/ghttp"                   // nolint
	. "github.com/openshift-online/ocm-sdk-go/testing" // nolint

	"github.com/terraform-redhat/terraform-provider-rhcs/build"
	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

var _ = Describe("rhcs_cluster_rosa_classic - import", func() {
	const template = `{
		"id": "123",
		"name": "my-cluster",
		"domain_prefix": "my-cluster",
		"region": {
		  "id": "us-west-1"
		},
		"aws": {
			"ec2_metadata_http_tokens": "optional",
			"sts": {
				"oidc_endpoint_url": "https://127.0.0.1",
				"thumbprint": "111111",
				"role_arn": "",
				"support_role_arn": "",
				"instance_iam_roles" : {
					"master_role_arn" : "",
					"worker_role_arn" : ""
				},
				"operator_role_prefix" : "test"
			}
		},
		"multi_az": true,
		"api": {
		  "url": "https://my-api.example.com"
		},
		"console": {
		  "url": "https://my-console.example.com"
		},
		"network": {
		  "machine_cidr": "10.0.0.0/16",
		  "service_cidr": "172.30.0.0/16",
		  "pod_cidr": "10.128.0.0/14",
		  "host_prefix": 23
		},
		"nodes": {
			"availability_zones": [
				"us-west-1a",
				"us-west-1b",
				"us-west-1c"
			],
			"compute": 3,
			"compute_machine_type": {
				"id": "r5.xlarge"
			}
		},
		"version": {
			"id": "4.10.0",
			"raw_id": "4.10.0"
		}
	}`
	Context("rhcs_cluster_rosa_classic - import", func() {
		It("leaves replicas null on import with empty config", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "add",
						  "path": "/aws",
						  "value": {
							  "ec2_metadata_http_tokens": "optional",
							  "sts" : {
								  "oidc_endpoint_url": "https://127.0.0.1",
								  "thumbprint": "111111",
								  "role_arn": "",
								  "support_role_arn": "",
								  "instance_iam_roles" : {
									"master_role_arn" : "",
									"worker_role_arn" : ""
								  },
								  "operator_role_prefix" : "test"
							  }
						  }
						},
						{
						  "op": "add",
						  "path": "/nodes",
						  "value": {
							"availability_zones": [
								"us-west-1a",
								"us-west-1b",
								"us-west-1c"
							],
							"compute": 3,
							"compute_machine_type": {
								"id": "r5.xlarge"
							}
						  }
						}]`),
				),
			)

			Terraform.Source(`
			  resource "rhcs_cluster_rosa_classic" "my_cluster" { }
			`)
			runOutput := Terraform.Import("rhcs_cluster_rosa_classic.my_cluster", "123")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.10.0"))
			Expect(resource).To(MatchJQ(".attributes.replicas", nil))
		})

		It("leaves replicas null on import when compute is inflated (two pools)", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "add",
						  "path": "/aws",
						  "value": {
							  "ec2_metadata_http_tokens": "optional",
							  "sts" : {
								  "oidc_endpoint_url": "https://127.0.0.1",
								  "thumbprint": "111111",
								  "role_arn": "",
								  "support_role_arn": "",
								  "instance_iam_roles" : {
									"master_role_arn" : "",
									"worker_role_arn" : ""
								  },
								  "operator_role_prefix" : "test"
							  }
						  }
						},
						{
						  "op": "add",
						  "path": "/nodes",
						  "value": {
							"availability_zones": [
								"us-west-1a",
								"us-west-1b",
								"us-west-1c"
							],
							"compute": 15,
							"compute_machine_type": {
								"id": "r5.xlarge"
							}
						  }
						}]`),
				),
			)

			Terraform.Source(`
			  resource "rhcs_cluster_rosa_classic" "my_cluster" { }
			`)
			runOutput := Terraform.Import("rhcs_cluster_rosa_classic.my_cluster", "123")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", nil))
		})

		It("leaves replicas null on import when compute is high and no worker pool exists", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "add",
						  "path": "/nodes",
						  "value": {
							"availability_zones": ["us-west-1a"],
							"compute": 15,
							"compute_machine_type": {"id": "r5.xlarge"}
						  }
						}]`),
				),
			)
			Terraform.Source(`resource "rhcs_cluster_rosa_classic" "my_cluster" {}`)
			Expect(Terraform.Import("rhcs_cluster_rosa_classic.my_cluster", "123").ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", nil))
		})

		It("leaves replicas null on import when worker pool uses autoscaling", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "add",
						  "path": "/nodes",
						  "value": {
							"availability_zones": ["us-west-1a"],
							"compute": 15,
							"compute_machine_type": {"id": "r5.xlarge"}
						  }
						}]`),
				),
			)
			Terraform.Source(`resource "rhcs_cluster_rosa_classic" "my_cluster" {}`)
			Expect(Terraform.Import("rhcs_cluster_rosa_classic.my_cluster", "123").ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", nil))
		})

	})

	Context("FIPS", func() {
		const fipsImportConfig = `
			resource "rhcs_cluster_rosa_classic" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						master_role_arn = "",
						worker_role_arn = "",
					}
				}
				%s
			}`
		const clusterRoute = "/api/clusters_mgmt/v1/clusters/123"
		// The account, ready state and OCM properties make the imported cluster match the
		// configuration and accept updates, as a cluster returned by OCM does.
		const accountOp = `{"op": "add", "path": "/aws/account_id", "value": "123456789012"}`
		const readyOp = `{"op": "add", "path": "/state", "value": "ready"}`
		propertiesOp := `{"op": "add", "path": "/properties", "value": {
			"rosa_tf_version": "` + build.Version + `",
			"rosa_tf_commit": "` + build.Commit + `"
		}}`
		const fipsEnabledOp = `{"op": "add", "path": "/fips", "value": true}`
		const workloadMonitoringDisabledOp = `{"op": "add", "path": "/disable_user_workload_monitoring", "value": true}`

		clusterPatch := func(ops ...string) string {
			return "[" + strings.Join(append([]string{accountOp, readyOp, propertiesOp}, ops...), ",") + "]"
		}
		expectClusterGet := func(ops ...string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterRoute),
					RespondWithPatchedJSON(http.StatusOK, template, clusterPatch(ops...)),
				),
			)
		}
		importCluster := func() {
			GinkgoHelper()
			Terraform.Source(`resource "rhcs_cluster_rosa_classic" "my_cluster" {}`)
			Expect(Terraform.Import("rhcs_cluster_rosa_classic.my_cluster", "123").ExitCode).To(BeZero())
		}

		It("records fips for a FIPS cluster and plans no change when fips is omitted", func() {
			expectClusterGet(fipsEnabledOp)
			importCluster()
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.fips", true))

			expectClusterGet(fipsEnabledOp)
			Terraform.Source(fmt.Sprintf(fipsImportConfig, ""))
			// -detailed-exitcode exits 0 for an empty plan and 2 when changes are planned.
			runOutput := Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("keeps a null fips for a cluster without FIPS, as earlier provider versions stored it", func() {
			expectClusterGet()
			importCluster()
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.fips", nil))

			expectClusterGet()
			Terraform.Source(fmt.Sprintf(fipsImportConfig, ""))
			runOutput := Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())

			// An unrelated change must carry the null fips through the plan rather than
			// marking it unknown, which the immutability check would reject on apply.
			expectClusterGet()
			Terraform.Source(fmt.Sprintf(fipsImportConfig, "disable_workload_monitoring = true"))
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(Equal(2))
			runOutput.VerifyOutputContainsSubstring("disable_workload_monitoring")
			runOutput.VerifyOutputDoesNotContainSubstring("fips")

			expectClusterGet()
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, clusterRoute),
					VerifyJQ(`.disable_user_workload_monitoring`, true),
					VerifyJQ(`.fips`, nil),
					RespondWithPatchedJSON(http.StatusOK, template, clusterPatch(workloadMonitoringDisabledOp)),
				),
			)
			expectClusterGet(workloadMonitoringDisabledOp)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", nil))
			Expect(resource).To(MatchJQ(".attributes.disable_workload_monitoring", true))
		})
	})
})
