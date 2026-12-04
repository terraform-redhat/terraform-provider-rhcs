/*
Copyright (c) 2024 Red Hat, Inc.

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

package hcp

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"                      // nolint
	. "github.com/onsi/gomega"                         // nolint
	. "github.com/onsi/gomega/ghttp"                   // nolint
	. "github.com/openshift-online/ocm-sdk-go/testing" // nolint

	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

func autoscalerAttributes(overrides map[string]any) map[string]any {
	attributes := map[string]any{
		"cluster":                   "123",
		"max_pod_grace_period":      nil,
		"pod_priority_threshold":    nil,
		"max_node_provision_time":   nil,
		"balancing_ignored_labels":  nil,
		"expanders":                 nil,
		"max_free_difference_ratio": nil,
		"kube_client_qps":           nil,
		"kube_client_burst":         nil,
		"resource_limits":           nil,
		"scale_down":                nil,
		"reset_on_destroy":          false,
	}
	for name, value := range overrides {
		attributes[name] = value
	}
	return attributes
}

func receivedMethodCount(method string) int {
	count := 0
	for _, request := range TestServer.ReceivedRequests() {
		if request.Method == method {
			count++
		}
	}
	return count
}

var _ = Describe("Hcp Cluster Autoscaler", func() {
	Context("creation", func() {
		It("fails if cluster ID is empty", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = ""
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute cluster cluster ID may not be empty/blank string")
		})
		It("fails if given an invalid duration string", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_node_provision_time = "1"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Value '1' cannot be parsed to a duration string")
		})

		It("fails if given an invalid scale down duration string", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						unneeded_time = "1"
					}
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Value '1' cannot be parsed to a duration string")
		})

		It("fails if an expander is not an allowed value", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					expanders = ["priority"]
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("must be one of")
		})

		It("fails if an expander is repeated", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					expanders = ["Priority", "Priority"]
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Duplicate List Value")
		})

		It("fails if Random is not the last expander", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					expanders = ["Random", "Priority"]
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("must be the last entry")
		})

		It("fails if there are more than three expanders", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					expanders = ["Priority", "LeastWaste", "Random", "Priority"]
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("at least 1 elements and at most 3 elements")
		})

		It("fails if kube_client_qps is out of range", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					kube_client_qps = 1001
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute kube_client_qps value must be between -1 and 1000")
		})

		It("fails if kube_client_qps is below minus one", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					kube_client_qps = -2
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute kube_client_qps value must be between -1 and 1000")
		})

		It("fails if kube_client_burst is below one", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					kube_client_burst = 0
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute kube_client_burst value must be between 1 and 2000")
		})

		It("fails if kube_client_burst is above 2000", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					kube_client_burst = 2001
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute kube_client_burst value must be between 1 and 2000")
		})

		It("fails if the max free difference ratio is out of range", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_free_difference_ratio = "1.5"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Value '1.500000' is out of range")
		})

		It("fails if the max free difference ratio is not a number", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_free_difference_ratio = "abc"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("cannot be parsed to a float value")
		})

		It("fails if the max free difference ratio is not finite", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_free_difference_ratio = "NaN"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("is out of range")
		})

		It("fails if the scale down utilization threshold is out of range", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						utilization_threshold = "1.5"
					}
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Value '1.500000' is out of range")
		})

		It("fails if the scale down utilization threshold is not finite", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						utilization_threshold = "NaN"
					}
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("is out of range")
		})

		It("fails if max_pod_grace_period is negative", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_pod_grace_period = -1
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("max_pod_grace_period value must be at least 0")
		})

		It("fails if max_nodes_total is negative", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					resource_limits = {
						max_nodes_total = -1
					}
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("max_nodes_total value must be at least 0")
		})

		It("fails if the max free difference ratio has more than two decimal places", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_free_difference_ratio = "0.123"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("must have at most 2 decimal places")
		})

		It("fails if the max free difference ratio rounds to two decimal places", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_free_difference_ratio = "0.150000000001"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("must have at most 2 decimal places")
		})

		It("accepts a max free difference ratio with two decimal places", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{"id":"123","state":"ready"}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ("del(.kind)", map[string]any{
						"max_free_difference_ratio": "0.15",
					}),
					RespondWithJSON(http.StatusOK,
						`{"kind":"ClusterAutoscaler","max_free_difference_ratio":"0.15"}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_free_difference_ratio = "0.15"
				}
			`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			attributes := Terraform.Resource("rhcs_hcp_cluster_autoscaler", "cluster_autoscaler").(map[string]any)["attributes"].(map[string]any)
			Expect(attributes["max_free_difference_ratio"]).To(Equal("0.15"))
		})

		It("fails to find a matching cluster object", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusNotFound, `
						{
							"kind": "Error",
							"id": "404",
							"href": "/api/clusters_mgmt/v1/errors/404",
							"code": "CLUSTERS-MGMT-404",
							"reason": "Cluster '123' not found",
							"operation_id": "96ae3bc2-dd56-4640-8092-4703c81ad2c1"
						}
					`),
				),
			)

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Cluster '123' not found")
		})

		It("successfully creates a cluster-autoscaler object", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "Cluster",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"name": "cluster",
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "Cluster",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"name": "cluster",
							"state": "ready"
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ(".max_pod_grace_period", float64(1)),
					VerifyJQ(".pod_priority_threshold", float64(-10)),
					VerifyJQ(".max_node_provision_time", "1h"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"max_pod_grace_period": 1,
							"pod_priority_threshold": -10,
							"max_node_provision_time": "1h"
						}
					`),
				),
			)

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_pod_grace_period = 1
					pod_priority_threshold = -10
					max_node_provision_time = "1h"
				}
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})
	})

	Context("sparse scale down PATCH", func() {
		BeforeEach(func() {
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK, `{"kind":"ClusterAutoscaler","scale_down":{"enabled":false}}`))
		})

		It("applies a disabled scale down without other scale down fields", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{"id":"123","state":"ready"}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ("del(.kind)", map[string]any{
						"scale_down": map[string]any{"enabled": false},
					}),
					RespondWithJSON(http.StatusOK, `{"kind":"ClusterAutoscaler","scale_down":{"enabled":false}}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						enabled = false
					}
				}
			`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
		})

		It("rejects other scale down settings when the disabled state is inherited", func() {
			Terraform.Source(`resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" { cluster = "123" }`)
			Expect(Terraform.Import("rhcs_hcp_cluster_autoscaler.cluster_autoscaler", "123").ExitCode).To(BeZero())

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						unneeded_time = "10m"
					}
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("scale down cannot be disabled while unneeded_time is set")
		})

		It("rejects other scale down settings while disabled", func() {
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						enabled       = false
						unneeded_time = "10m"
					}
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("scale down cannot be disabled while unneeded_time is set")
		})

		It("sends only the enabled flag when a configured scale down is turned off", func() {
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK,
					`{"kind":"ClusterAutoscaler","scale_down":{"enabled":true,"unneeded_time":"10m"}}`))

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						enabled       = true
						unneeded_time = "10m"
					}
				}
			`)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{"id":"123","state":"ready"}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ("del(.kind)", map[string]any{
						"scale_down": map[string]any{"enabled": true, "unneeded_time": "10m"},
					}),
					RespondWithJSON(http.StatusOK,
						`{"kind":"ClusterAutoscaler","scale_down":{"enabled":true,"unneeded_time":"10m"}}`),
				),
			)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			// Turning scale down off must not inherit the subfield from state: only the enabled
			// flag goes on the wire, so the API clears the rest of the block.
			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					scale_down = {
						enabled = false
					}
				}
			`)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ("del(.kind)", map[string]any{
						"scale_down": map[string]any{"enabled": false},
					}),
					RespondWithJSON(http.StatusOK,
						`{"kind":"ClusterAutoscaler","scale_down":{"enabled":false}}`),
				),
			)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			attributes := Terraform.Resource("rhcs_hcp_cluster_autoscaler", "cluster_autoscaler").(map[string]any)["attributes"].(map[string]any)
			scaleDown := attributes["scale_down"].(map[string]any)
			Expect(scaleDown["enabled"]).To(BeFalse())
			Expect(scaleDown["unneeded_time"]).To(BeNil())
		})
	})

	Context("backend defaults", func() {
		const autoscaler = `{
			"kind": "ClusterAutoscaler",
			"max_pod_grace_period": 600,
			"pod_priority_threshold": -10,
			"max_node_provision_time": "15m",
			"balancing_ignored_labels": ["foo"],
			"expanders": ["Priority", "LeastWaste"],
			"max_free_difference_ratio": "0.1",
			"kube_client_qps": 200,
			"kube_client_burst": 300,
			"resource_limits": {"max_nodes_total": 180},
			"scale_down": {
				"enabled": true,
				"unneeded_time": "10m",
				"utilization_threshold": "0.5",
				"delay_after_add": "1m",
				"delay_after_delete": "2m",
				"delay_after_failure": "3m"
			}
		}`
		const clusterOnly = `resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" { cluster = "123" }`

		BeforeEach(func() {
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK, autoscaler))
		})

		DescribeTable("accepts persisted defaults without drift", func(config string, patch map[string]any) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{"id":"123","state":"ready"}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ("del(.kind)", patch),
					RespondWithJSON(http.StatusOK, autoscaler),
				),
			)
			Terraform.Source(`resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
				cluster = "123"
				` + config + `
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			actualResource := Terraform.Resource("rhcs_hcp_cluster_autoscaler", "cluster_autoscaler").(map[string]any)
			Expect(actualResource["attributes"]).To(Equal(autoscalerAttributes(map[string]any{
				"max_pod_grace_period": float64(600), "pod_priority_threshold": float64(-10),
				"max_node_provision_time":   "15m",
				"balancing_ignored_labels":  []any{"foo"},
				"expanders":                 []any{"Priority", "LeastWaste"},
				"max_free_difference_ratio": "0.1",
				"kube_client_qps":           float64(200),
				"kube_client_burst":         float64(300),
				"resource_limits":           map[string]any{"max_nodes_total": float64(180)},
				"scale_down": map[string]any{
					"enabled": true, "unneeded_time": "10m", "utilization_threshold": "0.5",
					"delay_after_add": "1m", "delay_after_delete": "2m", "delay_after_failure": "3m",
				},
			})))
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())

			By("retaining remote values when configuration is removed, not resetting them")
			Terraform.Source(clusterOnly)
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
			Expect(TestServer.ReceivedRequests()).To(HaveLen(4))
		},
			Entry("with only cluster configured", "", map[string]any{}),
			Entry("with one scalar configured", `max_node_provision_time = "15m"`,
				map[string]any{"max_node_provision_time": "15m"}),
			Entry("with an empty resource limits object", `resource_limits = {}`,
				map[string]any{"resource_limits": map[string]any{}}),
			Entry("with all attributes configured", `
				max_pod_grace_period = 600
				pod_priority_threshold = -10
				max_node_provision_time = "15m"
				balancing_ignored_labels = ["foo"]
				expanders = ["Priority", "LeastWaste"]
				max_free_difference_ratio = "0.1"
				kube_client_qps = 200
				kube_client_burst = 300
				resource_limits = { max_nodes_total = 180 }
				scale_down = {
					enabled = true
					unneeded_time = "10m"
					utilization_threshold = "0.5"
					delay_after_add = "1m"
					delay_after_delete = "2m"
					delay_after_failure = "3m"
				}
			`, map[string]any{
				"max_pod_grace_period": float64(600), "pod_priority_threshold": float64(-10),
				"max_node_provision_time":   "15m",
				"balancing_ignored_labels":  []any{"foo"},
				"expanders":                 []any{"Priority", "LeastWaste"},
				"max_free_difference_ratio": "0.1",
				"kube_client_qps":           float64(200),
				"kube_client_burst":         float64(300),
				"resource_limits":           map[string]any{"max_nodes_total": float64(180)},
				"scale_down": map[string]any{
					"enabled": true, "unneeded_time": "10m", "utilization_threshold": "0.5",
					"delay_after_add": "1m", "delay_after_delete": "2m", "delay_after_failure": "3m",
				},
			}),
			Entry("with an explicitly configured scale down subset", `
				scale_down = { enabled = true }
			`, map[string]any{"scale_down": map[string]any{"enabled": true}}),
		)

		DescribeTable("accepts a newly populated nested default during an update", func(resourceLimitsConfig string, patchLimits any) {
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK, `{
					"max_pod_grace_period":600,"pod_priority_threshold":-10,
					"max_node_provision_time":"20m","resource_limits":{}
				}`))
			Terraform.Source(clusterOnly)
			Expect(Terraform.Import("rhcs_hcp_cluster_autoscaler.cluster_autoscaler", "123").ExitCode).To(BeZero())
			TestServer.AppendHandlers(CombineHandlers(
				VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
				VerifyJQ(".resource_limits", patchLimits),
				RespondWithJSON(http.StatusOK, autoscaler),
			))
			Terraform.Source(`resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
				cluster = "123"
				max_node_provision_time = "15m"
				` + resourceLimitsConfig + `
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK, autoscaler))
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
		},
			Entry("with an empty configured parent", "resource_limits = {}", map[string]any{}),
			Entry("with an omitted parent", "", nil),
		)

		It("imports defaults and preserves them during a partial update", func() {
			Terraform.Source(clusterOnly)
			Expect(Terraform.Import("rhcs_hcp_cluster_autoscaler.cluster_autoscaler", "123").ExitCode).To(BeZero())
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
			TestServer.AppendHandlers(CombineHandlers(
				VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
				VerifyJQ("del(.kind)", map[string]any{
					"max_pod_grace_period": float64(600), "pod_priority_threshold": float64(-10),
					"max_node_provision_time": "20m",
				}),
				RespondWithJSON(http.StatusOK, `{
					"max_pod_grace_period":600,"pod_priority_threshold":-10,
					"max_node_provision_time":"20m","resource_limits":{"max_nodes_total":180}
				}`),
			))
			Terraform.Source(`resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
				cluster = "123"
				max_node_provision_time = "20m"
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK, `{
					"max_pod_grace_period":600,"pod_priority_threshold":-10,
					"max_node_provision_time":"20m","resource_limits":{"max_nodes_total":180}
				}`))
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
		})
	})

	Context("importing", func() {
		It("fails if resource does not exist in OCM", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusNotFound, `
						{
							"kind": "Error",
							"id": "404",
							"href": "/api/clusters_mgmt/v1/errors/404",
							"code": "CLUSTERS-MGMT-404",
							"reason": "Autoscaler for cluster ID '123' is not found",
							"operation_id": "96ae3bc2-dd56-4640-8092-4703c81ad2c1"
						}
					`),
				),
			)

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
				}
	    	`)
			runOutput := Terraform.Import("rhcs_hcp_cluster_autoscaler.cluster_autoscaler", "123")
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Cannot import non-existent remote object")
		})

		It("succeeds if resource exists in OCM", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"href": "/api/clusters_mgmt/v1/clusters/123/autoscaler",
							"max_node_provision_time": "1h"
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"href": "/api/clusters_mgmt/v1/clusters/123/autoscaler",
							"max_node_provision_time": "1h"
						}
					`),
				),
			)

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
				}
	    	`)
			runOutput := Terraform.Import("rhcs_hcp_cluster_autoscaler.cluster_autoscaler", "123")
			Expect(runOutput.ExitCode).To(BeZero())

			actualResource, ok := Terraform.Resource("rhcs_hcp_cluster_autoscaler", "cluster_autoscaler").(map[string]any)
			Expect(ok).To(BeTrue(), "Type conversion failed for the received resource state")

			Expect(actualResource["attributes"]).To(Equal(
				autoscalerAttributes(map[string]any{"max_node_provision_time": "1h"}),
			))
		})
	})

	Context("updating", func() {

		It("successfully applies the changes in OCM", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "Cluster",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"name": "cluster",
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "Cluster",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"name": "cluster",
							"state": "ready"
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					VerifyJQ(".max_node_provision_time", "2h"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"href": "/api/clusters_mgmt/v1/clusters/123/autoscaler",
							"max_node_provision_time": "2h"
						}
					`),
				),
			)

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
					max_node_provision_time = "2h"
				}
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			actualResource, ok := Terraform.Resource("rhcs_hcp_cluster_autoscaler", "cluster_autoscaler").(map[string]any)
			Expect(ok).To(BeTrue(), "Type conversion failed for the received resource state")

			Expect(actualResource["attributes"]).To(Equal(
				autoscalerAttributes(map[string]any{"max_node_provision_time": "2h"}),
			))
		})
	})

	Context("reset on destroy", func() {
		const autoscalerJSON = `{"kind":"ClusterAutoscaler","max_node_provision_time":"2h"}`
		const config = `
			resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
				cluster                 = "123"
				max_node_provision_time = "2h"
				reset_on_destroy        = true
			}
		`

		BeforeEach(func() {
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler",
				RespondWithJSON(http.StatusOK, autoscalerJSON))
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{"id":"123","state":"ready"}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusOK, autoscalerJSON),
				),
			)
			Terraform.Source(config)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			actualResource := Terraform.Resource("rhcs_hcp_cluster_autoscaler", "cluster_autoscaler").(map[string]any)
			Expect(actualResource["attributes"]).To(Equal(autoscalerAttributes(map[string]any{
				"reset_on_destroy": true, "max_node_provision_time": "2h",
			})))
			Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
		})

		It("calls the API to reset the autoscaler before removing it from state", func() {
			TestServer.AppendHandlers(CombineHandlers(
				VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
				RespondWithJSON(http.StatusNoContent, "{}"),
			))

			Expect(Terraform.Destroy().ExitCode).To(BeZero())
			Expect(receivedMethodCount(http.MethodDelete)).To(Equal(1))

			resources, err := JQ(`.resources[] | select(.type == "rhcs_hcp_cluster_autoscaler")`, Terraform.State())
			Expect(err).ToNot(HaveOccurred())
			Expect(resources).To(BeEmpty())
		})

		It("keeps the resource in state when the reset fails without a response body", func() {
			TestServer.AppendHandlers(CombineHandlers(
				VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
				RespondWithJSON(http.StatusInternalServerError, ""),
			))

			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Failed resetting cluster autoscaler")

			resources, err := JQ(`.resources[] | select(.type == "rhcs_hcp_cluster_autoscaler")`, Terraform.State())
			Expect(err).ToNot(HaveOccurred())
			Expect(resources).ToNot(BeEmpty())
		})

		It("treats a gone autoscaler as already reset", func() {
			TestServer.AppendHandlers(CombineHandlers(
				VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
				RespondWithJSON(http.StatusGone, `
					{
						"kind": "Error",
						"id": "410",
						"code": "CLUSTERS-MGMT-410",
						"reason": "Cluster '123' is uninstalling"
					}
				`),
			))

			Expect(Terraform.Destroy().ExitCode).To(BeZero())
			Expect(receivedMethodCount(http.MethodDelete)).To(Equal(1))
		})

		It("treats a missing autoscaler as already reset", func() {
			TestServer.AppendHandlers(CombineHandlers(
				VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
				RespondWithJSON(http.StatusNotFound, `
					{
						"kind": "Error",
						"id": "404",
						"code": "CLUSTERS-MGMT-404",
						"reason": "Autoscaler for cluster ID '123' is not found"
					}
				`),
			))

			Expect(Terraform.Destroy().ExitCode).To(BeZero())
		})
	})

	Context("deletion", func() {
		BeforeEach(func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "Cluster",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"name": "cluster",
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "Cluster",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123",
							"name": "cluster",
							"state": "ready"
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123/autoscaler"
						}
					`),
				),
			)

			Terraform.Source(`
				resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
					cluster = "123"
				}
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("trivially succeeds if the autoscaler object does not exist in OCM", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusNotFound, `
						{
							"kind": "Error",
							"id": "404",
							"href": "/api/clusters_mgmt/v1/errors/404",
							"code": "CLUSTERS-MGMT-404",
							"reason": "Autoscaler for cluster ID '123' is not found",
							"operation_id": "96ae3bc2-dd56-4640-8092-4703c81ad2c1"
						}
					`),
				),
			)
			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("does not apply the deletion in OCM to the actual resource", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"href": "/api/clusters_mgmt/v1/clusters/123/autoscaler"
						}
					`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusNoContent, "{}"),
				),
				// Actually make sure the autoscaler was not deleted from OCM
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/autoscaler"),
					RespondWithJSON(http.StatusOK, `
						{
							"kind": "ClusterAutoscaler",
							"href": "/api/clusters_mgmt/v1/clusters/123/autoscaler"
						}
					`),
				),
			)

			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).To(BeZero())
			Expect(receivedMethodCount(http.MethodDelete)).To(BeZero())
		})

	})
})
