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
	"strings"

	. "github.com/onsi/ginkgo/v2/dsl/core" // nolint
	. "github.com/onsi/gomega"             // nolint
	. "github.com/onsi/gomega/ghttp"       // nolint
	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"
	. "github.com/openshift-online/ocm-sdk-go/testing" // nolint

	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

const (
	clusterUri        = "/api/clusters_mgmt/v1/clusters/"
	workerNodePoolUri = clusterUri + "123" + "/node_pools/worker"
)

var _ = Describe("Hcp Machine pool", func() {
	prepareClusterReadWithVersion := func(clusterId, rawVersion string) {
		TestServer.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, clusterUri+clusterId),
				RespondWithJSONTemplate(http.StatusOK, `{
				  "id": "{{.ClusterId}}",
				  "name": "my-cluster",
				  "multi_az": true,
				  "nodes": {
					"availability_zones": [
					  "us-east-1a",
					  "us-east-1b",
					  "us-east-1c"
					]
				  },
				  "state": "ready",
				  "version": {
					"channel_group": "stable",
					"raw_id": "{{.RawVersion}}"
				  },
				  "aws": {
					"tags": {
						"cluster-tag": "cluster-value"
					}
				  }
				}`, "ClusterId", clusterId, "RawVersion", rawVersion),
			),
		)
	}
	prepareClusterRead := func(clusterId string) {
		TestServer.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, clusterUri+clusterId),
				RespondWithJSONTemplate(http.StatusOK, `{
				  "id": "{{.ClusterId}}",
				  "name": "my-cluster",
				  "multi_az": true,
				  "nodes": {
					"availability_zones": [
					  "us-east-1a",
					  "us-east-1b",
					  "us-east-1c"
					]
				  },
				  "state": "ready",
				  "version": {
					"channel_group": "stable"
				  },
				  "aws": {
					"tags": {
						"cluster-tag": "cluster-value"
					}
				  }
				}`, "ClusterId", clusterId),
			),
		)
	}
	Context("static validation", func() {
		BeforeEach(func() {
			prepareClusterRead("123")
		})
		It("fails if cluster ID is empty", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
					autoscaling = {
						enabled = false
					}
					auto_repair = true
					name         = "my-pool"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					subnet_id = "subnet"
					cluster = ""
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute cluster cluster ID may not be empty/blank string")
		})
		It("is invalid to specify both availability_zone and subnet_id", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 12
				subnet_id = "subnet-123"
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})

		It("is necessary to specify both min and max replicas", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = true,
					min_replicas = 1
				}
				subnet_id = "subnet-123"
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = true,
					max_replicas = 5
				}
				subnet_id = "subnet-123"
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})

		It("is invalid to specify min_replicas and replicas", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = true,
					min_replicas = 1
				}
				replicas     = 5
				subnet_id = "subnet-123"
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})

		It("is invalid to specify max_replicas and replicas", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = true,
					max_replicas = 1
				}
				replicas = 5
				subnet_id = "subnet-123"
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})

		It("is invalid to specify unsupported http tokens", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					ec2_metadata_http_tokens = "bad_string",
				}
				autoscaling = {
					enabled = true,
				}
				replicas = 5
				subnet_id = "subnet-123"
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})

		It("is invalid to specify unsupported image type", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					image_type = "invalid_type",
				}
				autoscaling = {
					enabled = false,
				}
				replicas = 5
				subnet_id = "subnet-123"
				auto_repair = true
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})

		It("is invalid to specify node_drain_grace_period above maximum", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					node_drain_grace_period = 10081,
				}
				autoscaling = {
					enabled = false,
				}
				replicas = 5
				subnet_id = "subnet-123"
				auto_repair = true
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})
		It("is invalid to specify negative node_drain_grace_period", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					node_drain_grace_period = -1,
				}
				autoscaling = {
					enabled = false,
				}
				replicas = 5
				subnet_id = "subnet-123"
				auto_repair = true
			}`)
			Expect(Terraform.Validate()).NotTo(BeZero())
		})
	})

	Context("create", func() {
		BeforeEach(func() {
			// The first thing that the provider will do for any operation on machine pools
			// is check that the cluster is ready, so we always need to prepare the server to
			// respond to that:
			prepareClusterRead("123")
		})

		It("Can create machine pool with compute nodes", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":12,
					"labels":{
					   "label_key1":"label_value1",
					   "label_key2":"label_value2"
					},
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"taints":[
					   {
						  "effect":"NoSchedule",
						  "key":"key1",
						  "value":"value1"
					   }
					],
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 12
				labels = {
					"label_key1" = "label_value1",
					"label_key2" = "label_value2"
				}
				taints = [
					{
						key = "key1",
						value = "value1",
						schedule_type = "NoSchedule",
					},
				]
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 2))
		})

		It("Can create machine pool with version", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.9"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				version = "4.14.9"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(`.attributes.version`, "4.14.9"))
		})

		It("Can create machine pool with additional security groups", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "additional_security_group_ids": ["id1"],
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":12,
					"labels":{
					   "label_key1":"label_value1",
					   "label_key2":"label_value2"
					},
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"taints":[
					   {
						  "effect":"NoSchedule",
						  "key":"key1",
						  "value":"value1"
					   }
					],
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					additional_security_group_ids = ["id1"]
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 12
				labels = {
					"label_key1" = "label_value1",
					"label_key2" = "label_value2"
				}
				taints = [
					{
						key = "key1",
						value = "value1",
						schedule_type = "NoSchedule",
					},
				]
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 2))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.additional_security_group_ids.[0]", "id1"))
		})

		It("preserves an empty additional security groups list when the API omits it", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
						"instance_type":"r5.xlarge",
						"instance_profile":"bla",
						"ec2_metadata_http_tokens": "required"
					},
					"auto_repair":true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.9"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name    = "my-pool"
				aws_node_pool = {
					instance_type                 = "r5.xlarge"
					additional_security_group_ids = []
				}
				autoscaling = {
					enabled = false
				}
				subnet_id = "id-1"
				replicas  = 2
				version   = "4.14.9"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(
				".attributes.aws_node_pool.additional_security_group_ids", []any{}))
		})

		It("Rejects machine pool with more than 10 additional security groups", func() {
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					additional_security_group_ids = ["id1","id2","id3","id4","id5","id6","id7","id8","id9","id10","id11"]
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 12
				labels = {
					"label_key1" = "label_value1",
					"label_key2" = "label_value2"
				}
				taints = [
					{
						key = "key1",
						value = "value1",
						schedule_type = "NoSchedule",
					},
				]
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute aws_node_pool.additional_security_group_ids list must contain at most 10 elements")
		})

		It("Can't update additional security groups for machine pool", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "additional_security_group_ids": ["id1","id2"],
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":12,
					"labels":{
					   "label_key1":"label_value1",
					   "label_key2":"label_value2"
					},
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"taints":[
					   {
						  "effect":"NoSchedule",
						  "key":"key1",
						  "value":"value1"
					   }
					],
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					additional_security_group_ids = ["id1","id2"]
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 12
				labels = {
					"label_key1" = "label_value1",
					"label_key2" = "label_value2"
				}
				taints = [
					{
						key = "key1",
						value = "value1",
						schedule_type = "NoSchedule",
					},
				]
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 2))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.additional_security_group_ids.[0]", "id1"))

			// Update - change additional security groups IDs
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "additional_security_group_ids": ["id1","id2"],
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":12,
					"labels":{
					   "label_key1":"label_value1",
					   "label_key2":"label_value2"
					},
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"taints":[
					   {
						  "effect":"NoSchedule",
						  "key":"key1",
						  "value":"value1"
					   }
					],
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					additional_security_group_ids = ["id1"]
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 12
				labels = {
					"label_key1" = "label_value1",
					"label_key2" = "label_value2"
				}
				taints = [
					{
						key = "key1",
						value = "value1",
						schedule_type = "NoSchedule",
					},
				]
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute aws_node_pool.additional_security_group_ids, cannot be changed")
		})

		It("Can create machine pool with compute nodes when 404 (not found)", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
				  	"id": "my-pool",
				  	"aws_node_pool": {
					  	"instance_type": "r5.xlarge",
					  	"instance_profile": "bla",
					  	"ec2_metadata_http_tokens": "required"
				  	},
				  	"auto_repair": true,
				  	"replicas": 12,
				  	"labels": {
					    "label_key1": "label_value1",
				    	"label_key2": "label_value2"
				  	},
				  	"subnet": "id-1",
				  	"availability_zone": "us-east-1a",
			  	  	"taints": [
					  	{
							"effect": "NoSchedule",
							"key": "key1",
							"value": "value1"
					  	}
				  	],
				  	"version": {
					  	"raw_id": "4.14.10"
				  	}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
			autoscaling = {
				enabled = false
			}
			subnet_id = "id-1"
		    replicas     = 12
			labels = {
				"label_key1" = "label_value1",
				"label_key2" = "label_value2"
			}
			taints = [
				{
					key = "key1",
					value = "value1",
					schedule_type = "NoSchedule",
				},
		    ]
			version = "4.14.10"
			auto_repair = true
		}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 2))

			// Prepare the server for update
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusNotFound, "{}"),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `
				{
				  	"id": "my-pool",
				  	"aws_node_pool": {
						"instance_type": "r5.xlarge",
					  	"instance_profile": "bla",
					  	"ec2_metadata_http_tokens": "required"
				  	},
				  	"auto_repair": true,
				  	"replicas": 12,
				  	"labels": {
					    "label_key1": "label_value1",
				    	"label_key2": "label_value2"
				  	},
				  	"subnet": "id-1",
				  	"availability_zone": "us-east-1a",
			  	  	"taints": [
					  	{
							"effect": "NoSchedule",
							"key": "key1",
							"value": "value1"
					  	}
				  	],
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
			autoscaling = {
				enabled = false
			}
			subnet_id = "id-1"
		    replicas     = 12
			labels = {
				"label_key1" = "label_value1",
				"label_key2" = "label_value2"
			}
			taints = [
				{
					key = "key1",
					value = "value1",
					schedule_type = "NoSchedule",
				},
		    ]
			version = "4.14.10"
			auto_repair = true
		}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 2))
		})

		It("Can create machine pool with compute nodes and update labels", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "labels": {
				    "label_key1": "label_value1",
				    "label_key2": "label_value2"
				  },
				  "subnet": "subnet-123",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  }
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
			autoscaling = {
				enabled = false,
			}
		    replicas     = 12
			labels = {
				"label_key1" = "label_value1",
				"label_key2" = "label_value2"
			}
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 2))

			// Update - change labels
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "kind": "MachinePool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
			          "replicas": 12,
					  "labels": {
					    "label_key1": "label_value1",
					    "label_key2": "label_value2"
					  },
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Second get is for the Update function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "kind": "MachinePool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					  "replicas": 12,
					  "labels": {
					    "label_key1": "label_value1",
					    "label_key2": "label_value2"
					  },
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					  "kind": "MachinePool",
					  "replicas": 12,
					  "labels": {
					    "label_key3": "label_value3"
					  },
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			// GET after PATCH (doUpdate re-reads authoritative state)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					  "kind": "MachinePool",
					  "replicas": 12,
					  "labels": {
					    "label_key3": "label_value3"
					  },
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
			    cluster      = "123"
			    name         = "my-pool"
			    aws_node_pool = {
					instance_type = "r5.xlarge"
				}
			    replicas     = 12
				labels = {
					"label_key3" = "label_value3"
				}
				autoscaling = {
					enabled = false,
				}
				version = "4.14.10"
				subnet_id = "subnet-123"
				auto_repair = true
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))

			// Invalid deletion - labels map can't be empty
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
			    cluster      = "123"
			    name         = "my-pool"
			    aws_node_pool = {
					instance_type = "r5.xlarge"
				}
			    replicas     = 12
			    labels       = {}
				autoscaling = {
					enabled = false,
				}
				version = "4.14.10"
				subnet_id = "subnet-123"
				auto_repair = true
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute labels map must contain at least 1 elements")

			// Update - delete labels
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "kind": "MachinePool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
			          "replicas": 12,
					  "labels": {
					    "label_key1": "label_value1",
					    "label_key2": "label_value2"
					  },
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Second get is for the Update function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "kind": "MachinePool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
			          "replicas": 12,
					  "labels": {
					    "label_key1": "label_value1",
					    "label_key2": "label_value2"
					  },
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					  "kind": "MachinePool",
					  "replicas": 12,
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			// GET after PATCH (doUpdate re-reads authoritative state)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
					{
					  "id": "my-pool",
					  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					  "kind": "MachinePool",
					  "replicas": 12,
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": {
						  "raw_id": "4.14.10"
					  },
					  "subnet": "subnet-123"
					}`),
				),
			)
			// Valid deletion
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
			    cluster      = "123"
			    name         = "my-pool"
			    aws_node_pool = {
					instance_type = "r5.xlarge"
				}
			    replicas     = 12
				autoscaling = {
					enabled = false,
				}
				version = "4.14.10"
				subnet_id = "subnet-123"
				auto_repair = true
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 0))
		})

		It("Can create machine pool with compute nodes and update taints", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
			autoscaling = {
				enabled = false,
			}
		    replicas     = 12
			taints = [
				{
					key = "key1",
					value = "value1",
					schedule_type = "NoSchedule",
				}
		    ]
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.taints | length`, 1))

			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
	              "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Second get is for the Update function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
	              "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "kind": "MachinePool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  },
					  {
						"effect": "NoExecute",
						"key": "key2",
						"value": "value2"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "kind": "MachinePool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  },
					  {
						"effect": "NoExecute",
						"key": "key2",
						"value": "value2"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
		    replicas     = 12
			taints = [
				{
					key = "key1",
					value = "value1",
					schedule_type = "NoSchedule",
				},
				{
					key = "key2",
					value = "value2",
					schedule_type = "NoExecute",
				}
		    ]
			autoscaling = {
				enabled = false,
			}
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.taints | length`, 2))
		})

		It("Can create machine pool with compute nodes and remove taints", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `{
				  "id": "my-pool",
				  "availability_zone": "us-east-1a",
				  "replicas": 12,
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
			autoscaling = {
				enabled = false
			}
		    replicas     = 12
			taints = [
				{
					key = "key1",
					value = "value1",
					schedule_type = "NoSchedule",
				}
		    ]
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.taints | length`, 1))

			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
	              "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Second get is for the Update function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
	              "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "taints": [
					  {
						"effect": "NoSchedule",
						"key": "key1",
						"value": "value1"
					  }
				  ],
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "kind": "MachinePool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "kind": "MachinePool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// invalid removal of taints
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
		    replicas     = 12
	        taints       = []
			autoscaling = {
				enabled = false
			}
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)

			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute taints list must contain at least 1 elements")

			// valid removal of taints
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
		    replicas     = 12
			autoscaling = {
				enabled = false
			}
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 12.0))
			Expect(resource).To(MatchJQ(`.attributes.taints | length`, 0))
		})

		It("Can create machine pool with empty aws tags", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `{
				  "id": "my-pool",
				  "availability_zone": "us-east-1a",
				  "replicas": 12,
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"tags": {
						"cluster-tag": "cluster-value"
					},
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
				tags = {}
			}
			autoscaling = {
				enabled = false
			}
		    replicas     = 12
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		// nodePoolWithTags renders my-pool with the given effective AWS tags JSON object.
		nodePoolWithTags := func(tags string) string {
			return `{
				"id": "my-pool",
				"kind": "MachinePool",
				"href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				"replicas": 12,
				"availability_zone": "us-east-1a",
				"aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"tags": ` + tags + `,
					"ec2_metadata_http_tokens": "required"
				},
				"auto_repair": true,
				"version": {
					"raw_id": "4.20.1"
				},
				"subnet": "subnet-123"
			}`
		}
		machinePoolSource := func(tags string) string {
			return `
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
				` + tags + `
			}
			autoscaling = {
				enabled = false
			}
		    replicas     = 12
			version = "4.20.1"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`
		}
		createMachinePoolWithTags := func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					VerifyJQ(`.aws_node_pool.tags["test-label"]`, "test-value"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(
						`{"cluster-tag": "mp-value", "test-label": "test-value", "old": "value"}`)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {
					"cluster-tag" = "mp-value"
					"test-label" = "test-value"
					"old" = "value"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 3))
		}
		// prepareMachinePoolRefreshAndUpdate queues the Read and pre-PATCH Update requests.
		prepareMachinePoolRefreshAndUpdate := func(rawVersion, effectiveTags string) {
			prepareClusterReadWithVersion("123", rawVersion)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(effectiveTags)),
				),
			)
			prepareClusterReadWithVersion("123", rawVersion)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(effectiveTags)),
				),
			)
		}
		// prepareTagReads queues the customer-only tag reads used to diff tags.
		prepareTagReads := func(effectiveTags string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+"123", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"cluster-tag":"cluster-value"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(effectiveTags)),
				),
			)
		}
		const createdEffectiveTags = `{"cluster-tag": "mp-value", "test-label": "test-value", "old": "value"}`

		It("Can create machine pool with aws tags, but cannot edit them before OpenShift 4.20", func() {
			createMachinePoolWithTags()

			prepareMachinePoolRefreshAndUpdate("4.19.12", createdEffectiveTags)
			Terraform.Source(machinePoolSource(`tags = {
					"test-label" = "new-value"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("editing AWS tags requires OpenShift version 4.20.0 or greater")
		})

		It("Can edit machine pool aws tags on OpenShift 4.20 and later", func() {
			createMachinePoolWithTags()

			// Update a value, add a key with spaces, remove a key, and drop the cluster-tag override.
			prepareMachinePoolRefreshAndUpdate("4.20.1", createdEffectiveTags)
			prepareTagReads(createdEffectiveTags)
			updatedEffectiveTags := `{"cluster-tag": "cluster-value", "test-label": "new-value", "Cost Center": "Finance Team"}`
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.aws_node_pool.instance_type`, "r5.xlarge"),
					VerifyJQ(`.aws_node_pool.tags | length`, 4),
					VerifyJQ(`.aws_node_pool.tags["test-label"]`, "new-value"),
					VerifyJQ(`.aws_node_pool.tags["Cost Center"]`, "Finance Team"),
					VerifyJQ(`.aws_node_pool.tags | has("old") and has("cluster-tag")`, true),
					VerifyJQ(`.aws_node_pool.tags.old == null and .aws_node_pool.tags["cluster-tag"] == null`, true),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(updatedEffectiveTags)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(updatedEffectiveTags)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {
					"test-label" = "new-value"
					"Cost Center" = "Finance Team"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 2))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags["test-label"]`, "new-value"))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags["Cost Center"]`, "Finance Team"))
		})

		It("Removing machine pool aws tags clears pool overrides and keeps inherited cluster tags", func() {
			createMachinePoolWithTags()

			prepareMachinePoolRefreshAndUpdate("4.20.1", createdEffectiveTags)
			prepareTagReads(createdEffectiveTags)
			inheritedOnly := `{"cluster-tag": "cluster-value"}`
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.aws_node_pool.tags | length`, 3),
					VerifyJQ(`[.aws_node_pool.tags[]] | all(. == null)`, true),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(inheritedOnly)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(inheritedOnly)),
				),
			)
			Terraform.Source(machinePoolSource(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags`, nil))
		})

		It("Does not manage machine pool tags when the configuration omits them", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			Terraform.Source(machinePoolSource(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// A pool tag added outside Terraform is neither reported nor removed.
			prepareClusterReadWithVersion("123", "4.20.1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(
						`{"cluster-tag": "cluster-value", "added": "elsewhere"}`)),
				),
			)
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags`, nil))
		})

		It("Detects removal of managed machine pool tags made outside Terraform", func() {
			createMachinePoolWithTags()

			prepareClusterReadWithVersion("123", "4.20.1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			runOutput := Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(Equal(2))
			runOutput.VerifyOutputContainsSubstring("test-label")
		})

		// createMachinePoolWithoutTags creates my-pool with tags omitted from the configuration.
		createMachinePoolWithoutTags := func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			Terraform.Source(machinePoolSource(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		}
		const unmanagedPoolTags = `{"cluster-tag": "cluster-value", "added": "elsewhere"}`
		const inheritedOnlyTags = `{"cluster-tag": "cluster-value"}`

		It("Removes unmanaged machine pool tags when the configuration starts managing an empty tag set", func() {
			createMachinePoolWithoutTags()

			prepareMachinePoolRefreshAndUpdate("4.20.1", unmanagedPoolTags)
			prepareTagReads(unmanagedPoolTags)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.aws_node_pool.tags | has("added")`, true),
					VerifyJQ(`.aws_node_pool.tags.added == null`, true),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(inheritedOnlyTags)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(inheritedOnlyTags)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 0))

			prepareClusterReadWithVersion("123", "4.20.1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(inheritedOnlyTags)),
				),
			)
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Removes unmanaged machine pool tags when an empty tag set is adopted alongside another change", func() {
			createMachinePoolWithoutTags()

			prepareMachinePoolRefreshAndUpdate("4.20.1", unmanagedPoolTags)
			prepareTagReads(unmanagedPoolTags)
			scaled := strings.Replace(nodePoolWithTags(inheritedOnlyTags), `"replicas": 12`, `"replicas": 13`, 1)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.replicas`, 13.0),
					VerifyJQ(`.aws_node_pool.tags.added == null`, true),
					RespondWithJSON(http.StatusOK, scaled),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, scaled),
				),
			)
			Terraform.Source(strings.Replace(machinePoolSource(`tags = {}`), "replicas     = 12", "replicas     = 13", 1))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 0))
			Expect(resource).To(MatchJQ(`.attributes.replicas`, 13.0))
		})

		It("Keeps detecting machine pool drift after all managed tags are removed outside Terraform", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(
						`{"cluster-tag": "cluster-value", "test-label": "test-value"}`)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {
					"test-label" = "test-value"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// All pool tags removed externally, persisted with a refresh-only apply.
			prepareClusterReadWithVersion("123", "4.20.1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			runOutput = Terraform.Run("apply", "-refresh-only", "-auto-approve")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 0))
			Expect(resource).NotTo(MatchJQ(`.attributes.aws_node_pool.tags`, nil))

			// A pool tag added externally again is still reported.
			prepareClusterReadWithVersion("123", "4.20.1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(
						`{"cluster-tag": "cluster-value", "added": "elsewhere"}`)),
				),
			)
			runOutput = Terraform.Run("plan", "-refresh-only", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(Equal(2))
		})

		It("Detects an external override of an inherited cluster tag on a pool managing an empty tag set", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// The pool now overrides the inherited cluster tag with a different value.
			overridden := `{"cluster-tag": "pool-value"}`
			prepareClusterReadWithVersion("123", "4.20.1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(overridden)),
				),
			)
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(Equal(2))
			runOutput.VerifyOutputContainsSubstring("cluster-tag")

			// Apply removes the override and restores inheritance.
			prepareMachinePoolRefreshAndUpdate("4.20.1", overridden)
			prepareTagReads(overridden)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.aws_node_pool.tags | has("cluster-tag")`, true),
					VerifyJQ(`.aws_node_pool.tags["cluster-tag"] == null`, true),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 0))
		})

		It("Filters a cluster tag value changed by a concurrent cluster update from machine pool state", func() {
			createMachinePoolWithTags()

			prepareMachinePoolRefreshAndUpdate("4.20.1", createdEffectiveTags)
			prepareTagReads(createdEffectiveTags)
			// The pool now inherits a new value for a cluster tag that the earlier cluster read had.
			afterConcurrentClusterEdit := `{"cluster-tag": "changed-value", "test-label": "new-value"}`
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(afterConcurrentClusterEdit)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(afterConcurrentClusterEdit)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+"123"),
					RespondWithJSON(http.StatusOK, `{
						"id": "123",
						"state": "ready",
						"version": {"channel_group": "stable", "raw_id": "4.20.1"},
						"aws": {"tags": {"cluster-tag": "changed-value"}}
					}`),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {
					"test-label" = "new-value"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 1))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags["test-label"]`, "new-value"))
		})

		It("Hides an inherited cluster tag override on a pool managing an empty tag set before OpenShift 4.20", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "cluster-value"}`)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// The override cannot be removed before 4.20, so it is not reported as drift.
			prepareClusterReadWithVersion("123", "4.19.12")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(`{"cluster-tag": "pool-value"}`)),
				),
			)
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})

		// updateReplicasWithConcurrentClusterTag scales my-pool while the read after the PATCH
		// reports a cluster tag added by a concurrent cluster update.
		updateReplicasWithConcurrentClusterTag := func(tags string, expectClusterReread bool) {
			prepareMachinePoolRefreshAndUpdate("4.20.1", inheritedOnlyTags)
			afterConcurrentClusterEdit := strings.Replace(
				nodePoolWithTags(`{"cluster-tag": "cluster-value", "new-cluster-tag": "added"}`),
				`"replicas": 12`, `"replicas": 13`, 1)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.replicas`, 13.0),
					RespondWithJSON(http.StatusOK, afterConcurrentClusterEdit),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, afterConcurrentClusterEdit),
				),
			)
			if expectClusterReread {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, clusterUri+"123"),
						RespondWithJSON(http.StatusOK, `{
							"id": "123",
							"state": "ready",
							"version": {"channel_group": "stable", "raw_id": "4.20.1"},
							"aws": {"tags": {"cluster-tag": "cluster-value", "new-cluster-tag": "added"}}
						}`),
					),
				)
			}
			Terraform.Source(strings.Replace(machinePoolSource(tags), "replicas     = 12", "replicas     = 13", 1))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		}

		It("Re-reads the cluster for a concurrent cluster tag on a pool managing an empty tag set", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(inheritedOnlyTags)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			updateReplicasWithConcurrentClusterTag(`tags = {}`, true)
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 0))
		})

		It("Does not re-read the cluster for a concurrent cluster tag on a pool with unmanaged tags", func() {
			createMachinePoolWithoutTags()

			// No cluster GET handler is queued; an unexpected re-read would fail the request.
			updateReplicasWithConcurrentClusterTag("", false)
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags`, nil))
		})

		It("Filters cluster tags added by a concurrent cluster update from machine pool state", func() {
			createMachinePoolWithTags()

			prepareMachinePoolRefreshAndUpdate("4.20.1", createdEffectiveTags)
			prepareTagReads(createdEffectiveTags)
			// The pool now inherits a cluster tag that the earlier cluster read did not include.
			afterConcurrentClusterEdit := `{"cluster-tag": "cluster-value", "test-label": "new-value", "new-cluster-tag": "added"}`
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(afterConcurrentClusterEdit)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(afterConcurrentClusterEdit)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+"123"),
					RespondWithJSON(http.StatusOK, `{
						"id": "123",
						"state": "ready",
						"version": {"channel_group": "stable", "raw_id": "4.20.1"},
						"aws": {"tags": {"cluster-tag": "cluster-value", "new-cluster-tag": "added"}}
					}`),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {
					"test-label" = "new-value"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 1))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags["test-label"]`, "new-value"))
		})

		It("Warns when a machine pool tag matches an inherited cluster tag", func() {
			createMachinePoolWithTags()

			prepareMachinePoolRefreshAndUpdate("4.20.1", createdEffectiveTags)
			prepareTagReads(createdEffectiveTags)
			updatedEffectiveTags := `{"cluster-tag": "cluster-value", "test-label": "test-value", "old": "value"}`
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					VerifyJQ(`.aws_node_pool.tags | length`, 1),
					VerifyJQ(`.aws_node_pool.tags | has("cluster-tag")`, true),
					VerifyJQ(`.aws_node_pool.tags["cluster-tag"] == null`, true),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(updatedEffectiveTags)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, nodePoolWithTags(updatedEffectiveTags)),
				),
			)
			Terraform.Source(machinePoolSource(`tags = {
					"cluster-tag" = "cluster-value"
					"test-label" = "test-value"
					"old" = "value"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("matches an existing cluster tag")
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 3))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags["cluster-tag"]`, "cluster-value"))
		})

		It("Can create machine pool without supplying tags even though cluster has tags", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `{
				  "id": "my-pool",
				  "availability_zone": "us-east-1a",
				  "replicas": 12,
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"tags": {
						"cluster-tag": "cluster-value",
						"test-label":"test-value"
					},
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
				tags = {
					"test-label" = "test-value"
				}
			}
			autoscaling = {
				enabled = false
			}
		    replicas     = 12
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Can create machine pool supplying tags even though cluster has tags", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `{
				  "id": "my-pool",
				  "availability_zone": "us-east-1a",
				  "replicas": 12,
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"tags": {
						"cluster-tag": "mp-value",
						"test-label":"test-value"
					},
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
				tags = {
					"cluster-tag" = "mp-value"
					"test-label" = "test-value"
				}
			}
			autoscaling = {
				enabled = false
			}
		    replicas     = 12
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Can create machine pool with autoscaling enabled and update to compute nodes", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusOK, `{
				  "id": "my-pool",
				  "availability_zone": "us-east-1a",
				  "autoscaling": {
				    "max_replicas": 3,
				    "min_replicas": 0
				  },
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)

			// Run the apply command to create the machine pool resource:
			Terraform.Source(`
		resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
			aws_node_pool = {
				instance_type = "r5.xlarge"
			}
			autoscaling = {
				enabled = true
				min_replicas = 0
				max_replicas = 3
			}
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.autoscaling.enabled", true))
			Expect(resource).To(MatchJQ(".attributes.autoscaling.min_replicas", float64(0)))
			Expect(resource).To(MatchJQ(".attributes.autoscaling.max_replicas", float64(3)))

			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "autoscaling": {
				  	"max_replicas": 3,
				  	"min_replicas": 0
				  },
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Second get is for the Update function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "autoscaling": {
				  	"max_replicas": 3,
				  	"min_replicas": 0
				  },
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "kind": "MachinePool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
				  "kind": "MachinePool",
				  "replicas": 12,
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"instance_profile": "bla",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "subnet-123"
				}`),
				),
			)
			// Run the apply command to update the machine pool:
			Terraform.Source(`
		  resource "rhcs_hcp_machine_pool" "my_pool" {
		    cluster      = "123"
		    name         = "my-pool"
		    aws_node_pool = {
				instance_type = "r5.xlarge"
			}
		    replicas     = 12
			autoscaling = {
				enabled = false
			}
			version = "4.14.10"
			subnet_id = "subnet-123"
			auto_repair = true
		}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", float64(12)))
		})

		It("Can create machine pool with kubelet configs", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					},
					"kubelet_configs": [
						"my_kubelet_config"
					]
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
				kubelet_configs = "my_kubelet_config"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(`.attributes.kubelet_configs`, "my_kubelet_config"))
		})

		It("Can create machine pool with http tokens set and cannot edit", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					ec2_metadata_http_tokens = "required",
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.ec2_metadata_http_tokens`, "required"))

			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
	              "replicas": 2,
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "id-1"
				}`),
				),
			)
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					ec2_metadata_http_tokens = "optional",
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(
				"Attribute aws_node_pool.ec2_metadata_http_tokens, cannot be changed")
		})

		It("Can create machine pool without http tokens set", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					// Provider omits the field when unset so the API default applies.
					VerifyJQ(`(.aws_node_pool | has("ec2_metadata_http_tokens"))`, false),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.ec2_metadata_http_tokens`, "required"))
		})

		It("Can create machine pool with node_drain_grace_period", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".node_drain_grace_period.value", 45.0),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"node_drain_grace_period": { "value": 45 },
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					node_drain_grace_period = 45
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.node_drain_grace_period", 45.0))
		})

		It("Can update machine pool node_drain_grace_period", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/node_pools"),
					VerifyJQ(".node_drain_grace_period.value", 30.0),
					RespondWithJSON(http.StatusOK, `{
					"id":"drain-pool",
					"aws_node_pool":{ "instance_type":"r5.xlarge", "instance_profile": "bla", "ec2_metadata_http_tokens": "required"},
					"node_drain_grace_period": { "value": 30 },
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": { "raw_id": "4.14.10" }
				}`),
				),
			)
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "drain-pool"
				aws_node_pool = { instance_type = "r5.xlarge", node_drain_grace_period = 30 }
				autoscaling = { enabled = false }
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/drain-pool"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "drain-pool",
					  "replicas": 2,
					  "subnet": "id-1",
					  "aws_node_pool": { "instance_type": "r5.xlarge", "instance_profile": "bla", "ec2_metadata_http_tokens": "required"},
					  "node_drain_grace_period": { "value": 30 },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/drain-pool"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "drain-pool",
					  "replicas": 2,
					  "subnet": "id-1",
					  "aws_node_pool": { "instance_type": "r5.xlarge", "instance_profile": "bla", "ec2_metadata_http_tokens": "required"},
					  "node_drain_grace_period": { "value": 30 },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/node_pools/drain-pool"),
					VerifyJQ(".node_drain_grace_period.value", 90.0),
					RespondWithJSON(http.StatusOK, `{
					  "id": "drain-pool",
					  "replicas": 2,
					  "subnet": "id-1",
					  "aws_node_pool": { "instance_type": "r5.xlarge", "instance_profile": "bla", "ec2_metadata_http_tokens": "required"},
					  "node_drain_grace_period": { "value": 90 },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)
			// GET after PATCH (doUpdate re-reads authoritative state)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/drain-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "drain-pool",
					  "replicas": 2,
					  "subnet": "id-1",
					  "aws_node_pool": { "instance_type": "r5.xlarge", "instance_profile": "bla", "ec2_metadata_http_tokens": "required"},
					  "node_drain_grace_period": { "value": 90 },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "drain-pool"
				aws_node_pool = { instance_type = "r5.xlarge", node_drain_grace_period = 90 }
				autoscaling = { enabled = false }
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput2 := Terraform.Apply()
			Expect(runOutput2.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.node_drain_grace_period", 90.0))
		})

		// Regression test: the Cluster Service no-op PATCH early-return
		// optimization can return an empty instance_profile in the PATCH
		// response. The provider must use the follow-up GET (which returns
		// the real instance_profile) to populate Terraform state.
		It("Populates instance_profile from GET after PATCH returns empty value", func() {
			realProfile := "arn:aws:iam::123456789012:instance-profile/test-pool-profile"

			// Step 1: Create the machine pool. The POST response includes the real instance_profile.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSONTemplate(http.StatusCreated, `{
					  "id": "profile-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "{{.InstanceProfile}}",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`, "InstanceProfile", realProfile),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "profile_pool" {
				cluster      = "123"
				name         = "profile-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = { enabled = false }
				subnet_id    = "subnet-123"
				replicas     = 2
				auto_repair  = true
				version      = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Verify initial state has the real instance_profile.
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "profile_pool")
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_profile", realProfile))

			// Step 2: Trigger an update (change replicas 2 → 3).
			// Read phase (Terraform refresh)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/profile-pool"),
					RespondWithJSONTemplate(http.StatusOK, `{
					  "id": "profile-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "{{.InstanceProfile}}",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`, "InstanceProfile", realProfile),
				),
			)

			// doUpdate: cluster read + pre-check GET
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/profile-pool"),
					RespondWithJSONTemplate(http.StatusOK, `{
					  "id": "profile-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "{{.InstanceProfile}}",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`, "InstanceProfile", realProfile),
				),
			)

			// PATCH response: simulate the no-op early-return bug by
			// returning EMPTY instance_profile. Before the fix this would
			// have been stored in state, breaking Terraform consistency.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/profile-pool",
					),
					RespondWithJSON(http.StatusOK, `{
					  "id": "profile-pool",
					  "replicas": 3,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// GET after PATCH: the authoritative read returns the REAL
			// instance_profile. The provider must use THIS value.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/profile-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSONTemplate(http.StatusOK, `{
					  "id": "profile-pool",
					  "replicas": 3,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "{{.InstanceProfile}}",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`, "InstanceProfile", realProfile),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "profile_pool" {
				cluster      = "123"
				name         = "profile-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = { enabled = false }
				subnet_id    = "subnet-123"
				replicas     = 3
				auto_repair  = true
				version      = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// The critical assertion: state must contain the REAL instance_profile
			// from the GET response, NOT the empty string from the PATCH response.
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "profile_pool")
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_profile", realProfile))
			Expect(resource).To(MatchJQ(".attributes.replicas", 3.0))
		})

		It("Fails with diagnostic when GET returns 404 after successful PATCH", func() {
			// Step 1: Create the machine pool.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					  "id": "my-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = { enabled = false }
				subnet_id    = "subnet-123"
				replicas     = 2
				auto_repair  = true
				version      = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Step 2: Trigger an update (change replicas 2 → 3).
			// Read phase (Terraform refresh)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "my-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// doUpdate: cluster read + pre-check GET
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "my-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// PATCH succeeds
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
					  "id": "my-pool",
					  "replicas": 3,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// GET after PATCH returns 404 — the machine pool vanished
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						"fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusNotFound, `{
					  "kind": "Error",
					  "id": "404",
					  "href": "/api/clusters_mgmt/v1/errors/404",
					  "code": "CLUSTERS-MGMT-404",
					  "reason": "Node pool 'my-pool' not found"
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = { enabled = false }
				subnet_id    = "subnet-123"
				replicas     = 3
				auto_repair  = true
				version      = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Machine pool not found after update")
		})

		It("Fails with diagnostic when GET returns 500 after successful PATCH", func() {
			// Step 1: Create the machine pool.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					  "id": "my-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = { enabled = false }
				subnet_id    = "subnet-123"
				replicas     = 2
				auto_repair  = true
				version      = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Step 2: Trigger an update (change replicas 2 → 3).
			// Read phase (Terraform refresh)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "my-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// doUpdate: cluster read + pre-check GET
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					  "id": "my-pool",
					  "replicas": 2,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// PATCH succeeds
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
					  "id": "my-pool",
					  "replicas": 3,
					  "availability_zone": "us-east-1a",
					  "subnet": "subnet-123",
					  "aws_node_pool": {
						"instance_type": "r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					  },
					  "auto_repair": true,
					  "version": { "raw_id": "4.14.10" }
					}`),
				),
			)

			// GET after PATCH returns 500 — server error.
			// The OCM SDK retries GET requests on 5xx (up to 2 retries),
			// so we register handlers for the initial attempt and retries.
			for i := 0; i < 3; i++ {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet,
							"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
							"fetchUserTagsOnly=true"),
						RespondWithJSON(http.StatusInternalServerError, `{
						  "kind": "Error",
						  "id": "500",
						  "href": "/api/clusters_mgmt/v1/errors/500",
						  "code": "CLUSTERS-MGMT-500",
						  "reason": "Internal server error"
						}`),
					),
				)
			}

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = { enabled = false }
				subnet_id    = "subnet-123"
				replicas     = 3
				auto_repair  = true
				version      = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Failed to read machine pool after update")
		})

		It("Can create machine pool with custom disk size set and cannot edit", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "root_volume": {
							"size": 400
					   },
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					disk_size = 400,
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.disk_size`, 400.0))

			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// First get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
				{
				  "id": "my-pool",
				  "kind": "MachinePool",
				  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
	              "replicas": 2,
				  "availability_zone": "us-east-1a",
				  "aws_node_pool": {
					"instance_type": "r5.xlarge",
					"root_volume": {
						"size": 400
					},
					"ec2_metadata_http_tokens": "required"
				  },
				  "auto_repair": true,
				  "version": {
					  "raw_id": "4.14.10"
				  },
				  "subnet": "id-1"
				}`),
				),
			)
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					disk_size = 128,
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(
				"Attribute aws_node_pool.disk_size, cannot be changed")
		})

		It("Cannot create machine pool with invalid disk size", func() {
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					disk_size = 20,
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Invalid root disk size")
		})

		It("Can create machine pool with capacity reservation ID", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "capacity_reservation": {
					       "id": "cr-1234567890abcdef0"
					   },
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_id = "cr-1234567890abcdef0"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.capacity_reservation_id", "cr-1234567890abcdef0"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 2.0))
		})

		It("Can create machine pool with capacity reservation ID and preference", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "capacity_reservation": {
					       "id": "cr-1234567890abcdef0",
					       "preference": "capacity-reservations-only"
					   },
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_id = "cr-1234567890abcdef0",
					capacity_reservation_preference = "capacity-reservations-only"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.capacity_reservation_id", "cr-1234567890abcdef0"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.capacity_reservation_preference", "capacity-reservations-only"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 2.0))
		})

		It("Fails during plan when updating machine pool capacity reservation ID", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "capacity_reservation": {
					       "id": "cr-1234567890abcdef0"
					   },
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_id = "cr-1234567890abcdef0"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Update - change capacity reservation ID and assert it fails in planning:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "capacity_reservation": {
					       "id": "cr-1234567890abcdef0"
					   },
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_id = "cr-abcdef01234567890"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Run("plan")
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute aws_node_pool.capacity_reservation_id, cannot be changed")
		})

		It("Fails to create machine pool with capacity reservation ID and invalid preference 'open'", func() {
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_id = "cr-1234567890abcdef0",
					capacity_reservation_preference = "open"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("invalid capacity reservation preference 'open'")
			runOutput.VerifyErrorContainsSubstring("you may only provide the 'capacity-reservations-only' preference")
		})

		It("Fails to create machine pool with capacity reservation ID and invalid preference 'none'", func() {
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_id = "cr-1234567890abcdef0",
					capacity_reservation_preference = "none"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("invalid capacity reservation preference 'none'")
			runOutput.VerifyErrorContainsSubstring("you may only provide the 'capacity-reservations-only' preference")
		})

		It("Can create machine pool with only capacity reservation preference", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "capacity_reservation": {
					       "preference": "open"
					   },
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					capacity_reservation_preference = "open"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.capacity_reservation_preference", "open"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 2.0))
		})

		It("Can create machine pool with image type and cannot edit", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"image_type": "Default",
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					image_type = "Default"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.image_type`, "Default"))

			// Prepare server to attempt update:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"image_type": "Default",
					"auto_repair": true,
					"replicas":2,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			// Attempt to update:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge",
					image_type = "Windows"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute aws_node_pool.image_type, cannot be changed")
		})
	})

	Context("Spot instances", func() {
		BeforeEach(func() {
			prepareClusterRead("123")
		})

		It("Can create spot node pool with max_spot_price", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".aws_node_pool.spot_market_options.max_price", "1"),
					RespondWithJSON(http.StatusCreated, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "spot_market_options": {
						       "max_price": "1"
						   },
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
					max_spot_price = 1.0
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.use_spot_instances", true))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.max_spot_price", 1.0))
			Expect(resource).To(MatchJQ(".attributes.replicas", 2.0))
		})

		It("Can create spot node pool without max_spot_price (on-demand pricing)", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".aws_node_pool.spot_market_options.max_price", nil),
					RespondWithJSON(http.StatusCreated, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "spot_market_options": {},
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.use_spot_instances", true))
			Expect(resource).To(MatchJQ(".attributes.replicas", 2.0))
		})

		It("Can create non-spot node pool", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".aws_node_pool.spot_market_options", nil),
					RespondWithJSON(http.StatusCreated, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Check the state:
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.instance_type", "r5.xlarge"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 2.0))
		})

		It("Fails to create spot node pool with capacity reservation", func() {
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
					max_spot_price = 1.0
					capacity_reservation_id = "cr-123"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't use spot instances with capacity reservation")
		})

		It("Fails to update max_spot_price", func() {
			// Prepare the server for create:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".aws_node_pool.spot_market_options.max_price", "1"),
					RespondWithJSON(http.StatusCreated, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "spot_market_options": {
						       "max_price": "1"
						   },
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
					max_spot_price = 1.0
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Refresh read for update
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "spot_market_options": {
						       "max_price": "1"
						   },
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
					max_spot_price = 2.0
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("aws_node_pool.max_spot_price")
			runOutput.VerifyErrorContainsSubstring("cannot be changed")
		})

		It("Fails to enable spot on existing non-spot pool", func() {
			// Prepare the server for create (no spot):
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Refresh read for update
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
					max_spot_price = 1.0
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("aws_node_pool.use_spot_instances")
			runOutput.VerifyErrorContainsSubstring("cannot be changed")
		})

		It("Fails to disable spot on existing spot pool", func() {
			// Prepare the server for create:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".aws_node_pool.spot_market_options.max_price", "1"),
					RespondWithJSON(http.StatusCreated, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "spot_market_options": {
						       "max_price": "1"
						   },
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
					use_spot_instances = true
					max_spot_price = 1.0
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Refresh read for update
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					RespondWithJSON(http.StatusOK, `{
						"id":"my-pool",
						"aws_node_pool":{
						   "instance_type":"r5.xlarge",
						   "instance_profile": "bla",
						   "spot_market_options": {
						       "max_price": "1"
						   },
						   "ec2_metadata_http_tokens": "required"
						},
						"auto_repair": true,
						"replicas":2,
						"subnet":"id-1",
						"availability_zone":"us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						}
					}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 2
				auto_repair = true
				version = "4.14.10"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("aws_node_pool.use_spot_instances")
			runOutput.VerifyErrorContainsSubstring("cannot be changed")
		})
	})

	Context("Standard workers machine pool", func() {
		BeforeEach(func() {
			prepareClusterRead("123")
		})

		It("cannot be created", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusNotFound, `
						{
							"kind": "Error",
							"id": "404",
							"href": "/api/clusters_mgmt/v1/errors/404",
							"code": "CLUSTERS-MGMT-404",
							"reason": "Node pool with id 'worker' not found.",
							"operation_id": "df359e0c-b1d3-4feb-9b58-50f7a20d0096"
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					version = "4.14.10"
					replicas     = 2
					subnet_id = "subnet-123"
					auto_repair = true
				}`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("reports the missing cluster when it is removed before the default pool is imported", func() {
			// The cluster passed the readiness check prepared in BeforeEach, but it
			// no longer exists when the default pool is read:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+"123"),
					RespondWithJSON(http.StatusNotFound, `
						{
							"kind": "Error",
							"id": "404",
							"href": "/api/clusters_mgmt/v1/errors/404",
							"code": "CLUSTERS-MGMT-404",
							"reason": "Cluster '123' not found"
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					version = "4.14.10"
					replicas     = 2
					subnet_id = "subnet-123"
					auto_repair = true
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't find cluster with identifier '123'")
			runOutput.VerifyErrorDoesNotContainSubstring("was deleted and a new machine pool with that name may not be created")
			pools, err := JQ(`.resources[]? | select(.type == "rhcs_hcp_machine_pool")`, Terraform.State())
			Expect(err).NotTo(HaveOccurred())
			Expect(pools).To(BeEmpty())
		})

		It("is automatically imported and updates applied", func() {
			// Import automatically "Create()", and update the # of replicas: 2 -> 4
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"replicas": 4,
							"auto_repair": true
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"replicas": 4,
							"auto_repair": true
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
						tags = {}
						additional_security_group_ids = []
					}
					autoscaling = {
						enabled = false
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					replicas     = 4
					auto_repair = true
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(".attributes.replicas", 4.0))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.additional_security_group_ids", []any{}))
		})

		It("can update labels", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
		})

		It("can't update instance type", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "m5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute aws_node_pool.instance_type, cannot be changed from")
		})

		It("can't update subnet", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-124"
					version = "4.14.10"
					auto_repair = true
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute aws_node_pool.subnet_id, cannot be changed from")
		})

		It("can update auto repair", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": false
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": false
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = false
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", false))
		})

		It("can update tuning configs", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"tuning_configs": [
								"config"
							]
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"tuning_configs": [
								"config"
							]
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
					tuning_configs = [ "config" ]
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", true))
			Expect(resource).To(MatchJQ(".attributes.tuning_configs | length", 1))
			Expect(resource).To(MatchJQ(".attributes.tuning_configs.[0]", "config"))

			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"tuning_configs": [
								"config"
							]
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
					tuning_configs = []
				}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", true))
			Expect(resource).To(MatchJQ(".attributes.tuning_configs | length", 0))
		})

		It("can update kubelet configs", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
					kubelet_configs = "my_kubelet_config"
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", true))
			Expect(resource).To(MatchJQ(".attributes.kubelet_configs", "my_kubelet_config"))

			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config_1"
							]
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config_1"
							]
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
					kubelet_configs = "my_kubelet_config_1"
				}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", true))
			Expect(resource).To(MatchJQ(".attributes.kubelet_configs", "my_kubelet_config_1"))
		})

		It("can delete kubelet configs", func() {
			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
					kubelet_configs = "my_kubelet_config"
				}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", true))
			Expect(resource).To(MatchJQ(".attributes.kubelet_configs", "my_kubelet_config"))

			// Prepare the server:
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
			)
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				// Get is for the read during update
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true,
							"kubelet_configs": [
								"my_kubelet_config"
							]
						}`),
				),
				// Patch is for the update
				CombineHandlers(
					VerifyRequest(http.MethodPatch, workerNodePoolUri),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, workerNodePoolUri, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
						{
							"id": "worker",
							"labels": {
								"label_key1": "label_value1"
							},
							"replicas": 2,
							"aws_node_pool":{
								"instance_type":"r5.xlarge",
								"instance_profile": "bla",
								"ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
				),
			)
			Terraform.Source(`
				resource "rhcs_hcp_machine_pool" "worker" {
					cluster      = "123"
					name         = "worker"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					autoscaling = {
						enabled = false
					}
					replicas     = 2
					labels = {
						"label_key1" = "label_value1"
					}
					subnet_id = "subnet-123"
					version = "4.14.10"
					auto_repair = true
					kubelet_configs = ""
				}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_hcp_machine_pool", "worker")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "worker"))
			Expect(resource).To(MatchJQ(".attributes.id", "worker"))
			Expect(resource).To(MatchJQ(`.attributes.labels | length`, 1))
			Expect(resource).To(MatchJQ(".attributes.subnet_id", "subnet-123"))
			Expect(resource).To(MatchJQ(".attributes.auto_repair", true))
			Expect(resource).To(MatchJQ(".attributes.kubelet_configs", ""))
		})
	})

	Context("Machine pool creation for non exist cluster", func() {
		It("Fail to create machine pool if cluster is not exist", func() {
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+"123"),
					RespondWithJSON(http.StatusNotFound, `{}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			  resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false
				}
				replicas     = 4
				subnet_id = "not-in-vpc-of-cluster"
				version = "4.14.10"
				auto_repair = true
			  }
			`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})
	})

	Context("Import", func() {
		It("Can import a machine pool", func() {
			prepareClusterRead("123")
			// Prepare the server:
			TestServer.AppendHandlers(
				// Get is for the Read function
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `
						{
						  "id": "my-pool",
						  "kind": "MachinePool",
						  "href": "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
						  "replicas": 12,
						  "labels": {
							"label_key1": "label_value1",
							"label_key2": "label_value2"
						  },
						  "aws_node_pool": {
							"instance_type": "r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						  },
						  "auto_repair": true,
						  "version": {
							  "raw_id": "4.14.10"
						  }
						}`),
				),
			)

			// Run the import command:
			Terraform.Source(`resource "rhcs_hcp_machine_pool" "my_pool" {}`)
			runOutput := Terraform.Import("rhcs_hcp_machine_pool.my_pool", "123,my-pool")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.cluster", "123"))
			Expect(resource).To(MatchJQ(".attributes.name", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.id", "my-pool"))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.additional_security_group_ids", nil))
		})
	})

	Context("Machine pool delete", func() {
		clusterId := "123"

		preparePoolRead := func(clusterId string, poolId string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/"+poolId),
					RespondWithJSONTemplate(http.StatusOK, `
				{
					"id": "{{.PoolId}}",
					"kind": "NodePool",
					"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/{{.PoolId}}",
					"replicas": 3,
					"aws_node_pool":{
						"instance_type":"r5.xlarge",
						"instance_profile": "bla",
						"ec2_metadata_http_tokens": "required"
					},
					"version": {
						"raw_id": "4.14.10"
					},
					"auto_repair": true,
					"subnet": "subnet-123"
				}`, "PoolId", poolId, "ClusterId", clusterId),
				),
			)
		}

		createPool := func(clusterId string, poolId string, extraAttributes string) {
			prepareClusterRead(clusterId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools",
					),
					RespondWithJSONTemplate(http.StatusOK, `{
						  "id": "{{.PoolId}}",
						  "name": "{{.PoolId}}",
						  "aws_node_pool":{
							 "instance_type":"r5.xlarge",
							 "instance_profile": "bla",
							 "ec2_metadata_http_tokens": "required"
						  },
						  "replicas": 3,
						  "availability_zone": "us-east-1a",
						"version": {
							"raw_id": "4.14.10"
						},
						"auto_repair": true,
						"subnet": "subnet-123"
					}`, "PoolId", poolId),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				  cluster      = "{{.ClusterId}}"
				  name         = "{{.PoolId}}"
				  aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.10"
				auto_repair = true
				{{.ExtraAttributes}}
			}`, "PoolId", poolId, "ClusterId", clusterId, "ExtraAttributes", extraAttributes))

			// Run the apply command:
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", poolId)
			Expect(resource).To(MatchJQ(".attributes.cluster", clusterId))
			Expect(resource).To(MatchJQ(".attributes.id", poolId))
			Expect(resource).To(MatchJQ(".attributes.name", poolId))
		}

		poolPath := "/api/clusters_mgmt/v1/clusters/" + clusterId + "/node_pools/pool1"
		poolsPath := "/api/clusters_mgmt/v1/clusters/" + clusterId + "/node_pools"

		clusterNotFound := `{
		  "kind": "Error",
		  "id": "404",
		  "href": "/api/clusters_mgmt/v1/errors/404",
		  "code": "CLUSTERS-MGMT-404",
		  "reason": "Cluster '123' not found"
		}`

		poolNotFound := `{
		  "kind": "Error",
		  "id": "404",
		  "href": "/api/clusters_mgmt/v1/errors/404",
		  "code": "CLUSTERS-MGMT-404",
		  "reason": "Node pool with id 'pool1' not found."
		}`

		apiError := func(status int) string {
			return EvaluateTemplate(`{
			  "kind": "Error",
			  "id": "{{.Status}}",
			  "href": "/api/clusters_mgmt/v1/errors/{{.Status}}",
			  "code": "CLUSTERS-MGMT-{{.Status}}",
			  "reason": "{{.Reason}}"
			}`,
				"Status", status,
				"Reason", http.StatusText(status))
		}

		twoPools := `{
		  "kind": "NodePoolList",
		  "page": 1,
		  "size": 2,
		  "total": 2,
		  "items": [
		    {"kind": "NodePool", "id": "workers", "replicas": 2},
		    {"kind": "NodePool", "id": "pool1", "replicas": 3}
		  ]
		}`

		// requestsSince returns the method and path of every request received after
		// the first n requests, so a test can assert what a single command sent.
		requestsSince := func(n int) []string {
			var requests []string
			for _, req := range TestServer.ReceivedRequests()[n:] {
				requests = append(requests, req.Method+" "+req.URL.Path)
			}
			return requests
		}

		expectPoolInState := func() {
			resource := Terraform.Resource("rhcs_hcp_machine_pool", "pool1")
			Expect(resource).To(MatchJQ(".attributes.id", "pool1"))
		}

		expectPoolNotInState := func() {
			pools, err := JQ(`.resources[]? | select(.type == "rhcs_hcp_machine_pool")`, Terraform.State())
			Expect(err).NotTo(HaveOccurred())
			Expect(pools).To(BeEmpty())
		}

		// extraPoolAttributes is appended to the configuration of the pool that every
		// test in this context starts with. Nested contexts set it in BeforeEach.
		var extraPoolAttributes string

		BeforeEach(func() {
			extraPoolAttributes = ""
		})

		JustBeforeEach(func() {
			createPool(clusterId, "pool1", extraPoolAttributes)
		})

		It("can delete a machine pool", func() {
			// Prepare for refresh (Read) of the pools prior to changes
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, "pool1")
			// Prepare for the delete of pool1
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/pool1"),
					RespondWithJSON(http.StatusOK, `{}`),
				),
			)

			// Re-apply w/ empty source so that pool1 is deleted
			Terraform.Source("")
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})
		It("will return an error if delete fails and not the last pool", func() {
			// Prepare for refresh (Read) of the pools prior to changes
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, "pool1")
			// Prepare for the delete of pool1
			TestServer.AppendHandlers(
				CombineHandlers( // Fail the delete
					VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/pool1"),
					RespondWithJSON(http.StatusBadRequest, `{}`), // XXX Fix description
				),
				CombineHandlers( // List returns more than 1 pool
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools"),
					RespondWithJSONTemplate(http.StatusOK, `{
						"kind": "NodePoolList",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools",
						"page": 1,
						"size": 2,
						"total": 2,
						"items": [
						  {
							"kind": "NodePool",
							"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/worker",
							"id": "worker",
							"replicas": 2,
							"availability_zone": "us-east-1a",
							"aws_node_pool":{
							   "instance_type":"r5.xlarge",
							   "instance_profile": "bla",
							   "ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						  },
						  {
							"kind": "NodePool",
							"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/pool1",
							"id": "pool1",
							"replicas": 2,
							"availability_zone": "us-east-1a",
							"aws_node_pool":{
							   "instance_type":"r5.xlarge",
							   "instance_profile": "bla",
							   "ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						  }
						]
					  }`),
				),
			)

			// Re-apply w/ empty source so that pool1 is (attempted) deleted
			Terraform.Source("")
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Cannot delete machine pool")
			expectPoolInState()
		})
		It("will ignore the error if delete fails and is the last pool", func() {
			// Prepare for refresh (Read) of the pools prior to changes
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, "pool1")
			// Prepare for the delete of pool1
			TestServer.AppendHandlers(
				CombineHandlers( // Fail the delete
					VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/pool1"),
					RespondWithJSON(http.StatusBadRequest, `{}`), // XXX Fix description
				),
				CombineHandlers( // List returns only 1 pool
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools"),
					RespondWithJSONTemplate(http.StatusOK, `{
						"kind": "NodePoolList",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools",
						"page": 1,
						"size": 1,
						"total": 1,
						"items": [
						  {
							"kind": "NodePool",
							"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/pool1",
							"id": "pool1",
							"replicas": 2,
							"availability_zone": "us-east-1a",
							"aws_node_pool":{
							   "instance_type":"r5.xlarge",
							   "instance_profile": "bla",
							   "ec2_metadata_http_tokens": "required"
							},
							"version": {
								"raw_id": "4.14.10"
							},
							"subnet": "subnet-123",
							"auto_repair": true
						  }
						]
					  }`),
				),
			)

			// Re-apply w/ empty source so that pool1 is (attempted) deleted
			Terraform.Source("")
			// Last pool, we ignore the error, so this succeeds
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("removes the pool from the state during refresh when the cluster no longer exists", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+clusterId),
					RespondWithJSON(http.StatusNotFound, clusterNotFound),
				),
			)

			requestsBefore := len(TestServer.ReceivedRequests())
			runOutput := Terraform.Run("apply", "-refresh-only", "-auto-approve")
			Expect(runOutput.ExitCode).To(BeZero())
			expectPoolNotInState()
			Expect(requestsSince(requestsBefore)).To(Equal([]string{
				http.MethodGet + " " + clusterUri + clusterId,
			}))
		})

		It("destroys without sending a delete request when the cluster no longer exists", func() {
			// The refresh that precedes the destroy is the only request expected:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, clusterUri+clusterId),
					RespondWithJSON(http.StatusNotFound, clusterNotFound),
				),
			)

			requestsBefore := len(TestServer.ReceivedRequests())
			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyErrorDoesNotContainSubstring("Cannot delete machine pool")
			expectPoolNotInState()
			Expect(requestsSince(requestsBefore)).NotTo(ContainElement(http.MethodDelete + " " + poolPath))
		})

		It("treats a not found response to the delete request as success when the cluster no longer exists", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodDelete, poolPath),
					RespondWithJSON(http.StatusNotFound, clusterNotFound),
				),
			)

			// Skip the refresh so that the delete request is sent, as happens when the
			// cluster is removed after the refresh:
			requestsBefore := len(TestServer.ReceivedRequests())
			runOutput := Terraform.Run("destroy", "-refresh=false", "-auto-approve")
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyErrorDoesNotContainSubstring("Cannot delete machine pool")
			runOutput.VerifyOutputDoesNotContainSubstring("Cannot delete machine pool")
			expectPoolNotInState()
			Expect(requestsSince(requestsBefore)).To(Equal([]string{
				http.MethodDelete + " " + poolPath,
			}))
		})

		It("treats a not found response to the delete request as success when the pool no longer exists", func() {
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, "pool1")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodDelete, poolPath),
					RespondWithJSON(http.StatusNotFound, poolNotFound),
				),
			)

			Terraform.Source("")
			requestsBefore := len(TestServer.ReceivedRequests())
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputDoesNotContainSubstring("Cannot delete machine pool")
			expectPoolNotInState()
			Expect(requestsSince(requestsBefore)).NotTo(ContainElement(http.MethodGet + " " + poolsPath))
		})

		for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
			It("keeps the pool in the state when reading the cluster fails with "+http.StatusText(status), func() {
				// Routed rather than appended because the SDK retries GET requests
				// that fail with a server error:
				TestServer.RouteToHandler(
					http.MethodGet,
					clusterUri+clusterId,
					RespondWithJSON(status, apiError(status)),
				)

				runOutput := Terraform.Run("apply", "-refresh-only", "-auto-approve")
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Can't find cluster")
				expectPoolInState()
			})

			It("keeps the pool in the state when deleting it fails with "+http.StatusText(status), func() {
				prepareClusterRead(clusterId)
				preparePoolRead(clusterId, "pool1")
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodDelete, poolPath),
						RespondWithJSON(status, apiError(status)),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, poolsPath),
						RespondWithJSON(http.StatusOK, twoPools),
					),
				)

				Terraform.Source("")
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Cannot delete machine pool with identifier 'pool1'")
				expectPoolInState()
			})
		}

		It("keeps the pool in the state when reading the pool fails", func() {
			prepareClusterRead(clusterId)
			// Routed rather than appended because the SDK retries GET requests that
			// fail with a server error:
			TestServer.RouteToHandler(
				http.MethodGet,
				poolPath,
				RespondWithJSON(http.StatusInternalServerError, apiError(http.StatusInternalServerError)),
			)

			runOutput := Terraform.Run("apply", "-refresh-only", "-auto-approve")
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Failed to fetch machine pool")
			expectPoolInState()
		})

		Context("with ignore_deletion_error enabled", func() {
			BeforeEach(func() {
				extraPoolAttributes = "ignore_deletion_error = true"
			})

			It("removes the pool without a warning when the delete request returns not found", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodDelete, poolPath),
						RespondWithJSON(http.StatusNotFound, clusterNotFound),
					),
				)

				runOutput := Terraform.Run("destroy", "-refresh=false", "-auto-approve")
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputDoesNotContainSubstring("Cannot delete machine pool")
				expectPoolNotInState()
			})

			It("removes the pool with a warning when the delete request fails", func() {
				prepareClusterRead(clusterId)
				preparePoolRead(clusterId, "pool1")
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodDelete, poolPath),
						RespondWithJSON(http.StatusInternalServerError, apiError(http.StatusInternalServerError)),
					),
				)

				Terraform.Source("")
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("An error occurred deleting the pool")
				expectPoolNotInState()
			})
		})
	})

	Context("Management", func() {
		BeforeEach(func() {
			prepareClusterRead("123")
		})
		It("Can create machine pool with management", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".management_upgrade.type", "Replace"),
					VerifyJQ(".management_upgrade.max_surge", "2"),
					VerifyJQ(".management_upgrade.max_unavailable", "1"),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "2",
					   "max_unavailable": "1"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				management = {
					type            = "Replace"
					max_surge       = "2"
					max_unavailable = "1"
				}
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.management.type", "Replace"))
			Expect(resource).To(MatchJQ(".attributes.management.max_surge", "2"))
			Expect(resource).To(MatchJQ(".attributes.management.max_unavailable", "1"))
		})

		It("Can create machine pool without management and API defaults populate state", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "1",
					   "max_unavailable": "0"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.management.type", "Replace"))
			Expect(resource).To(MatchJQ(".attributes.management.max_surge", "1"))
			Expect(resource).To(MatchJQ(".attributes.management.max_unavailable", "0"))
		})

		It("Does not produce a perpetual diff when management is omitted", func() {
			// Create
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "1",
					   "max_unavailable": "0"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			hclConfig := `
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				version = "4.14.10"
				auto_repair = true
			}`
			Terraform.Source(hclConfig)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Second apply with the same config - read handlers for refresh
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "1",
					   "max_unavailable": "0"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(hclConfig)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Can create machine pool with management using percentage values", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					VerifyJQ(".management_upgrade.max_surge", "25%"),
					VerifyJQ(".management_upgrade.max_unavailable", "10%"),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "25%",
					   "max_unavailable": "10%"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				management = {
					max_surge       = "25%"
					max_unavailable = "10%"
				}
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.management.max_surge", "25%"))
			Expect(resource).To(MatchJQ(".attributes.management.max_unavailable", "10%"))
		})

		It("Can update machine pool management", func() {
			// Create
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/node_pools",
					),
					RespondWithJSON(http.StatusCreated, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "1",
					   "max_unavailable": "0"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				management = {
					max_surge       = "1"
					max_unavailable = "0"
				}
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Update - Read
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "1",
					   "max_unavailable": "0"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)
			// Update - Get for doUpdate
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "1",
					   "max_unavailable": "0"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)
			// Update - PATCH
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPatch,
						"/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool",
					),
					VerifyJQ(".management_upgrade.max_surge", "25%"),
					VerifyJQ(".management_upgrade.max_unavailable", "10%"),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "25%",
					   "max_unavailable": "10%"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)
			// GET after PATCH (doUpdate re-reads authoritative state)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{
					"id":"my-pool",
					"aws_node_pool":{
					   "instance_type":"r5.xlarge",
					   "instance_profile": "bla",
					   "ec2_metadata_http_tokens": "required"
					},
					"auto_repair": true,
					"replicas":4,
					"subnet":"id-1",
					"availability_zone":"us-east-1a",
					"management_upgrade": {
					   "type": "Replace",
					   "max_surge": "25%",
					   "max_unavailable": "10%"
					},
					"version": {
						"raw_id": "4.14.10"
					}
				}`),
				),
			)

			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				management = {
					max_surge       = "25%"
					max_unavailable = "10%"
				}
				version = "4.14.10"
				auto_repair = true
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.management.max_surge", "25%"))
			Expect(resource).To(MatchJQ(".attributes.management.max_unavailable", "10%"))
		})

		It("Validates management max_surge format", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				management = {
					max_surge       = "abc"
					max_unavailable = "0"
				}
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("must be a non-negative integer")
		})

		It("Validates management max_unavailable format", func() {
			Terraform.Source(`
			resource "rhcs_hcp_machine_pool" "my_pool" {
				cluster      = "123"
				name         = "my-pool"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				autoscaling = {
					enabled = false,
				}
				subnet_id = "id-1"
				replicas     = 4
				management = {
					max_surge       = "1"
					max_unavailable = "-1"
				}
				auto_repair = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("must be a non-negative integer")
		})

		It("Reads management via data source", func() {
			nodePoolResponse := `{
				"id":"my-pool",
				"aws_node_pool":{
				   "instance_type":"r5.xlarge",
				   "instance_profile": "bla",
				   "ec2_metadata_http_tokens": "required"
				},
				"auto_repair": true,
				"replicas":4,
				"subnet":"id-1",
				"availability_zone":"us-east-1a",
				"management_upgrade": {
				   "type": "Replace",
				   "max_surge": "1",
				   "max_unavailable": "0"
				},
				"version": {
					"raw_id": "4.14.10"
				}
			}`
			// Read for plan phase
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolResponse),
				),
			)
			// Read for apply phase
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolResponse),
				),
			)

			Terraform.Source(`
			data "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name    = "my-pool"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.management.type", "Replace"))
			Expect(resource).To(MatchJQ(".attributes.management.max_surge", "1"))
			Expect(resource).To(MatchJQ(".attributes.management.max_unavailable", "0"))
		})

		It("Reads absent management as null via data source", func() {
			nodePoolResponse := `{
				"id":"my-pool",
				"aws_node_pool":{
				   "instance_type":"r5.xlarge",
				   "instance_profile": "bla",
				   "ec2_metadata_http_tokens": "required"
				},
				"auto_repair": true,
				"replicas":4,
				"subnet":"id-1",
				"availability_zone":"us-east-1a",
				"version": {
					"raw_id": "4.14.10"
				}
			}`
			// Read for plan phase
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolResponse),
				),
			)
			// Read for apply phase
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolResponse),
				),
			)

			Terraform.Source(`
			data "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name    = "my-pool"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(".attributes.management", nil))
			Expect(resource).To(MatchJQ(".attributes.aws_node_pool.tags", nil))
		})

		It("Reports the pool's own tags via data source", func() {
			nodePoolResponse := `{
				"id":"my-pool",
				"aws_node_pool":{
				   "instance_type":"r5.xlarge",
				   "instance_profile": "bla",
				   "ec2_metadata_http_tokens": "required",
				   "tags": {"cluster-tag": "cluster-value", "pool-tag": "x"}
				},
				"auto_repair": true,
				"replicas":4,
				"subnet":"id-1",
				"availability_zone":"us-east-1a",
				"version": {
					"raw_id": "4.14.10"
				}
			}`
			// Read for plan phase
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolResponse),
				),
			)
			// Read for apply phase
			prepareClusterRead("123")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/node_pools/my-pool"),
					RespondWithJSON(http.StatusOK, nodePoolResponse),
				),
			)

			Terraform.Source(`
			data "rhcs_hcp_machine_pool" "my_pool" {
				cluster = "123"
				name    = "my-pool"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_hcp_machine_pool", "my_pool")
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags | length`, 1))
			Expect(resource).To(MatchJQ(`.attributes.aws_node_pool.tags["pool-tag"]`, "x"))
		})
	})

	Context("Upgrade", func() {
		clusterId := "123"
		poolId := "pool1"
		const emptyNodePoolUpgradePolicies = `
		{
			"page": 1,
			"size": 0,
			"total": 0,
			"items": []
		}`
		v4141Spec, err := cmv1.NewVersion().ChannelGroup("stable").
			Enabled(true).
			ROSAEnabled(true).
			HostedControlPlaneEnabled(true).
			ID("openshift-v4.14.1").
			RawID("v4.14.1").Build()
		b := new(strings.Builder)
		err = cmv1.MarshalVersion(v4141Spec, b)
		Expect(err).ToNot(HaveOccurred())
		v4141Info := b.String()
		prepareClusterRead := func(clusterId string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId),
					RespondWithJSONTemplate(http.StatusOK, `
					{
						"id": "{{.ClusterId}}",
						"name": "my-cluster",
						"multi_az": true,
						"nodes": {
							"availability_zones": [
								"us-east-1a",
								"us-east-1b",
								"us-east-1c"
							]
						},
						"state": "ready",
						"version": {
							"channel_group": "stable",
							"id": "openshitf-v4.14.0",
							"raw_id": "4.14.0",
							"enabled": true,
							"rosa_enabled": true,
							"hosted_control_plane_enabled": true,
							"available_upgrades": ["4.14.1"]
						}
					}`, "ClusterId", clusterId),
				),
			)
		}

		preparePoolRead := func(clusterId string, poolId string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/"+poolId),
					RespondWithJSONTemplate(http.StatusOK, `
					{
						"id": "{{.PoolId}}",
						"kind": "NodePool",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/{{.PoolId}}",
						"replicas": 3,
						"aws_node_pool":{
							"instance_type":"r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						},
						"version": {
							"channel_group": "stable",
							"id": "openshift-v4.14.0",
							"raw_id": "4.14.0",
							"enabled": true,
							"rosa_enabled": true,
							"hosted_control_plane_enabled": true,
							"available_upgrades": ["4.14.1"]
						},
						"auto_repair": true,
						"subnet": "subnet-123"
					}`, "PoolId", poolId, "ClusterId", clusterId),
				),
			)
		}

		createPool := func(clusterId string, poolId string) {
			prepareClusterRead(clusterId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools",
					),
					RespondWithJSONTemplate(http.StatusOK, `{
						"id": "{{.PoolId}}",
						"name": "{{.PoolId}}",
						"aws_node_pool":{
							"instance_type":"r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						},
						"replicas": 3,
						"availability_zone": "us-east-1a",
						"version": {
							"raw_id": "4.14.0"
						},
						"auto_repair": true,
						"subnet": "subnet-123"
					}`, "PoolId", poolId),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				  cluster      = "{{.ClusterId}}"
				  name         = "{{.PoolId}}"
				  aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.0"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			// Run the apply command:
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_hcp_machine_pool", poolId)
			Expect(resource).To(MatchJQ(".attributes.cluster", clusterId))
			Expect(resource).To(MatchJQ(".attributes.id", poolId))
			Expect(resource).To(MatchJQ(".attributes.name", poolId))
		}

		BeforeEach(func() {
			createPool(clusterId, "pool1")
		})

		It("Upgrades Machine Pool", func() {
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies"),
					RespondWithJSON(http.StatusOK, emptyNodePoolUpgradePolicies),
				),
				// Look for gate agreements by posting an upgrade policy w/ dryRun
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/node_pools/pool1/upgrade_policies", "dryRun=true"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusBadRequest, `{
						"kind": "Error",
						"id": "400",
						"href": "/api/clusters_mgmt/v1/errors/400",
						"code": "CLUSTERS-MGMT-400",
						"reason": "There are missing version gate agreements for this cluster. See details.",
						"details": [
						{
							"kind": "VersionGate",
							"id": "999",
							"href": "/api/clusters_mgmt/v1/version_gates/596326fb-d1ea-11ed-9f29-0a580a8312f9",
							"version_raw_id_prefix": "4.14",
							"label": "api.openshift.com/gate-sts",
							"value": "4.14",
							"warning_message": "STS roles must be updated blah blah blah",
							"description": "OpenShift STS clusters include new required cloud provider permissions in OpenShift 4.YY.",
							"documentation_url": "https://access.redhat.com/solutions/0000000",
							"sts_only": true,
							"creation_timestamp": "2023-04-03T06:39:57.057613Z"
						}
						],
						"operation_id": "8f2d2946-c4ef-4c2f-877b-c19eb17dc918"
					}`),
				),
				// Send acks for all gate agreements
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/gate_agreements"),
					VerifyJQ(".version_gate.id", "999"),
					RespondWithJSON(http.StatusCreated, `{
						"kind": "VersionGateAgreement",
						"id": "888",
						"href": "/api/clusters_mgmt/v1/clusters/24g9q8jhdhv66fi41jfiuup5lsvu61fi/gate_agreements/d2e8d371-1033-11ee-9f05-0a580a820bdb",
						"version_gate": {
						"kind": "VersionGate",
						"id": "999",
						"href": "/api/clusters_mgmt/v1/version_gates/596326fb-d1ea-11ed-9f29-0a580a8312f9",
						"version_raw_id_prefix": "4.14",
						"label": "api.openshift.com/gate-sts",
						"value": "4.14",
						"warning_message": "STS blah blah blah",
						"description": "OpenShift STS clusters include new required cloud provider permissions in OpenShift 4.YY.",
						"documentation_url": "https://access.redhat.com/solutions/0000000",
						"sts_only": true,
						"creation_timestamp": "2023-04-03T06:39:57.057613Z"
						},
						"creation_timestamp": "2023-06-21T13:02:06.291443Z"
					}`),
				),
				// Create an upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/node_pools/pool1/upgrade_policies"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusCreated, `
					{
						"id": "123",
						"schedule_type": "manual",
						"upgrade_type": "OSD",
						"version": "4.14.1",
						"next_run": "2023-06-09T20:59:00Z",
						"cluster_id": "123",
						"enable_minor_version_upgrades": true
					}`),
				),
				// Patch the cluster (w/ no changes)
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route+"/node_pools/pool1"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "pool1",
						"replicas": 3,
						"subnet": "subnet-123",
						"auto_repair": true
					}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "pool1",
						"replicas": 3,
						"subnet": "subnet-123",
						"auto_repair": true
					}`),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				cluster      = "{{.ClusterId}}"
				name         = "{{.PoolId}}"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.1"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			// Run the apply command:
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Does nothing if upgrade is in progress to a different version than the desired", func() {
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
						"page": 1,
						"size": 1,
						"total": 1,
						"items": [
							{
								"id": "456",
								"schedule_type": "manual",
								"upgrade_type": "NodePool",
								"version": "4.14.0",
								"next_run": "2023-06-09T20:59:00Z",
								"cluster_id": "123",
								"enable_minor_version_upgrades": true
							}
						]
					}`),
				),
				// Check it's state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "456",
						"state": {
							"description": "Upgrade in progress",
							"value": "started"
						}
					}`),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				cluster      = "{{.ClusterId}}"
				name         = "{{.PoolId}}"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.1"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			// Will fail due to upgrade in progress
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("Cancels and upgrade for the wrong version & schedules new", func() {
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
						"page": 1,
						"size": 1,
						"total": 1,
						"items": [
							{
								"id": "456",
								"node_pool_id": "pool1",
								"cluster_id": "123",
								"schedule_type": "manual",
								"upgrade_type": "NodePool",
								"version": "4.14.0",
								"next_run": "2023-06-09T20:59:00Z",
								"cluster_id": "123",
								"enable_minor_version_upgrades": true
							}
						]
					}`),
				),
				// Check it's state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "456",
						"cluster_id": "123",
						"state": {
							"description": "Upgrade in progress",
							"value": "scheduled"
						}
					}`),
				),
				// Delete existing upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodDelete, cluster123Route+"/node_pools/pool1/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, "{}"),
				),
				// Look for gate agreements by posting an upgrade policy w/ dryRun (no gates necessary)
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/node_pools/pool1/upgrade_policies", "dryRun=true"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusNoContent, ""),
				),
				// Create an upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/node_pools/pool1/upgrade_policies"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusCreated, `
					{
						"id": "123",
						"schedule_type": "manual",
						"upgrade_type": "OSD",
						"version": "4.14.1",
						"next_run": "2023-06-09T20:59:00Z",
						"cluster_id": "123",
						"enable_minor_version_upgrades": true
					}`),
				),
				// Patch the cluster (w/ no changes)
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route+"/node_pools/pool1"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "pool1",
						"replicas": 3,
						"subnet": "subnet-123",
						"auto_repair": true
					}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "pool1",
						"replicas": 3,
						"subnet": "subnet-123",
						"auto_repair": true
					}`),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				cluster      = "{{.ClusterId}}"
				name         = "{{.PoolId}}"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.1"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Cancels upgrade if version=current_version", func() {
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			prepareClusterRead(clusterId)
			preparePoolRead(clusterId, poolId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
						"page": 1,
						"size": 1,
						"total": 1,
						"items": [
							{
								"id": "456",
								"node_pool_id": "pool1",
								"cluster_id": "123",
								"schedule_type": "manual",
								"upgrade_type": "NodePool",
								"version": "4.14.0",
								"next_run": "2023-06-09T20:59:00Z",
								"cluster_id": "123",
								"enable_minor_version_upgrades": true
							}
						]
					}`),
				),
				// Check it's state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "456",
						"cluster_id": "123",
						"state": {
							"description": "Upgrade in progress",
							"value": "scheduled"
						}
					}`),
				),
				// Delete existing upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodDelete, cluster123Route+"/node_pools/pool1/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, "{}"),
				),
				// Patch the cluster (w/ no changes)
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route+"/node_pools/pool1"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "pool1",
						"replicas": 3,
						"subnet": "subnet-123"
					}`),
				),
				// GET after PATCH (doUpdate re-reads authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1", "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `
					{
						"id": "pool1",
						"replicas": 3,
						"subnet": "subnet-123"
					}`),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				cluster      = "{{.ClusterId}}"
				name         = "{{.PoolId}}"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.0"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("is an error to request a version older than current", func() {
			prepareClusterRead(clusterId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/"+poolId),
					RespondWithJSONTemplate(http.StatusOK, `
					{
						"id": "{{.PoolId}}",
						"kind": "NodePool",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/{{.PoolId}}",
						"replicas": 3,
						"aws_node_pool":{
							"instance_type":"r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						},
						"version": {
							"channel_group": "stable",
							"id": "openshift-v4.14.2",
							"raw_id": "4.14.2",
							"enabled": true,
							"rosa_enabled": true,
							"hosted_control_plane_enabled": true,
							"available_upgrades": ["4.14.3"]
						},
						"subnet": "subnet-123"
					}`, "PoolId", poolId, "ClusterId", clusterId),
				),
			)
			prepareClusterRead(clusterId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/"+poolId),
					RespondWithJSONTemplate(http.StatusOK, `
					{
						"id": "{{.PoolId}}",
						"kind": "NodePool",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/{{.PoolId}}",
						"replicas": 3,
						"aws_node_pool":{
							"instance_type":"r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						},
						"version": {
							"channel_group": "stable",
							"id": "openshift-v4.14.2",
							"raw_id": "4.14.2",
							"enabled": true,
							"rosa_enabled": true,
							"hosted_control_plane_enabled": true,
							"available_upgrades": ["4.14.3"]
						},
						"subnet": "subnet-123"
					}`, "PoolId", poolId, "ClusterId", clusterId),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				cluster      = "{{.ClusterId}}"
				name         = "{{.PoolId}}"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.1"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("older than current is allowed as long as not changed", func() {
			prepareClusterRead(clusterId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/"+poolId),
					RespondWithJSONTemplate(http.StatusOK, `
					{
						"id": "{{.PoolId}}",
						"kind": "NodePool",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/{{.PoolId}}",
						"replicas": 3,
						"aws_node_pool":{
							"instance_type":"r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						},
						"version": {
							"channel_group": "stable",
							"id": "openshift-v4.14.1",
							"raw_id": "4.14.1",
							"enabled": true,
							"rosa_enabled": true,
							"hosted_control_plane_enabled": true
						},
						"subnet": "subnet-123",
						"auto_repair": true
					}`, "PoolId", poolId, "ClusterId", clusterId),
				),
			)
			prepareClusterRead(clusterId)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/"+clusterId+"/node_pools/"+poolId),
					RespondWithJSONTemplate(http.StatusOK, `
					{
						"id": "{{.PoolId}}",
						"kind": "NodePool",
						"href": "/api/clusters_mgmt/v1/clusters/{{.ClusterId}}/node_pools/{{.PoolId}}",
						"replicas": 3,
						"aws_node_pool":{
							"instance_type":"r5.xlarge",
							"instance_profile": "bla",
							"ec2_metadata_http_tokens": "required"
						},
						"version": {
							"channel_group": "stable",
							"id": "openshift-v4.14.1",
							"raw_id": "4.14.1",
							"enabled": true,
							"rosa_enabled": true,
							"hosted_control_plane_enabled": true
						},
						"subnet": "subnet-123",
						"auto_repair": true
					}`, "PoolId", poolId, "ClusterId", clusterId),
				),
			)

			Terraform.Source(EvaluateTemplate(`
			resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
				cluster      = "{{.ClusterId}}"
				name         = "{{.PoolId}}"
				aws_node_pool = {
					instance_type = "r5.xlarge"
				}
				replicas     = 3
				subnet_id = "subnet-123"
				autoscaling = {
					enabled = false
				}
				version = "4.14.0"
				auto_repair = true
			}`, "PoolId", poolId, "ClusterId", clusterId))

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		Context("Un-acked gates", func() {
			BeforeEach(func() {
				prepareClusterRead(clusterId)
				preparePoolRead(clusterId, poolId)
				prepareClusterRead(clusterId)
				preparePoolRead(clusterId, poolId)
				prepareClusterRead(clusterId)
				preparePoolRead(clusterId, poolId)
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
						RespondWithJSON(http.StatusOK, v4141Info),
					),
					// Look for existing upgrade policies
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1/upgrade_policies"),
						RespondWithJSON(http.StatusOK, emptyNodePoolUpgradePolicies),
					),
					// Look for gate agreements by posting an upgrade policy w/ dryRun
					CombineHandlers(
						VerifyRequest(http.MethodPost, cluster123Route+"/node_pools/pool1/upgrade_policies", "dryRun=true"),
						VerifyJQ(".version", "4.14.1"),
						RespondWithJSON(http.StatusBadRequest, `{
							"kind": "Error",
							"id": "400",
							"href": "/api/clusters_mgmt/v1/errors/400",
							"code": "CLUSTERS-MGMT-400",
							"reason": "There are missing version gate agreements for this cluster. See details.",
							"details": [
							{
								"id": "999",
								"version_raw_id_prefix": "4.14",
								"label": "api.openshift.com/ackme",
								"value": "4.14",
								"warning_message": "user gotta ack",
								"description": "deprecations... blah blah blah",
								"documentation_url": "https://access.redhat.com/solutions/0000000",
								"sts_only": false,
								"creation_timestamp": "2023-04-03T06:39:57.057613Z"
							}
							],
							"operation_id": "8f2d2946-c4ef-4c2f-877b-c19eb17dc918"
						}`),
					),
				)
			})
			It("Fails upgrade for un-acked gates", func() {
				Terraform.Source(EvaluateTemplate(`
				resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
					cluster      = "{{.ClusterId}}"
					name         = "{{.PoolId}}"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					replicas     = 3
					subnet_id = "subnet-123"
					autoscaling = {
						enabled = false
					}
					version = "4.14.1"
					auto_repair = true
				}`, "PoolId", poolId, "ClusterId", clusterId))

				// Run the apply command:
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
			It("Fails upgrade if wrong version is acked", func() {
				Terraform.Source(EvaluateTemplate(`
				resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
					cluster      = "{{.ClusterId}}"
					name         = "{{.PoolId}}"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					replicas     = 3
					subnet_id = "subnet-123"
					autoscaling = {
						enabled = false
					}
					version = "4.14.1"
					upgrade_acknowledgements_for = "1.1"
					auto_repair = true
				}`, "PoolId", poolId, "ClusterId", clusterId))

				// Run the apply command:
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
			It("It acks gates if correct ack is provided", func() {
				TestServer.AppendHandlers(
					// Send acks for all gate agreements
					CombineHandlers(
						VerifyRequest(http.MethodPost, cluster123Route+"/gate_agreements"),
						VerifyJQ(".version_gate.id", "999"),
						RespondWithJSON(http.StatusCreated, `{
							"kind": "VersionGateAgreement",
							"id": "888",
							"href": "/api/clusters_mgmt/v1/clusters/24g9q8jhdhv66fi41jfiuup5lsvu61fi/gate_agreements/d2e8d371-1033-11ee-9f05-0a580a820bdb",
							"version_gate": {
							"id": "999",
							"version_raw_id_prefix": "4.14",
							"label": "api.openshift.com/gate-sts",
							"value": "4.14",
							"warning_message": "blah blah blah",
							"description": "whatever",
							"documentation_url": "https://access.redhat.com/solutions/0000000",
							"sts_only": false,
							"creation_timestamp": "2023-04-03T06:39:57.057613Z"
							},
							"creation_timestamp": "2023-06-21T13:02:06.291443Z"
						}`),
					),
					// Create an upgrade policy
					CombineHandlers(
						VerifyRequest(http.MethodPost, cluster123Route+"/node_pools/pool1/upgrade_policies"),
						VerifyJQ(".version", "4.14.1"),
						RespondWithJSON(http.StatusCreated, `
						{
							"id": "123",
							"schedule_type": "manual",
							"upgrade_type": "OSD",
							"version": "4.14.1",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}`),
					),
					// Patch the cluster (w/ no changes)
					CombineHandlers(
						VerifyRequest(http.MethodPatch, cluster123Route+"/node_pools/pool1"),
						RespondWithJSON(http.StatusOK, `
						{
							"id": "pool1",
							"replicas": 3,
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
					),
					// GET after PATCH (doUpdate re-reads authoritative state)
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route+"/node_pools/pool1", "fetchUserTagsOnly=true"),
						RespondWithJSON(http.StatusOK, `
						{
							"id": "pool1",
							"replicas": 3,
							"subnet": "subnet-123",
							"auto_repair": true
						}`),
					),
				)
				Terraform.Source(EvaluateTemplate(`
				resource "rhcs_hcp_machine_pool" "{{.PoolId}}" {
					cluster      = "{{.ClusterId}}"
					name         = "{{.PoolId}}"
					aws_node_pool = {
						instance_type = "r5.xlarge"
					}
					replicas     = 3
					subnet_id = "subnet-123"
					autoscaling = {
						enabled = false
					}
					version = "4.14.1"
					upgrade_acknowledgements_for = "4.14"
					auto_repair = true
				}`, "PoolId", poolId, "ClusterId", clusterId))
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
		})
	})
})
