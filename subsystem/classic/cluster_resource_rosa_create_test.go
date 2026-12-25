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

// verifyNoVersionsProduct asserts the versions request omits the OCM 'product' query
// parameter: OCM rejects it for classic (only hosted control plane is a valid product).
var verifyNoVersionsProduct = func() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		Expect(r.URL.Query().Has("product")).To(BeFalse())
	}
}

const versionListPage1 = `{
	"kind": "VersionList",
	"page": 1,
	"size": 5,
	"total": 5,
	"items": [{
			"kind": "Version",
			"id": "openshift-v4.10.0",
			"href": "/api/clusters_mgmt/v1/versions/openshift-v4.10.0",
			"raw_id": "4.10.0",
			"available_channels": ["stable-4.10", "eus-4.10", "fast-4.10", "stable-4.11", "fast-4.11"]
		},
		{
			"kind": "Version",
			"id": "openshift-v4.10.1",
			"href": "/api/clusters_mgmt/v1/versions/openshift-v4.10.1",
			"raw_id": "4.10.1",
			"available_channels": ["stable-4.10", "eus-4.10", "fast-4.10", "stable-4.11", "fast-4.11", "stable-4.12", "fast-4.12"]
		},
		{
			"kind": "Version",
			"id": "openshift-4.14.0",
			"href": "/api/clusters_mgmt/v1/versions/openshift-4.14.0",
			"raw_id": "4.14.0",
			"available_channels": ["stable-4.14", "fast-4.14", "stable-4.15", "fast-4.15"]
		},
		{
			"kind": "Version",
			"id": "openshift-v4.11.1",
			"href": "/api/clusters_mgmt/v1/versions/openshift-v4.11.1",
			"raw_id": "4.11.1",
			"available_channels": ["stable-4.11", "fast-4.11", "stable-4.12", "fast-4.12"]
		},
		{
			"kind": "Version",
			"id": "openshift-v4.15.0",
			"href": "/api/clusters_mgmt/v1/versions/openshift-v4.15.0",
			"raw_id": "4.15.0",
			"available_channels": ["stable-4.15", "fast-4.15", "stable-4.16", "fast-4.16"]
		}
	]
}`

const v4_10_0Info = `{
	"kind": "Version",
	"id": "openshift-v4.10.0",
	"href": "/api/clusters_mgmt/v1/versions/openshift-v4.10.0",
	"raw_id": "4.10.0",
	"enabled": true,
	"default": false,
	"channel_group": "stable",
	"available_upgrades": ["4.10.1"],
	"rosa_enabled": true
}`

const v4_10_1Info = `{
	"kind": "Version",
	"id": "openshift-v4.10.1",
	"href": "/api/clusters_mgmt/v1/versions/openshift-v4.10.1",
	"raw_id": "4.10.1",
	"enabled": true,
	"default": false,
	"channel_group": "stable",
	"available_upgrades": [],
	"rosa_enabled": true
}`

const upgradePoliciesEmpty = `{
	"kind": "UpgradePolicyList",
	"page": 1,
	"size": 0,
	"total": 0,
	"items": []
}`

var _ = Describe("rhcs_cluster_rosa_classic - create", func() {
	// This is the cluster that will be returned by the server when asked to create or retrieve
	// a cluster.
	template := `{
	  "id": "123",
	  "external_id": "123",
	  "infra_id": "my-cluster-123",
	  "name": "my-cluster",
	  "domain_prefix": "mydomainprefix",
	  "state": "ready",
	  "region": {
	    "id": "us-west-1"
	  },
	  "aws": {
	    "ec2_metadata_http_tokens": "optional"
	  },
	  "multi_az": true,
	  "api": {
	    "url": "https://my-api.example.com"
	  },
	  "console": {
	    "url": "https://my-console.example.com"
	  },
      "properties": {
		 "rosa_creator_arn:": "arn:aws:iam::123456789012:user/dummy",
         "rosa_tf_version": "` + build.Version + `",
         "rosa_tf_commit": "` + build.Commit + `"
      },
	  "nodes": {
	    "compute": 3,
        "availability_zones": ["us-west-1a"],
	    "compute_machine_type": {
	      "id": "r5.xlarge"
	    }
	  },
	  "network": {
	    "machine_cidr": "10.0.0.0/16",
	    "service_cidr": "172.30.0.0/16",
	    "pod_cidr": "10.128.0.0/14",
	    "host_prefix": 23
	  },

	  "version": {
		  "id": "openshift-4.8.0",
		  "raw_id": "4.8.0"
	  },
      "dns" : {
          "base_domain": "mycluster-api.example.com"
      }
	}`

	templateWithTrustBundle := `{
	  "id": "123",
	  "external_id": "123",
	  "infra_id": "my-cluster-123",
	  "name": "my-cluster",
	  "domain_prefix": "mydomainprefix",
	  "additional_trust_bundle" : "REDUCTED",
	  "state": "ready",
	  "region": {
	    "id": "us-west-1"
	  },
	  "aws": {
	    "ec2_metadata_http_tokens": "optional"
	  },
	  "multi_az": true,
	  "api": {
	    "url": "https://my-api.example.com"
	  },
	  "console": {
	    "url": "https://my-console.example.com"
	  },
      "properties": {
         "rosa_tf_version": "` + build.Version + `",
         "rosa_tf_commit": "` + build.Commit + `"
      },
	  "nodes": {
	    "compute": 3,
        "availability_zones": ["us-west-1a"],
	    "compute_machine_type": {
	      "id": "r5.xlarge"
	    }
	  },
	  "network": {
	    "machine_cidr": "10.0.0.0/16",
	    "service_cidr": "172.30.0.0/16",
	    "pod_cidr": "10.128.0.0/14",
	    "host_prefix": 23
	  },

	  "version": {
		  "id": "openshift-4.8.0",
		  "raw_id": "4.8.0"
	  },
      "dns" : {
          "base_domain": "mycluster-api.example.com"
      }
	}`

	const templateReadyState = `{
	  "id": "123",
	  "name": "my-cluster",
	  "domain_prefix": "my-cluster",
	  "state": "ready",
	  "region": {
	    "id": "us-west-1"
	  },
	  "aws": {
	    "ec2_metadata_http_tokens": "optional"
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
	  "version": {
		  "id": "openshift-4.8.0",
		  "raw_id": "4.8.0"
	  },
      "nodes": {
	    "compute": 3,
        "availability_zones": ["us-west-1a"],
	    "compute_machine_type": {
	      "id": "r5.xlarge"
	    }
	  },
      "dns" : {
          "base_domain": "mycluster-api.example.com"
      }
	}`

	Context("rhcs_cluster_rosa_classic - create", func() {
		It("invalid az for region", func() {
			Terraform.Source(`
			resource "rhcs_cluster_rosa_classic" "my_cluster" {
			  name           = "my-cluster"
			  cloud_region   = "us-west-1"
              availability_zones = ["us-east-1a"]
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
			  version = "4.11.1"
			}`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("version with unsupported prefix error", func() {
			Terraform.Source(`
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
			  version = "openshift-v4.11.1"
			}`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		Context("Test channel groups", func() {
			It("doesn't append the channel group when on the default channel", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						verifyNoVersionsProduct(),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.version.id`, "openshift-v4.11.1"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v4.11.1"
						}
						]`),
					),
				)
				Terraform.Source(`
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
			  version = "4.11.1"
			}
		  `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("appends the channel group when on a non-default channel", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithPatchedJSON(http.StatusOK, versionListPage1, `[
						{
							"op": "add",
							"path": "/items/-",
							"value": {
								"kind": "Version",
								"id": "openshift-v4.50.0-fast",
								"href": "/api/clusters_mgmt/v1/versions/openshift-v4.50.0-fast",
								"raw_id": "4.50.0",
								"channel_group": "fast"
							}
						}
					]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.version.id`, "openshift-v4.50.0-fast"),
						VerifyJQ(`.version.channel_group`, "fast"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v4.50.0-fast"
						},
						{
							"op": "add",
							"path": "/version/channel_group",
							"value": "fast"
						}
						]`),
					),
				)
				Terraform.Source(`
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
			  channel_group = "fast"
			  version = "4.50.0"
			}
		  `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("returns an error when the version is not found in the channel group", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithPatchedJSON(http.StatusOK, versionListPage1, `[
						{
							"op": "add",
							"path": "/items/-",
							"value": {
								"kind": "Version",
								"id": "openshift-v4.50.0-fast",
								"href": "/api/clusters_mgmt/v1/versions/openshift-v4.50.0-fast",
								"raw_id": "4.50.0",
								"channel_group": "fast"
							}
						}
					]`),
					),
				)
				Terraform.Source(`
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
			  channel_group = "fast"
			  version = "4.99.99"
			}
		  `)
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
		})

		Context("Test channel parameter", func() {
			It("creates cluster with channel parameter", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.channel`, "stable-4.15"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"path": "/channel",
							"value": "stable-4.15"
						}]`),
					),
				)
				Terraform.Source(`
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
				  channel = "stable-4.15"
				  wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "stable-4.15"))
			})

			It("creates cluster with both channel and version specified", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.channel`, "fast-4.14"),
						VerifyJQ(`.version.id`, "openshift-v4.14.0-fast"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"path": "/channel",
							"value": "fast-4.14"
						},
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0-fast",
								"raw_id": "4.14.0"
							}
						}]`),
					),
				)
				Terraform.Source(`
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
				  channel = "fast-4.14"
				  version = "4.14.0"
				  wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "fast-4.14"))
				Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
			})

			It("fails when channel and channel_group are both specified", func() {
				Terraform.Source(`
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
				  channel = "stable-4.15"
				  channel_group = "stable"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Invalid Attribute Combination")
				runOutput.VerifyErrorContainsSubstring("These attributes cannot be configured together")
				runOutput.VerifyErrorContainsSubstring("[channel,channel_group]")
			})

			It("does not drift when channel_group is omitted and API returns stable", func() {
				// This test verifies backward compatibility when upgrading from old provider version
				TestServer.AppendHandlers(
					// Initial version fetch
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					// Create cluster - API returns channel_group="stable"
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"op": "replace",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "stable"
							}
						}]`),
					),
					// Refresh cluster state on re-apply (simulating provider upgrade)
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "replace",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "stable"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.14"
						}]`),
					),
					// Verify no PATCH is sent (no drift detected)
				)

				// Config omits both channel and channel_group
				Terraform.Source(`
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
				  wait_for_create_complete = false
				}`)

				// Initial apply - creates cluster
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel_group", "stable"))

				// Re-apply with same config (simulates provider upgrade)
				// Should not detect drift or send PATCH to nullify channel_group
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Verify state still has channel_group="stable"
				resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel_group", "stable"))
			})

			It("Fails with incompatible channel-only config and ec2_metadata_http_tokens", func() {
				// Channel "stable-4.10" resolves to 4.10.1, which fails ec2_metadata_http_tokens validation (minimum 4.11.0)
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_classic" "my_cluster" {
				  name           = "my-cluster"
				  cloud_region   = "us-west-1"
				  aws_account_id = "123456789012"
				  channel = "stable-4.10"
				  ec2_metadata_http_tokens = "required"
				  sts = {
					  operator_role_prefix = "test"
					  role_arn = "",
					  support_role_arn = "",
					  instance_iam_roles = {
						  master_role_arn = "",
						  worker_role_arn = "",
					  }
				  }
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("version '4.10.1' is not supported with ec2_metadata_http_tokens")
				runOutput.VerifyErrorContainsSubstring("minimum supported version is 4.11.0")
			})
		})

		Context("Update channel parameter", func() {
			BeforeEach(func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"path": "/version",
							"value": {
								"id": "openshift-v4.10.0",
								"raw_id": "4.10.0",
								"channel_group": "stable"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.10"
						}]`),
					),
				)
				Terraform.Source(`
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
				  wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "stable-4.10"))
				Expect(resource).To(MatchJQ(".attributes.current_version", "4.10.0"))
				Expect(resource).To(MatchJQ(".attributes.channel_group", "stable"))
				Expect(resource).To(MatchJQ(".attributes.version", nil))
			})

			It("successfully updates to a specific version", func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.10.0",
								"raw_id": "4.10.0",
								"channel_group": "stable",
								"available_upgrades": ["4.10.1"]
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.10"
						}]`),
					),
					// Get cluster info for upgrade validation
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.10.0",
								"raw_id": "4.10.0",
								"channel_group": "stable",
								"available_upgrades": ["4.10.1"]
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.10"
						}]`),
					),
					// Validate upgrade versions
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.10.1"),
						RespondWithJSON(http.StatusOK, v4_10_1Info),
					),
					// Look for existing upgrade policies
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/upgrade_policies"),
						RespondWithJSON(http.StatusOK, upgradePoliciesEmpty),
					),
					// Look for gate agreements by posting an upgrade policy w/ dryRun
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/upgrade_policies", "dryRun=true"),
						VerifyJQ(".version", "4.10.1"),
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
								"version_raw_id_prefix": "4.10",
								"label": "api.openshift.com/gate-sts",
								"value": "4.10",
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
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/gate_agreements"),
						VerifyJQ(".version_gate.id", "999"),
						RespondWithJSON(http.StatusCreated, `{
							"kind": "VersionGateAgreement",
							"id": "888",
							"href": "/api/clusters_mgmt/v1/clusters/24g9q8jhdhv66fi41jfiuup5lsvu61fi/gate_agreements/d2e8d371-1033-11ee-9f05-0a580a820bdb",
							"version_gate": {
							"kind": "VersionGate",
							"id": "999",
							"href": "/api/clusters_mgmt/v1/version_gates/596326fb-d1ea-11ed-9f29-0a580a8312f9",
							"version_raw_id_prefix": "4.10",
							"label": "api.openshift.com/gate-sts",
							"value": "4.10",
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
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/upgrade_policies"),
						VerifyJQ(".version", "4.10.1"),
						RespondWithJSON(http.StatusCreated, `{
							"id": "123",
							"schedule_type": "manual",
							"upgrade_type": "OSD",
							"version": "4.10.1",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}`),
					),
					// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusOK, template),
					),
				)
				Terraform.Source(`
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
				  version = "4.10.1"
				  wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.version", "4.10.1"))
			})

			It("successfully updates channel", func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.10.0",
								"raw_id": "4.10.0",
								"channel_group": "stable"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.10"
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
						VerifyJQ(`.channel`, "fast-4.10"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.10.0",
								"raw_id": "4.10.0",
								"channel_group": "fast"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "fast-4.10"
						}]`),
					),
					// GET after cluster PATCH (authoritative state)
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.10.0",
								"raw_id": "4.10.0",
								"channel_group": "fast"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "fast-4.10"
						}]`),
					),
				)
				Terraform.Source(`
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
				  channel = "fast-4.10"
				  wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "fast-4.10"))
				Expect(resource).To(MatchJQ(".attributes.channel_group", "fast"))
			})

			It("fails when trying to change both channel and version simultaneously", func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "stable"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.14"
						}]`),
					),
				)
				Terraform.Source(`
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
				  version = "4.14.1"
				  channel = "fast-4.14"
				  wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Cannot change channel and version simultaneously")
			})
		})

		Context("Test wait attribute", func() {
			It("Create cluster and wait till it will be in error state", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
					),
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
                      "path": "/state",
					  "value": "error"
					}]`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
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
			wait_for_create_complete = true
		  }
		`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Cluster '123' is in state 'error' and will not become ready")
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.state", "error"))
			})

			It("Create cluster and wait till it will be in ready state", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
					),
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
                      "path": "/state",
					  "value": "ready"
					}]`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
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
			wait_for_create_complete = true
		  }
		`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.state", "ready"))
			})

			It("Create cluster and keep it in state when the wait timeout is not positive", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
                      "path": "/state",
					  "value": "installing"
					}]`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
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
			wait_for_create_complete = true
			max_cluster_wait_timeout_in_minutes = 0
		  }
		`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("timeout must be greater than 0 minutes")
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.id", "123"))
				Expect(resource).To(MatchJQ(".attributes.state", "installing"))
				// The cluster is not read: there is no wait without a valid timeout.
				for _, req := range TestServer.ReceivedRequests() {
					Expect(req.Method == http.MethodGet &&
						req.URL.Path == "/api/clusters_mgmt/v1/clusters/123").To(BeFalse())
				}
			})

			// The two specs below are a matched pair that differ only in the value of
			// wait_for_create_complete. The provider's inline readiness waiter
			// (common.DefaultClusterWait) always begins by reading the cluster, and in a single
			// create apply nothing else reads it, so the number of GETs on the cluster path tells
			// the two behaviors apart without depending on how far a cluster has progressed or on
			// how long anything took. The false case is the regression guard for the Day 1
			// no-waiter behavior that tests/e2e exercises end to end in [id:74748]; the true case
			// is its control, and shows the count does detect a waiter that runs.
			Context("wait_for_create_complete", func() {
				const clusterPath = "/api/clusters_mgmt/v1/clusters/123"
				const stsPatch = `{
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
					}`
				clusterPatch := func(state string) string {
					return fmt.Sprintf(`[%s,{"op": "replace", "path": "/state", "value": %q}]`,
						stsPatch, state)
				}
				// clusterGets counts the reads sent to the cluster itself. Sub-resource paths
				// such as .../delete_protection are deliberately not counted.
				clusterGets := func() int {
					count := 0
					for _, req := range TestServer.ReceivedRequests() {
						if req.Method == http.MethodGet && req.URL.Path == clusterPath {
							count++
						}
					}
					return count
				}
				clusterConfig := func(waitForCreateComplete bool) string {
					return fmt.Sprintf(`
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
			wait_for_create_complete = %t
		  }
		`, waitForCreateComplete)
				}

				It("does not poll for cluster readiness when wait_for_create_complete is false", func() {
					// No handler is registered for the cluster path on purpose: the mock server
					// rejects unhandled requests, so a readiness read would already fail the spec
					// before the explicit count below is evaluated.
					TestServer.AppendHandlers(
						CombineHandlers(
							VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
							RespondWithJSON(http.StatusOK, versionListPage1),
						),
						CombineHandlers(
							VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
							RespondWithPatchedJSON(http.StatusCreated, template, clusterPatch("installing")),
						),
					)

					Terraform.Source(clusterConfig(false))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.state", "installing"))
					Expect(clusterGets()).To(BeZero())
				})

				It("polls for cluster readiness when wait_for_create_complete is true", func() {
					TestServer.AppendHandlers(
						CombineHandlers(
							VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
							RespondWithJSON(http.StatusOK, versionListPage1),
						),
						CombineHandlers(
							VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
							RespondWithPatchedJSON(http.StatusCreated, template, clusterPatch("installing")),
						),
						CombineHandlers(
							VerifyRequest(http.MethodGet, clusterPath),
							RespondWithPatchedJSON(http.StatusOK, template, clusterPatch("ready")),
						),
					)

					Terraform.Source(clusterConfig(true))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(clusterGets()).To(Equal(1))
				})
			})

			Context("wait_for_urls", func() {
				const clusterPath = "/api/clusters_mgmt/v1/clusters/123"
				const stsPatch = `{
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
					}`
				// OCM omits the URLs until they are assigned.
				const removeAPIURL = `{"op": "remove", "path": "/api"}`
				const removeConsoleURL = `{"op": "remove", "path": "/console"}`
				const apiURL = "https://my-api.example.com"
				const bothWaitAttributes = `
			wait_for_create_complete = true
			wait_for_urls = true`
				const consoleURL = "https://my-console.example.com"

				setState := func(state string) string {
					return fmt.Sprintf(`{"op": "replace", "path": "/state", "value": %q}`, state)
				}
				// clusterPatch returns the patch applied to the cluster template. Without extra
				// operations the cluster is ready and reports both URLs.
				clusterPatch := func(ops ...string) string {
					return "[" + strings.Join(append([]string{stsPatch}, ops...), ",") + "]"
				}
				versionsHandler := func() http.HandlerFunc {
					return CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					)
				}
				createHandler := func() http.HandlerFunc {
					return CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template,
							clusterPatch(setState("installing"), removeAPIURL, removeConsoleURL)),
					)
				}
				getHandler := func(ops ...string) http.HandlerFunc {
					return CombineHandlers(
						VerifyRequest(http.MethodGet, clusterPath),
						RespondWithPatchedJSON(http.StatusOK, template, clusterPatch(ops...)),
					)
				}
				// clusterRequests counts requests with the given method sent to the cluster
				// itself, ignoring the first skip requests.
				clusterRequests := func(method string, skip int) int {
					count := 0
					for _, req := range TestServer.ReceivedRequests()[skip:] {
						if req.Method == method && req.URL.Path == clusterPath {
							count++
						}
					}
					return count
				}
				clusterConfig := func(waitAttributes string) string {
					return fmt.Sprintf(`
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
		  }
		`, waitAttributes)
				}

				It("waits only for the ready state when wait_for_urls is omitted", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(removeAPIURL, removeConsoleURL),
					)

					Terraform.Source(clusterConfig(`wait_for_create_complete = true`))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(resource).To(MatchJQ(".attributes.api_url", ""))
					Expect(resource).To(MatchJQ(".attributes.console_url", ""))
					Expect(resource).To(MatchJQ(".attributes.wait_for_urls", nil))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(1))
				})

				It("waits only for the ready state when wait_for_urls is false", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(removeAPIURL, removeConsoleURL),
					)

					Terraform.Source(clusterConfig(`
			wait_for_create_complete = true
			wait_for_urls = false`))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(resource).To(MatchJQ(".attributes.api_url", ""))
					Expect(resource).To(MatchJQ(".attributes.wait_for_urls", false))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(1))
				})

				It("does not wait when no wait attribute is set", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
					)

					Terraform.Source(clusterConfig(``))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "installing"))
					Expect(resource).To(MatchJQ(".attributes.api_url", ""))
					Expect(clusterRequests(http.MethodGet, 0)).To(BeZero())
				})

				for _, readinessAttribute := range []string{``, `wait_for_create_complete = false`} {
					It(fmt.Sprintf("rejects wait_for_urls without wait_for_create_complete = true before creating the cluster (%q)",
						readinessAttribute), func() {
						Terraform.Source(clusterConfig(readinessAttribute + `
			wait_for_urls = true`))
						runOutput := Terraform.Apply()
						Expect(runOutput.ExitCode).ToNot(BeZero())
						runOutput.VerifyErrorContainsSubstring("wait_for_create_complete = true is")
						Expect(TestServer.ReceivedRequests()).To(BeEmpty())
						state := Terraform.State()
						if state != nil {
							resources, err := JQ(`.resources[] | select(.type == "rhcs_cluster_rosa_classic")`, state)
							Expect(err).ToNot(HaveOccurred())
							Expect(resources).To(BeEmpty())
						}
					})
				}

				It("rejects enabling wait_for_urls on an existing cluster without wait_for_create_complete", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
					)
					Terraform.Source(clusterConfig(``))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					created := len(TestServer.ReceivedRequests())

					// Only the refresh reads the cluster; the update is rejected before any change.
					TestServer.AppendHandlers(getHandler())
					Terraform.Source(clusterConfig(`wait_for_urls = true`))
					runOutput = Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("wait_for_create_complete = true is")
					Expect(clusterRequests(http.MethodGet, created)).To(Equal(1))
					Expect(clusterRequests(http.MethodPatch, created)).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.wait_for_urls", nil))
				})

				It("waits for the ready state and both URLs when both wait attributes are set", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(setState("installing"), removeAPIURL, removeConsoleURL),
						getHandler(),
					)

					Terraform.Source(clusterConfig(bothWaitAttributes))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(resource).To(MatchJQ(".attributes.api_url", apiURL))
					Expect(resource).To(MatchJQ(".attributes.console_url", consoleURL))
					Expect(resource).To(MatchJQ(".attributes.wait_for_urls", true))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(2))
				})

				It("returns without polling when the cluster already reports both URLs at the first check", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(),
					)

					Terraform.Source(clusterConfig(bothWaitAttributes))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(resource).To(MatchJQ(".attributes.api_url", apiURL))
					Expect(resource).To(MatchJQ(".attributes.console_url", consoleURL))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(1))
				})

				It("keeps waiting for a ready cluster until its console URL is reported", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(removeConsoleURL),
						getHandler(),
					)

					Terraform.Source(clusterConfig(`
			wait_for_create_complete = true
			wait_for_urls = true`))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.api_url", apiURL))
					Expect(resource).To(MatchJQ(".attributes.console_url", consoleURL))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(2))
				})

				It("fails within max_cluster_wait_timeout_in_minutes and keeps the cluster when the URLs are missing", func() {
					// A 1 minute budget does not fit the 2 minute polling interval, so the
					// wait ends after the first poll; the URLs get no separate budget.
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(removeAPIURL, removeConsoleURL),
						getHandler(removeAPIURL, removeConsoleURL),
					)

					Terraform.Source(clusterConfig(`
			wait_for_create_complete = true
			wait_for_urls = true
			max_cluster_wait_timeout_in_minutes = 1`))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Waiting for cluster creation finished with error")
					runOutput.VerifyErrorContainsSubstring("wait_for_urls")
					runOutput.VerifyErrorContainsSubstring("max_cluster_wait_timeout_in_minutes")
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(resource).To(MatchJQ(".attributes.api_url", ""))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(2))
				})

				It("fails on a terminal error state while waiting for the URLs", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(setState("error"), removeAPIURL, removeConsoleURL),
					)

					Terraform.Source(clusterConfig(bothWaitAttributes))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Cluster '123' is in state 'error' and will not become ready")
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.state", "error"))
					Expect(clusterRequests(http.MethodGet, 0)).To(Equal(1))
				})

				It("keeps the created cluster when the waiter returns no cluster", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						CombineHandlers(
							VerifyRequest(http.MethodGet, clusterPath),
							RespondWithJSON(http.StatusNotFound, `{
							  "kind": "Error",
							  "id": "404",
							  "href": "/api/clusters_mgmt/v1/errors/404",
							  "code": "CLUSTERS-MGMT-404",
							  "reason": "Cluster '123' not found"
							}`),
						),
					)

					Terraform.Source(clusterConfig(bothWaitAttributes))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Failed to get Cluster '123'")
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.state", "installing"))
				})

				It("keeps the created cluster when both wait attributes are set with a non-positive timeout", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
					)

					Terraform.Source(clusterConfig(`
			wait_for_create_complete = true
			wait_for_urls = true
			max_cluster_wait_timeout_in_minutes = 0`))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("timeout must be greater than 0 minutes")
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(clusterRequests(http.MethodGet, 0)).To(BeZero())
				})

				It("enables both wait attributes on an existing cluster in place without waiting or patching it", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
					)
					Terraform.Source(clusterConfig(``))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.api_url", ""))
					created := len(TestServer.ReceivedRequests())

					// Refresh, then the update reads the cluster instead of sending an empty PATCH.
					TestServer.AppendHandlers(
						getHandler(),
						getHandler(),
					)
					Terraform.Source(clusterConfig(bothWaitAttributes))
					runOutput = Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					runOutput.VerifyOutputContainsSubstring("0 added, 1 changed, 0 destroyed")
					resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.wait_for_urls", true))
					Expect(resource).To(MatchJQ(".attributes.api_url", apiURL))
					Expect(resource).To(MatchJQ(".attributes.console_url", consoleURL))
					Expect(clusterRequests(http.MethodGet, created)).To(Equal(2))
					Expect(clusterRequests(http.MethodPatch, created)).To(BeZero())
					Expect(clusterRequests(http.MethodDelete, created)).To(BeZero())
					for _, req := range TestServer.ReceivedRequests()[created:] {
						Expect(req.Method).ToNot(Equal(http.MethodPost))
					}
				})

				It("refreshes an existing cluster from a single read without waiting for missing URLs", func() {
					TestServer.AppendHandlers(
						versionsHandler(),
						createHandler(),
						getHandler(),
					)
					Terraform.Source(clusterConfig(bothWaitAttributes))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					created := len(TestServer.ReceivedRequests())

					// The refreshed cluster no longer reports its URLs: refresh records that
					// without waiting, guessing or keeping the previous values.
					TestServer.AppendHandlers(getHandler(removeAPIURL, removeConsoleURL))
					runOutput = Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					runOutput.VerifyOutputContainsSubstring("No changes.")
					resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.wait_for_urls", true))
					Expect(resource).To(MatchJQ(".attributes.api_url", ""))
					Expect(resource).To(MatchJQ(".attributes.console_url", ""))
					Expect(clusterRequests(http.MethodGet, created)).To(Equal(1))

					// The next refresh populates the URLs from the same single read.
					refreshed := len(TestServer.ReceivedRequests())
					TestServer.AppendHandlers(getHandler())
					runOutput = Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.api_url", apiURL))
					Expect(resource).To(MatchJQ(".attributes.console_url", consoleURL))
					Expect(clusterRequests(http.MethodGet, refreshed)).To(Equal(1))
				})
			})
		})
		It("Creates basic cluster", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.domain_prefix`, "mydomainprefix"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
			domain_prefix  = "mydomainprefix"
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
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.8.0"))
			Expect(resource).To(MatchJQ(".attributes.infra_id", "my-cluster-123"))
		})

		It("Surfaces a deprecation warning returned by CS on cluster creation", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					func(w http.ResponseWriter, r *http.Request) {
						w.Header().Set("Deprecation", "2027-01-01T00:00:00Z")
						w.Header().Set("X-OCM-Deprecation-Message",
							"To continue with OpenShift v5, create a new ROSA HCP cluster")
					},
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
			domain_prefix  = "mydomainprefix"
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
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyErrorContainsSubstring("OCM API deprecation notice")
			runOutput.VerifyErrorContainsSubstring("To continue with OpenShift v5, create a new ROSA HCP cluster")
		})

		It("Creates basic cluster returned empty az list", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": 3,
	            "compute_machine_type": {
	              "id": "r5.xlarge"
	            }
					  }
					}
					]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.8.0"))
		})

		It("Creates basic cluster with admin user - default username", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.htpasswd.users.items[0].username`, "cluster-admin"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            create_admin_user = true
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.username", "cluster-admin"))
			Expect(strings.Contains(fmt.Sprintf("%v", resource), "password")).Should(BeTrue())
		})

		It("Creates basic cluster with admin user - customized username/password", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.htpasswd.users.items[0].username`, "test-admin"),
					VerifyJQ(`.htpasswd.users.items[0].hashed_password`, "hash(1234AbB2341234)"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            admin_credentials = {
                username = "test-admin"
                password = "1234AbB2341234"
            }
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.username", "test-admin"))
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.password", "1234AbB2341234"))
		})

		It("Creates basic cluster with empty admincredentials and update the clustrer w/o updates on it", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.htpasswd.users.items[0].username`, "cluster-admin"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            admin_credentials = {}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.username", "cluster-admin"))
			Expect(strings.Contains(fmt.Sprintf("%v", resource), "password")).Should(BeTrue())

			// Prepare server for update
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
					"path": "/properties",
					"value": {
						"rosa_tf_commit":"`+build.Commit+`",
						"rosa_tf_version":"`+build.Version+`"
					}
					}]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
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
					"path": "/properties",
					"value": {
						"rosa_tf_commit":"`+build.Commit+`",
						"rosa_tf_version":"`+build.Version+`"
					}
					}]`),
				),
				// GET after cluster PATCH (authoritative state)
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
					"path": "/properties",
					"value": {
						"rosa_tf_commit":"`+build.Commit+`",
						"rosa_tf_version":"`+build.Version+`"
					}
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_classic" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				admin_credentials = {}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						master_role_arn = "",
						worker_role_arn = "",
					}
				}
			  }
		`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Should fail to update create_admin_user if no admin user created in cluster creation", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(strings.Contains(fmt.Sprintf("%v", resource), "username")).Should(BeFalse())
			Expect(strings.Contains(fmt.Sprintf("%v", resource), "password")).Should(BeFalse())

			// Prepare server for update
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
                      "path": "/properties",
                      "value": {
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`"
                      }
                    }]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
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
                      "path": "/properties",
                      "value": {
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`"
                      }
                    }]`),
				),
				// GET after cluster PATCH (authoritative state)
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
                      "path": "/properties",
                      "value": {
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`"
                      }
                    }]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
				# >>>> inject create_admin_user
				create_admin_user = true
			  }
		`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("Creates basic cluster - and reconcile on a 404", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.8.0"))
			Expect(resource).To(MatchJQ(".attributes.id", "123")) // cluster has id 123

			// Prepare the server for reconcile
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusNotFound, "{}"),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
                    {
                      "op": "replace",
                      "path": "/id",
                      "value": "1234"
                    },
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
		  }
		`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.8.0"))
			Expect(resource).To(MatchJQ(".attributes.id", "1234")) // reconciled cluster has id of 1234
		})

		It("Creates basic cluster with custom worker disk size", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					VerifyJQ(`.nodes.compute_root_volume.aws.size`, 400.0),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							"compute": 3,
							"availability_zones": ["az"],
							"compute_machine_type": {
								"id": "r5.xlarge"
							},
							"compute_root_volume": {
								"aws": {
									"size": 400
								}
							}
						  }
						}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
				worker_disk_size = 400
				version = "4.14.0"
			  }
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.8.0"))
			Expect(resource).To(MatchJQ(".attributes.worker_disk_size", 400.0))
		})

		It("Fails to create cluster with invalid custom disk size", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
			)

			// Run the apply command:
			Terraform.Source(`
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
				worker_disk_size = 20
				version = "4.14.0"
			  }
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Invalid root disk size")
		})

		Context("Autoscaling conflict tests", func() {
			It("Fails when autoscaling is enabled but replicas is also set", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
				)

				Terraform.Source(`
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
				autoscaling_enabled = true
				min_replicas        = 2
				max_replicas        = 6
				replicas            = 3
			  }
			`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("autoscaling is enabled")
				runOutput.VerifyErrorContainsSubstring("replicas should not be configured")
			})

			It("Fails when autoscaling is disabled but min/max replicas are set", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
				)

				Terraform.Source(`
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
				replicas     = 3
				min_replicas = 2
				max_replicas = 6
			  }
			`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Autoscaling must be enabled")
			})

			It("Fails when min_replicas is greater than max_replicas", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
				)

				Terraform.Source(`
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
				autoscaling_enabled = true
				min_replicas        = 6
				max_replicas        = 3
			  }
			`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("greater or equal to min-replicas")
			})
		})

		It("Creates basic cluster with properties", func() {
			prop_key := "my_prop_key"
			prop_val := "my_prop_val"
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					VerifyJQ(`.properties.`+prop_key, prop_val),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "`+prop_key+`": "`+prop_val+`"
                      }
                    }]`),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				%s = "%s"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`, prop_key, prop_val))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates basic cluster with properties and update them", func() {
			prop_key := "my_prop_key"
			prop_val := "my_prop_val"
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					VerifyJQ(`.properties.`+prop_key, prop_val),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`",
                        "`+prop_key+`": "`+prop_val+`"
                      }
                    }]`),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				%s = "%s"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`, prop_key, prop_val))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.`+prop_key, prop_val))
			Expect(resource).To(MatchJQ(`.attributes.properties.`+prop_key, prop_val))

			// Prepare server for update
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`",
                        "`+prop_key+`": "`+prop_val+`"
                      }
                    }]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					VerifyJQ(`.properties.`+prop_key, prop_val+"_1"),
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`",
                        "`+prop_key+`": "`+prop_val+`_1"
                      }
                    }]`),
				),
				// GET after cluster PATCH (authoritative state)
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`",
                        "`+prop_key+`": "`+prop_val+`_1"
                      }
                    }]`),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				%s = "%s"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`, prop_key, prop_val+"_1"))
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.`+prop_key, prop_val+"_1"))
			Expect(resource).To(MatchJQ(`.attributes.properties.`+prop_key, prop_val+"_1"))
		})

		It("Creates basic cluster with properties and delete them", func() {
			prop_key := "my_prop_key"
			prop_val := "my_prop_val"
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					VerifyJQ(`.properties.`+prop_key, prop_val),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`",
                        "`+prop_key+`": "`+prop_val+`"
                      }
                    }]`),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				%s = "%s"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`, prop_key, prop_val))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.`+prop_key, prop_val))
			Expect(resource).To(MatchJQ(`.attributes.properties.`+prop_key, prop_val))
			Expect(resource).To(MatchJQ(`.attributes.properties| keys | length`, 2))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties| keys | length`, 4))

			// Prepare server for update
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`",
                        "`+prop_key+`": "`+prop_val+`"
                      }
                    }]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					VerifyJQ(`.properties.`+prop_key, nil),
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`"
                      }
                    }]`),
				),
				// GET after cluster PATCH (authoritative state)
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
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"`+build.Commit+`",
                        "rosa_tf_version":"`+build.Version+`"
                      }
                    }]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.properties | keys | length`, 1))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties | keys | length`, 3))
		})

		It("Should fail cluster creation when trying to override reserved properties", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.rosa_tf_version`, build.Version),
					VerifyJQ(`.properties.rosa_tf_commit`, build.Commit),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
				),
			)
			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
   				rosa_tf_version = "bob"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can not override reserved properties keys. rosa_tf_version is a reserved property key")
		})

		It("Should fail cluster creation when cluster name length is more than 54", func() {
			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster-234567-foobarfoobar-foobar-fooobaaar-fooo-baaaar"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			properties = {
				rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
   				cluster_name = "too_long"
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute name string length must be at most 54, got: 59")
		})

		Context("Test destroy cluster", func() {
			BeforeEach(func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
						VerifyJQ(`.aws.sts.instance_iam_roles.master_role_arn`, ""),
						VerifyJQ(`.aws.sts.instance_iam_roles.worker_role_arn`, ""),
						VerifyJQ(`.aws.sts.operator_role_prefix`, "test"),
						VerifyJQ(`.aws.sts.role_arn`, ""),
						VerifyJQ(`.aws.sts.support_role_arn`, ""),
						VerifyJQ(`.aws.account_id`, "123456789012"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusOK, templateReadyState),
					),
					CombineHandlers(
						VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusOK, templateReadyState),
					),
				)
			})

			It("Disable waiting in destroy resource", func() {
				Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					disable_waiting_in_destroy = true
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())

			})

			It("Wait in destroy resource but use the default timeout", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusNotFound, template),
					),
				)
				Terraform.Source(`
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
				  }
			`)

				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Wait in destroy resource and set timeout to a negative value", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusNotFound, template),
					),
				)
				Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					destroy_timeout = -1
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Wait in destroy resource and set timeout to a positive value", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusNotFound, template),
					),
				)
				Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					destroy_timeout = 10
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Fails destroy when timeout expires and cluster still exists", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusOK, templateReadyState),
					),
				)
				Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					destroy_timeout = 1
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput = Terraform.Destroy()
				Expect(runOutput.ExitCode).NotTo(BeZero())
			})
		})

		It("Disable workload monitor and update it", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.disable_user_workload_monitoring`, true),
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
					  "path": "/",
					  "value": {
						  "disable_user_workload_monitoring" : true
					  }
					}]`),
				),
			)
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			// it should return a warning so exit code will be "0":
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// apply for update the workload monitor to be enabled
			// Prepare the server:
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
					  "path": "/",
					  "value": {
						  "disable_user_workload_monitoring" : "true"
					  }
					},
					{
					  "op": "add",
					  "path": "/nodes",
					  "value": {
						"compute": 3,
                        "availability_zones": ["us-west-1a"],
						"compute_machine_type": {
							"id": "r5.xlarge"
						}
					  }
					}]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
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
					  "path": "/",
					  "value": {
						  "disable_user_workload_monitoring" : "false"
					  }
					}]`),
				),
				// GET after cluster PATCH (authoritative state)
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
					  "path": "/",
					  "value": {
						  "disable_user_workload_monitoring" : "false"
					  }
					}]`),
				),
			)

			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					disable_workload_monitoring = false
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.disable_workload_monitoring`, false))

		})

		Context("Test Proxy", func() {
			It("Creates cluster with http proxy and update it", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
						VerifyJQ(`.proxy.http_proxy`, "http://proxy.com"),
						VerifyJQ(`.proxy.https_proxy`, "https://proxy.com"),
						VerifyJQ(`.additional_trust_bundle`, "123"),
						RespondWithPatchedJSON(http.StatusOK, templateWithTrustBundle, `[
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
					  "path": "/proxy",
					  "value": {
						  "http_proxy" : "http://proxy.com",
						  "https_proxy" : "https://proxy.com"
					  }
					}]`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			proxy = {
				http_proxy = "http://proxy.com",
				https_proxy = "https://proxy.com",
				additional_trust_bundle = "123",
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)

				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// apply for update the proxy's attributes
				// Prepare the server:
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
					  "path": "/proxy",
					  "value": {
						  "http_proxy" : "http://proxy.com",
						  "https_proxy" : "https://proxy.com"
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {
						  "additional_trust_bundle" : "REDUCTED"
					  }
					}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
						VerifyJQ(`.proxy.https_proxy`, "https://proxy2.com"),
						VerifyJQ(`.proxy.no_proxy`, "test"),
						VerifyJQ(`.additional_trust_bundle`, "123"),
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
					  "path": "/proxy",
					  "value": {
						  "https_proxy" : "https://proxy2.com",
						  "no_proxy" : "test"
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {
						  "additional_trust_bundle" : "REDUCTED"
					  }
					}]`),
					),
					// GET after cluster PATCH (authoritative state)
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
					  "path": "/proxy",
					  "value": {
						  "https_proxy" : "https://proxy2.com",
						  "no_proxy" : "test"
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {
						  "additional_trust_bundle" : "REDUCTED"
					  }
					}]`),
					),
				)

				// update the attribute "proxy"
				Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			proxy = {
				https_proxy = "https://proxy2.com",
				no_proxy = "test"
				additional_trust_bundle = "123",
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
				Expect(resource).To(MatchJQ(`.attributes.proxy.https_proxy`, "https://proxy2.com"))
				Expect(resource).To(MatchJQ(`.attributes.proxy.no_proxy`, "test"))
				Expect(resource).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, "123"))
			})

			It("Creates cluster without http proxy and update trust bundle - should successes", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage1),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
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
					}]`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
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
		  }
		`)

				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// apply for update the proxy's attributes
				// Prepare the server:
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
					}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
						VerifyJQ(`.additional_trust_bundle`, "123"),
						RespondWithPatchedJSON(http.StatusCreated, templateWithTrustBundle, `[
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
					}]`),
					),
					// GET after cluster PATCH (authoritative state)
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithPatchedJSON(http.StatusCreated, templateWithTrustBundle, `[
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
					}]`),
					),
				)
				// update the attribute "proxy"
				Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			proxy = {
				additional_trust_bundle = "123",
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
		})
		It("Creates cluster with default_mp_labels", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.nodes.compute_labels.label_key1`, "label_value1"),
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
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
                        "compute_labels": {
                            "label_key1": "label_value1"
                        },
						"availability_zones": [
      						"us-west-1a"
    					],
						"compute_machine_type": {
						   "id": "r5.xlarge"
	    				}
					  }
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
            default_mp_labels = {
                label_key1 = "label_value1"
            }
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.default_mp_labels.label_key1`, "label_value1"))
		})

		It("Accepts to reset proxy values", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.additional_trust_bundle`, "123"),
					RespondWithPatchedJSON(http.StatusOK, templateWithTrustBundle, `[
					{
						"op": "add",
						"path": "/aws",
						"value": {
							"ec2_metadata_http_tokens": "optional",
							"sts": {
								"oidc_endpoint_url": "https://127.0.0.1",
								"thumbprint": "111111",
								"role_arn": "",
								"support_role_arn": "",
								"instance_iam_roles": {
									"master_role_arn": "",
									"worker_role_arn": ""
								},
								"operator_role_prefix": "test"
							}
						}
					}
				]`),
				),
			)

			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			proxy = {
				additional_trust_bundle = "123",
			}
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, templateWithTrustBundle, `[
				{
				  "op": "add",
				  "path": "/aws",
				  "value": {
					  "ec2_metadata_http_tokens": "required",
					  "sts" : {
						  "oidc_endpoint_url": "https://127.0.0.1",
						  "thumbprint": "111111",
						  "role_arn": "",
						  "support_role_arn": "",
						  "instance_iam_roles" : {
							"worker_role_arn" : ""
						  },
						  "operator_role_prefix" : "test"
					  }
				  }
				}]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
				{
				  "op": "add",
				  "path": "/aws",
				  "value": {
					  "ec2_metadata_http_tokens": "required",
					  "sts" : {
						  "oidc_endpoint_url": "https://127.0.0.1",
						  "thumbprint": "111111",
						  "role_arn": "",
						  "support_role_arn": "",
						  "instance_iam_roles" : {
							"worker_role_arn" : ""
						  },
						  "operator_role_prefix" : "test"
					  }
				  }
				}]`),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
				{
				  "op": "add",
				  "path": "/aws",
				  "value": {
					  "ec2_metadata_http_tokens": "required",
					  "sts" : {
						  "oidc_endpoint_url": "https://127.0.0.1",
						  "thumbprint": "111111",
						  "role_arn": "",
						  "support_role_arn": "",
						  "instance_iam_roles" : {
							"worker_role_arn" : ""
						  },
						  "operator_role_prefix" : "test"
					  }
				  }
				}]`),
				),
			)

			Terraform.Source(`
			 resource "rhcs_cluster_rosa_classic" "my_cluster" {
			   name           = "my-cluster"
			   cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				proxy = {
					additional_trust_bundle = ""
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						master_role_arn = "",
						worker_role_arn = "",
					}
				}
			 }
			`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

		})
		It("Creates private cluster with aws subnet ids without private link", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.subnet_ids.[0]`, "id1"),
					VerifyJQ(`.aws.private_link`, false),
					VerifyJQ(`.nodes.availability_zones.[0]`, "us-west-1a"),
					VerifyJQ(`.api.listening`, "internal"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "private_link": false,
						  "subnet_ids": ["id1", "id2", "id3"],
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
					  "path": "/api",
					  "value": {
					  	"listening": "internal"
					  }
					},
					{
						"op": "add",
						"path": "/availability_zones",
						"value": ["us-west-1a"]
					},
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						"availability_zones": [
      						"us-west-1a"
    					],
						"compute_machine_type": {
						   "id": "r5.xlarge"
	    				}
					  }
					}
					]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			availability_zones = ["us-west-1a"]
			aws_private_link = false
			private = true
			aws_subnet_ids = [
				"id1", "id2", "id3"
			]
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})
		It("Creates private cluster with aws subnet ids & private link", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.subnet_ids.[0]`, "id1"),
					VerifyJQ(`.aws.private_link`, true),
					VerifyJQ(`.nodes.availability_zones.[0]`, "us-west-1a"),
					VerifyJQ(`.api.listening`, "internal"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "private_link": true,
						  "subnet_ids": ["id1", "id2", "id3"],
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
					  "path": "/api",
					  "value": {
					  	"listening": "internal"
					  }
					},
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						"availability_zones": [
      						"us-west-1a"
    					],
						"compute_machine_type": {
						   "id": "r5.xlarge"
	    				}
					  }
					}
					]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			availability_zones = ["us-west-1a"]
			private = true
			aws_private_link = true
			aws_subnet_ids = [
				"id1", "id2", "id3"
			]
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates cluster when private link is false", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.private_link`, false),
					VerifyJQ(`.api.listening`, "external"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "private_link": false,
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			aws_private_link = false
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates cluster with shared VPC", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.dns.base_domain`, "mydomain.openshift.dev"),
					VerifyJQ(`.aws.subnet_ids.[0]`, "id1"),
					VerifyJQ(`.aws.private_hosted_zone_id`, "1234"),
					VerifyJQ(`.aws.private_hosted_zone_role_arn`, "arn:aws:iam::111111111111:role/test-shared-vpc"),
					VerifyJQ(`.nodes.availability_zones.[0]`, "us-west-1a"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "subnet_ids": ["id1", "id2", "id3"],
						  "ec2_metadata_http_tokens": "optional",
                          "private_hosted_zone_id": "1234",
                          "private_hosted_zone_role_arn": "arn:aws:iam::111111111111:role/test-shared-vpc",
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
						"path": "/dns",
                        "value": {"base_domain": "mydomain.openshift.dev"}
					},
					{
						"op": "add",
						"path": "/availability_zones",
						"value": ["us-west-1a"]
					},
					{
					  "op": "add",
					  "path": "/nodes",
					  "value": {
						"compute": 3,
            "availability_zones": ["us-west-1a"],
						"compute_machine_type": {
							"id": "r5.xlarge"
						}
					  }
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			availability_zones = ["us-west-1a"]
			aws_subnet_ids = [
				"id1", "id2", "id3"
			]
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
            private_hosted_zone = {
                id = "1234"
                role_arn = "arn:aws:iam::111111111111:role/test-shared-vpc"
            }
            base_dns_domain = "mydomain.openshift.dev"
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates rosa sts cluster with autoscaling", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.sts.role_arn`, ""),
					VerifyJQ(`.aws.sts.support_role_arn`, ""),
					VerifyJQ(`.aws.sts.instance_iam_roles.master_role_arn`, ""),
					VerifyJQ(`.aws.sts.instance_iam_roles.worker_role_arn`, ""),
					VerifyJQ(`.aws.sts.operator_role_prefix`, "terraform-operator"),
					VerifyJQ(`.nodes.autoscale_compute.kind`, "MachinePoolAutoscaling"),
					VerifyJQ(`.nodes.autoscale_compute.max_replicas`, float64(4)),
					VerifyJQ(`.nodes.autoscale_compute.min_replicas`, float64(2)),
					VerifyJQ(`.nodes.compute_labels.label_key1`, "label_value1"),
					VerifyJQ(`.nodes.compute_labels.label_key2`, "label_value2"),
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
							  "operator_role_prefix" : "terraform-operator"
						  }
					  }
					},
					{
					  "op": "add",
					  "path": "/nodes",
					  "value": {
						"autoscale_compute": {
							"min_replicas": 2,
							"max_replicas": 4
						},
						"compute_machine_type": {
							"id": "r5.xlarge"
						},
						"compute_labels": {
							"label_key1": "label_value1",
				    		"label_key2": "label_value2"
						},
						"availability_zones": [
							"az"
						]
					  }
					}
				  ]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		resource "rhcs_cluster_rosa_classic" "my_cluster" {
			name           = "my-cluster"
			cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			autoscaling_enabled = "true"
			min_replicas = "2"
			max_replicas = "4"
			default_mp_labels = {
				"label_key1" = "label_value1",
				"label_key2" = "label_value2"
			}
			sts = {
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
				  master_role_arn = "",
				  worker_role_arn = ""
				},
				"operator_role_prefix" : "terraform-operator"
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.autoscaling_enabled`, true))
			Expect(resource).To(MatchJQ(`.attributes.min_replicas`, 2.0))
			Expect(resource).To(MatchJQ(`.attributes.max_replicas`, 4.0))
		})

		It("Creates rosa sts cluster with OIDC Configuration ID", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.sts.role_arn`, ""),
					VerifyJQ(`.aws.sts.support_role_arn`, ""),
					VerifyJQ(`.aws.sts.instance_iam_roles.master_role_arn`, ""),
					VerifyJQ(`.aws.sts.instance_iam_roles.worker_role_arn`, ""),
					VerifyJQ(`.aws.sts.operator_role_prefix`, "terraform-operator"),
					VerifyJQ(`.aws.sts.oidc_config.id`, "aaa"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "optional",
						  "sts" : {
							  "oidc_endpoint_url": "https://127.0.0.1",
							  "oidc_config": {
								"id": "aaa",
								"secret_arn": "aaa",
								"issuer_url": "https://127.0.0.1",
								"reusable": true,
								"managed": false
							  },
							  "thumbprint": "111111",
							  "role_arn": "",
							  "support_role_arn": "",
							  "instance_iam_roles" : {
								"master_role_arn" : "",
								"worker_role_arn" : ""
							  },
							  "operator_role_prefix" : "terraform-operator"
						  }
					  }
					}]`),
				),
			)
			// Run the apply command:
			Terraform.Source(`
		resource "rhcs_cluster_rosa_classic" "my_cluster" {
			name           = "my-cluster"
			cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			sts = {
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
				  master_role_arn = "",
				  worker_role_arn = ""
				},
				"operator_role_prefix" : "terraform-operator",
				"oidc_config_id" = "aaa"
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Fails to create cluster with 'openshift-v' prefix in version", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "optional",
						  "sts" : {
							  "oidc_endpoint_url": "https://127.0.0.1",
							  "thumbprint": "111111",
							  "role_arn": "arn:aws:iam::765374464689:role/terr-account-Installer-Role",
							  "support_role_arn": "",
							  "instance_iam_roles" : {
								"master_role_arn" : "",
								"worker_role_arn" : ""
							  },
							  "operator_role_prefix" : "test"
						  }
					  }
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			version = "openshift-v4.14.0"
			sts = {
				operator_role_prefix = "test"
				role_arn = "arn:aws:iam::765374464689:role/terr-account-Installer-Role",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			// expect to get an error
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(`Openshift version must be provided without the "openshift-v" prefix`)
		})

		It("Create cluster with http token", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.aws.ec2_metadata_http_tokens`, "required"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
                          "ec2_metadata_http_tokens" : "required",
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			ec2_metadata_http_tokens = "required"
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Fails to create cluster with http tokens and not supported version", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.aws.ec2_metadata_http_tokens`, "required"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
                          "ec2_metadata_http_tokens" : "required",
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			ec2_metadata_http_tokens = "required"
			version = "4.10.1"
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			// expect to get an error
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(`Can't build cluster with name 'my-cluster': version '4.10.1' is not supported with ec2_metadata_http_tokens, minimum supported version is 4.11.0`)
		})

		It("Fails to create cluster with http tokens with not supported value", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.aws.http_tokens_state`, "bad_string"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
                          "ec2_metadata_http_tokens" : "bad_string",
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
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			ec2_metadata_http_tokens = "bad_string"
			version = "4.12"
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			// expect to get an error
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Expected a valid param. Options are [optional required]. Got bad_string.")
		})

		It("Creates cluster with aws additional compute security group ids", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.subnet_ids.[0]`, "id1"),
					VerifyJQ(`.aws.private_link`, false),
					VerifyJQ(`.nodes.availability_zones.[0]`, "us-west-1a"),
					VerifyJQ(`.api.listening`, "internal"),
					VerifyJQ(`.aws.additional_compute_security_group_ids.[0]`, "id1"),
					VerifyJQ(`.aws.additional_infra_security_group_ids.[0]`, "id2"),
					VerifyJQ(`.aws.additional_control_plane_security_group_ids.[0]`, "id3"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "private_link": false,
						  "subnet_ids": ["id1", "id2", "id3"],
						  "additional_compute_security_group_ids": ["id1"],
						  "additional_infra_security_group_ids": ["id2"],
						  "additional_control_plane_security_group_ids": ["id3"],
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
					  "path": "/api",
					  "value": {
					  	"listening": "internal"
					  }
					},
					{
						"op": "add",
						"path": "/availability_zones",
						"value": ["us-west-1a"]
					},
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						"availability_zones": [
      						"us-west-1a"
    					],
						"compute_machine_type": {
						   "id": "r5.xlarge"
	    				}
					  }
					}
					]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
		  resource "rhcs_cluster_rosa_classic" "my_cluster" {
		    name           = "my-cluster"
		    cloud_region   = "us-west-1"
			aws_account_id = "123456789012"
			availability_zones = ["us-west-1a"]
			aws_private_link = false
			private = true
			aws_subnet_ids = [
				"id1", "id2", "id3"
			]
			aws_additional_compute_security_group_ids = [
				"id1"
			]
			aws_additional_infra_security_group_ids = [
				"id2"
			]
			aws_additional_control_plane_security_group_ids = [
				"id3"
			]
			sts = {
				operator_role_prefix = "test"
				role_arn = "",
				support_role_arn = "",
				instance_iam_roles = {
					master_role_arn = "",
					worker_role_arn = "",
				}
			}
		  }
		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			// Verify initial cluster version
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.aws_additional_compute_security_group_ids.[0]", "id1"))
			Expect(resource).To(MatchJQ(".attributes.aws_additional_infra_security_group_ids.[0]", "id2"))
			Expect(resource).To(MatchJQ(".attributes.aws_additional_control_plane_security_group_ids.[0]", "id3"))
		})
	})
	Context("rhcs_cluster_rosa_classic - update attributes", func() {
		BeforeEach(func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.disable_user_workload_monitoring`, true),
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
					  "path": "/",
					  "value": {
						  "external_id" : "123"
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {
						  "disable_user_workload_monitoring" : true
					  }
					},
					{
					  "op": "add",
					  "path": "/nodes",
					  "value": {
						"compute": 3,
                        "availability_zones": ["us-west-1a"],
						"compute_machine_type": {
							"id": "r5.xlarge"
						}
					  }
					}]`),
				),
			)
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					admin_credentials = {
						username = "cluster_admin"
						password = "1234AbB2341234"
					}
					replicas = "3"
					compute_machine_type = "r5.xlarge"
					tags = {
						"k1" = "v1"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			// it should return a warning so exit code will be "0":
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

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
					  "path": "/",
					  "value": {
						  "disable_user_workload_monitoring" : "true"
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {
						  "external_id" : "123"
					  }
					},
					{
					  "op": "add",
					  "path": "/nodes",
					  "value": {
						"compute": 3,
                        "availability_zones": ["us-west-1a"],
						"compute_machine_type": {
							"id": "r5.xlarge"
						}
					  }
					}]`),
				),
			)
		})
		It("update admin_credentials, tags, availability_zones and name, and fail", func() {
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					# >>>> update cluster name from "my-cluster" to "my-luster"
					name           = "my-luster"

					replicas = "3"
					compute_machine_type = "r5.xlarge"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					disable_workload_monitoring = false

					# >>>> update username
					admin_credentials = {
						username = "cluter_admin"
						password = "1234AbB2341234"
					}
					#external_id           = ""

					# >>>> change the availability zone from "us-west-1a" to "us-west-1b" :
					availability_zones = ["us-west-1b"]

					# >>>> remove tags:
					#tags = {
					#	"k1" = "v1"
					#}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute admin_credentials, cannot be changed")
		})
		It("update default machine-pool's attributes: autoscaling_enabled", func() {
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					replicas = "3"
					compute_machine_type = "r5.xlarge"

					# >>>> change autoscaling_enabled from null to true
					autoscaling_enabled = true
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					admin_credentials = {
						username = "cluster_admin"
						password = "1234AbB2341234"
					}
					tags = {
						"k1" = "v1"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute autoscaling_enabled, cannot be changed from <null> to true")
		})
		It("update default machine-pool's attributes: replicas", func() {
			// Change replicas from 3→4: succeeds with warning, state=4; no nodes PATCH.
			clusterGet := CombineHandlers(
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
				  "path": "/",
				  "value": {
					  "disable_user_workload_monitoring" : true
				  }
				},
				{
				  "op": "add",
				  "path": "/",
				  "value": {
					  "external_id" : "123"
				  }
				},
				{
				  "op": "add",
				  "path": "/nodes",
				  "value": {
					"compute": 3,
					"availability_zones": ["us-west-1a"],
					"compute_machine_type": {
						"id": "r5.xlarge"
					}
				  }
				}]`),
			)
			TestServer.AppendHandlers(
				clusterGet, // refresh Read
				clusterGet, // Update GET (no cluster PATCH)
			)
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					replicas = "4"
					compute_machine_type = "r5.xlarge"
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					admin_credentials = {
						username = "cluster_admin"
						password = "1234AbB2341234"
					}
					tags = {
						"k1" = "v1"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", float64(4)))
		})
		It("syncs replicas config change with warning without OCM nodes PATCH", func() {
			// Change replicas 3→6: succeeds with warning, state=6; no nodes PATCH.
			clusterGet := CombineHandlers(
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
				  "path": "/",
				  "value": {
					  "disable_user_workload_monitoring" : true
				  }
				},
				{
				  "op": "add",
				  "path": "/",
				  "value": {
					  "external_id" : "123"
				  }
				},
				{
				  "op": "add",
				  "path": "/nodes",
				  "value": {
					"compute": 3,
					"availability_zones": ["us-west-1a"],
					"compute_machine_type": {
						"id": "r5.xlarge"
					}
				  }
				}]`),
			)
			TestServer.AppendHandlers(
				clusterGet, // refresh Read
				clusterGet, // Update GET (no cluster PATCH)
			)
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					replicas = "6"
					compute_machine_type = "r5.xlarge"
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					admin_credentials = {
						username = "cluster_admin"
						password = "1234AbB2341234"
					}
					tags = {
						"k1" = "v1"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", float64(6)))
		})
		It("update default machine-pool's attributes: default_mp_labels", func() {
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"

					# >>>> change default machine pool labels
					default_mp_labels = {
						"label_key1" = "label_value1",
						"label_key2" = "label_value2"
					}

					replicas = "3"
					compute_machine_type = "r5.xlarge"
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					admin_credentials = {
						username = "cluster_admin"
						password = "1234AbB2341234"
					}
					tags = {
						"k1" = "v1"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute default_mp_labels, cannot be changed")
		})
		It("update default machine-pool's attributes: worker_disk_size", func() {
			Terraform.Source(`
				  resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"

					# >>>> change worker_disk_size
					worker_disk_size = "2"
					replicas = "3"
					compute_machine_type = "r5.xlarge"
					aws_account_id = "123456789012"
					disable_workload_monitoring = true
					admin_credentials = {
						username = "cluster_admin"
						password = "1234AbB2341234"
					}
					tags = {
						"k1" = "v1"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				  }
			`)

			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute worker_disk_size, cannot be changed")
		})
	})

	Context("rhcs_cluster_rosa_classic - create-only replicas", func() {
		const cluster123Route = "/api/clusters_mgmt/v1/clusters/123"

		// createCluster creates a cluster with the given source and POST response.
		// It appends version list + POST handlers and calls Apply.
		createCluster := func(source string, postPatch string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, postPatch),
				),
			)
			Terraform.Source(source)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
		}

		// clusterGetHandler returns a GET handler for cluster 123 with the given
		// compute count in nodes.
		clusterGetHandler := func(compute int) http.HandlerFunc {
			return CombineHandlers(
				VerifyRequest(http.MethodGet, cluster123Route),
				RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": %d,
						  "availability_zones": ["us-west-1a"],
						  "compute_machine_type": {"id": "r5.xlarge"}
					  }
					}]`, compute)),
			)
		}

		// replicasReconcileHandlers covers refresh + Update for create-only replicas
		// changes. When only replicas changes, clusterBuilder stays empty (properties
		// are Unknown in plan so nothing is patched), so Update refreshes via GET.
		replicasReconcileHandlers := func(compute int) []http.HandlerFunc {
			return []http.HandlerFunc{
				clusterGetHandler(compute), // refresh Read
				clusterGetHandler(compute), // Update GET (no cluster PATCH)
			}
		}

		// replicasOmitHandlers covers omit→null applies. Omitting replicas can either
		// skip the cluster PATCH (GET-only refresh) or PATCH properties when they become
		// Unknown; accept either path so the test is not order/method flaky.
		replicasOmitHandlers := func(compute int) []http.HandlerFunc {
			clusterBody := CombineHandlers(
				RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": %d,
						  "availability_zones": ["us-west-1a"],
						  "compute_machine_type": {"id": "r5.xlarge"}
					  }
					}]`, compute)),
			)
			return []http.HandlerFunc{
				clusterGetHandler(compute), // refresh Read
				func(w http.ResponseWriter, r *http.Request) {
					Expect(r.URL.Path).To(Equal(cluster123Route))
					Expect(r.Method).To(Or(Equal(http.MethodGet), Equal(http.MethodPatch)))
					clusterBody.ServeHTTP(w, r)
				},
				clusterGetHandler(compute), // GET after optional PATCH / second Update GET
			}
		}

		// createPatch15 is a standard POST response patch that returns compute=15.
		const createPatch15 = `[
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
			  "op": "replace",
			  "path": "/nodes",
			  "value": {
				  "compute": 15,
				  "availability_zones": ["us-west-1a"],
				  "compute_machine_type": {"id": "r5.xlarge"}
			  }
			}]`

		// createPatch3 is a standard POST response patch that returns compute=3.
		const createPatch3 = `[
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
			  "op": "replace",
			  "path": "/nodes",
			  "value": {
				  "compute": 3,
				  "availability_zones": ["us-west-1a"],
				  "compute_machine_type": {"id": "r5.xlarge"}
			  }
			}]`

		const sourceNoReplicas = `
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
			}
		`

		sourceWithReplicas := func(n int) string {
			return fmt.Sprintf(`
				resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					replicas       = %d
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				}
			`, n)
		}

		It("Omit on create leaves replicas null", func() {
			createCluster(sourceNoReplicas, createPatch15)
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", nil))
		})

		It("Keeps matching replicas when compute grows", func() {
			createCluster(sourceWithReplicas(3), createPatch3)
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))

			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read
			)
			Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))
		})

		It("Omitting replicas nulls prior state", func() {
			createCluster(sourceWithReplicas(15), createPatch15)
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(15)))

			TestServer.AppendHandlers(replicasOmitHandlers(15)...)
			Terraform.Source(sourceNoReplicas)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", nil))
		})

		It("Syncs mismatch with warning (inflation-style)", func() {
			createCluster(sourceWithReplicas(15), createPatch15)

			TestServer.AppendHandlers(replicasReconcileHandlers(15)...)
			Terraform.Source(sourceWithReplicas(3))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(3)))
		})

		It("Syncs with mutable attribute", func() {
			createCluster(sourceWithReplicas(15), createPatch15)

			clusterGetWithMonitoring := CombineHandlers(
				VerifyRequest(http.MethodGet, cluster123Route),
				RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": 15,
						  "availability_zones": ["us-west-1a"],
						  "compute_machine_type": {"id": "r5.xlarge"}
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {"disable_user_workload_monitoring": true}
					}]`),
			)
			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.disable_user_workload_monitoring`, true),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": 15,
						  "availability_zones": ["us-west-1a"],
						  "compute_machine_type": {"id": "r5.xlarge"}
					  }
					},
					{
					  "op": "add",
					  "path": "/",
					  "value": {"disable_user_workload_monitoring": true}
					}]`),
				),
				clusterGetWithMonitoring, // GET after PATCH
			)
			Terraform.Source(fmt.Sprintf(`
				resource "rhcs_cluster_rosa_classic" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					replicas       = 3
					disable_workload_monitoring = true
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							master_role_arn = "",
							worker_role_arn = "",
						}
					}
				}
			`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))
			Expect(resource).To(MatchJQ(".attributes.disable_workload_monitoring", true))
		})

		It("Keeps when config matches inflated state", func() {
			createCluster(sourceWithReplicas(15), createPatch15)

			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read
			)
			Terraform.Source(sourceWithReplicas(15))
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(15)))
		})

		It("state > compute: config differs syncs with warning", func() {
			createCluster(sourceWithReplicas(15), createPatch15)

			TestServer.AppendHandlers(replicasReconcileHandlers(6)...)
			Terraform.Source(sourceWithReplicas(6))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(6)))
		})

		It("state < compute: matching config keeps", func() {
			createCluster(sourceWithReplicas(3), createPatch3)

			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read (compute grew)
			)
			Terraform.Source(sourceWithReplicas(3))
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(3)))
		})

		It("state < compute: config differs syncs with warning", func() {
			createCluster(sourceWithReplicas(3), createPatch3)

			TestServer.AppendHandlers(replicasReconcileHandlers(15)...)
			Terraform.Source(sourceWithReplicas(6))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(6)))
		})

		It("refresh-only keeps known replicas", func() {
			createCluster(sourceWithReplicas(15), createPatch15)

			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read
			)
			Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", float64(15)))
		})

		It("refresh-only keeps null", func() {
			createCluster(sourceNoReplicas, createPatch15)
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", nil))

			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read
			)
			Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).
				To(MatchJQ(".attributes.replicas", nil))
		})

		It("Fails when GET after state-only sync fails", func() {
			createCluster(sourceWithReplicas(15), createPatch15)

			TestServer.AppendHandlers(
				clusterGetHandler(15), // refresh Read
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusBadRequest, `{"kind":"Error","id":"400","href":"/api/clusters_mgmt/v1/errors/400","code":"CLUSTERS-MGMT-400","reason":"refresh failed"}`),
				),
			)
			Terraform.Source(sourceWithReplicas(3))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't refresh cluster")
		})
	})

	Context("Delete Protection", func() {
		const cluster123Route = "/api/clusters_mgmt/v1/clusters/123"
		const deleteProtectionRoute = cluster123Route + "/delete_protection"
		const classicClusterBase = `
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
		`
		const classicCreatePatch = `[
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
			}]`
		const classicClusterWithDeleteProtectionPatch = `[
			{
			  "op": "add",
			  "path": "/delete_protection",
			  "value": {"enabled": true}
			},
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
			}]`

		It("Enables delete protection during cluster creation", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
		})

		It("Updates delete protection from false to true", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
			)
			Terraform.Source(classicClusterBase + `}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicCreatePatch),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
		})

		It("Blocks destroy when delete protection is enabled", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicClusterWithDeleteProtectionPatch),
				),
			)
			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("delete_protection = false")
		})

		It("Updates delete protection from true to false", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicClusterWithDeleteProtectionPatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, false),
					RespondWithJSON(http.StatusOK, `{"enabled": false}`),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicCreatePatch),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = false
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", false))
			SetDeleteProtectionEnabled(false)
		})

		It("Adopts out-of-band delete protection from cluster GET", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
			)
			Terraform.Source(classicClusterBase + `}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicClusterWithDeleteProtectionPatch),
				),
			)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
		})

		It("Persists delete_protection = true on create PATCH failure", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					RespondWithJSON(http.StatusInternalServerError, `{
						"kind": "Error",
						"id": "500",
						"href": "/api/clusters_mgmt/v1/errors/500",
						"code": "CLUSTERS-MGMT-500",
						"reason": "Internal Server Error"
					}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("delete protection could not be enabled")
		})

		It("Persists delete_protection = true on update PATCH failure", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicClusterWithDeleteProtectionPatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					RespondWithJSON(http.StatusInternalServerError, `{
						"kind": "Error",
						"id": "500",
						"href": "/api/clusters_mgmt/v1/errors/500",
						"code": "CLUSTERS-MGMT-500",
						"reason": "Internal Server Error"
					}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = false
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't update delete protection")
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
			SetDeleteProtectionEnabled(false)
		})

		It("Preserves delete_protection = true during unrelated update when resolution warns", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			// Trigger an unrelated update (properties change) while
			// delete_protection resolution fails
			SetDeleteProtectionError(true)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicCreatePatch),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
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
					  "op": "replace",
					  "path": "/properties",
					  "value": {
						  "test_key": "test_value"
					  }
					}]`),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
					  "op": "replace",
					  "path": "/properties",
					  "value": {
						  "test_key": "test_value"
					  }
					}]`),
				),
			)
			Terraform.Source(classicClusterBase + `
				delete_protection = true
				properties = {
					"test_key" = "test_value"
				}
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
			SetDeleteProtectionError(false)
		})

		It("Blocks destroy when delete_protection check fails", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, classicCreatePatch),
				),
			)
			Terraform.Source(classicClusterBase + `}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			SetDeleteProtectionError(true)
			TestServer.AppendHandlers(
				// Read refresh
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicCreatePatch),
				),
				// CheckDeleteProtectionEnabled fallback cluster GET
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, classicCreatePatch),
				),
			)
			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't verify delete protection")
			SetDeleteProtectionError(false)
		})
	})

	Context("FIPS", func() {
		const cluster123Route = "/api/clusters_mgmt/v1/clusters/123"
		const fipsClusterConfig = `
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
		const stsOp = `{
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
		}`
		const fipsEnabledOp = `{"op": "add", "path": "/fips", "value": true}`
		const fipsDisabledOp = `{"op": "add", "path": "/fips", "value": false}`
		const workloadMonitoringDisabledOp = `{"op": "add", "path": "/disable_user_workload_monitoring", "value": true}`

		clusterPatch := func(ops ...string) string {
			return "[" + strings.Join(append([]string{stsOp}, ops...), ",") + "]"
		}
		clusterConfig := func(attributes string) string {
			return fmt.Sprintf(fipsClusterConfig, attributes)
		}
		// expectCreate verifies the FIPS value requested from OCM (nil when the request
		// omits it) and answers with the cluster built from the given patch.
		expectCreate := func(requestedFips any, responsePatch string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage1),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.fips`, requestedFips),
					RespondWithPatchedJSON(http.StatusCreated, template, responsePatch),
				),
			)
		}
		expectRefresh := func(responsePatch string) {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, responsePatch),
				),
			)
		}
		// expectNoChanges runs a plan that refreshes the cluster and fails when Terraform
		// plans any change: -detailed-exitcode exits 0 for an empty plan and 2 otherwise.
		expectNoChanges := func() {
			GinkgoHelper()
			runOutput := Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		}
		// expectRefreshedFips persists a refresh, which a plan doesn't, and checks the
		// fips value read back from OCM. An omitted fips plans whatever Read returns, so
		// an empty plan alone can't show that Read kept the right value.
		expectRefreshedFips := func(responsePatch string, fips bool) {
			GinkgoHelper()
			expectRefresh(responsePatch)
			Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")).To(MatchJQ(".attributes.fips", fips))
		}

		It("records the FIPS state reported by OCM when fips is omitted", func() {
			// OCM can enable FIPS when the request doesn't ask for it; the provider must
			// neither request nor suppress it, and must record what OCM reports.
			expectCreate(nil, clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", true))
			Expect(resource).To(MatchJQ(".status", nil))

			expectRefresh(clusterPatch(fipsEnabledOp))
			expectNoChanges()
			expectRefreshedFips(clusterPatch(fipsEnabledOp), true)
		})

		It("records fips as false when it is omitted and OCM does not enable FIPS", func() {
			expectCreate(nil, clusterPatch())
			Terraform.Source(clusterConfig(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", false))

			expectRefresh(clusterPatch())
			expectNoChanges()
			expectRefreshedFips(clusterPatch(), false)
		})

		It("requests FIPS when fips is true", func() {
			expectCreate(true, clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig("fips = true"))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", true))

			expectRefresh(clusterPatch(fipsEnabledOp))
			expectNoChanges()
		})

		It("keeps an explicit false without requesting FIPS", func() {
			expectCreate(nil, clusterPatch(fipsDisabledOp))
			Terraform.Source(clusterConfig("fips = false"))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", false))

			expectRefresh(clusterPatch(fipsDisabledOp))
			expectNoChanges()
		})

		It("keeps the recorded FIPS state through an unrelated update", func() {
			expectCreate(nil, clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig(""))
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			expectRefresh(clusterPatch(fipsEnabledOp))
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.disable_user_workload_monitoring`, true),
					VerifyJQ(`.fips`, nil),
					RespondWithPatchedJSON(http.StatusOK, template,
						clusterPatch(fipsEnabledOp, workloadMonitoringDisabledOp)),
				),
			)
			expectRefresh(clusterPatch(fipsEnabledOp, workloadMonitoringDisabledOp))
			Terraform.Source(clusterConfig("disable_workload_monitoring = true"))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", true))
			Expect(resource).To(MatchJQ(".attributes.disable_workload_monitoring", true))
		})

		It("still rejects changing fips after creation", func() {
			expectCreate(nil, clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig(""))
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			// No PATCH handler: the change must be rejected before anything is sent to OCM.
			expectRefresh(clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig("fips = false"))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute fips, cannot be changed from true to false")
			resource := Terraform.Resource("rhcs_cluster_rosa_classic", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", true))
		})

		It("does not plan a change when fips = true is removed from the configuration", func() {
			expectCreate(true, clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig("fips = true"))
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			expectRefresh(clusterPatch(fipsEnabledOp))
			Terraform.Source(clusterConfig(""))
			expectNoChanges()
			expectRefreshedFips(clusterPatch(fipsEnabledOp), true)
		})
	})
})
