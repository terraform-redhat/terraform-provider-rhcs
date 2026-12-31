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
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	. "github.com/onsi/ginkgo/v2/dsl/core" // nolint
	. "github.com/onsi/gomega"             // nolint
	. "github.com/onsi/gomega/ghttp"       // nolint
	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"
	. "github.com/openshift-online/ocm-sdk-go/testing" // nolint

	"github.com/terraform-redhat/terraform-provider-rhcs/build"
	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

const (
	propKey         = "prop_key"
	propValue       = "prop_value"
	cluster123Route = "/api/clusters_mgmt/v1/clusters/123"
)

var _ = Describe("HCP Cluster", func() {
	// verifyVersionsProduct asserts the OCM 'product' query parameter is sent on the
	// versions request. OCM serves the classic version collection without it.
	verifyVersionsProduct := func(expected string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			Expect(r.URL.Query().Get("product")).To(Equal(expected))
		}
	}

	// cmv1 doesn't have a marshaling option for page
	versionListPage := `
	{
		"kind": "VersionList",
		"page": 1,
		"size": 2,
		"total": 2,
		"items": [
			{
				"kind": "Version",
				"id": "openshift-v4.14.0",
				"href": "/api/clusters_mgmt/v1/versions/openshift-v4.14.0",
				"raw_id": "4.14.0",
				"available_channels": ["stable-4.14", "fast-4.14", "stable-4.15", "fast-4.15"]
			},
			{
				"kind": "Version",
				"id": "openshift-v4.14.1",
				"href": "/api/clusters_mgmt/v1/versions/openshift-v4.14.1",
				"raw_id": "4.14.1",
				"available_channels": ["stable-4.14", "fast-4.14", "stable-4.15", "fast-4.15"]
			}
		]
	}`
	v4140Builder := cmv1.NewVersion().ChannelGroup("stable").
		Enabled(true).
		ROSAEnabled(true).
		HostedControlPlaneEnabled(true).
		ID("openshift-v4.14.0").
		RawID("4.14.0").
		AvailableUpgrades("4.14.1")
	v4141Spec, err := cmv1.NewVersion().ChannelGroup("stable").
		Enabled(true).
		ROSAEnabled(true).
		HostedControlPlaneEnabled(true).
		ID("openshift-v4.14.1").
		RawID("4.14.1").Build()
	Expect(err).ToNot(HaveOccurred())
	b := new(strings.Builder)
	err = cmv1.MarshalVersion(v4141Spec, b)
	Expect(err).ToNot(HaveOccurred())
	v4141Info := b.String()
	const emptyControlPlaneUpgradePolicies = `
	{
		"page": 1,
		"size": 0,
		"total": 0,
		"items": []
	}`
	Expect(err).NotTo(HaveOccurred())
	baseSpecBuilder := cmv1.NewCluster().
		ID("123").
		ExternalID("123").
		Name("my-cluster").
		AWS(cmv1.NewAWS().
			AccountID("123456789012").
			BillingAccountID("123456789012").
			SubnetIDs("id1", "id2", "id3").
			Ec2MetadataHttpTokens(cmv1.Ec2MetadataHttpTokensRequired)).
		State(cmv1.ClusterStateReady).
		Region(cmv1.NewCloudRegion().ID("us-west-1")).
		MultiAZ(true).
		Hypershift(cmv1.NewHypershift().Enabled(true)).
		API(cmv1.NewClusterAPI().URL("https://my-api.example.com")).
		Console(cmv1.NewClusterConsole().URL("https://my-console.example.com")).
		Properties(map[string]string{
			"rosa_creator_arn:": "arn:aws:iam::123456789012:user/dummy",
			"rosa_tf_version":   build.Version,
			"rosa_tf_commit":    build.Commit,
		}).
		Nodes(cmv1.NewClusterNodes().
			Compute(3).AvailabilityZones("us-west-1a", "us-west-1b", "us-west-1c").
			ComputeMachineType(cmv1.NewMachineType().ID("r5.xlarge")),
		).
		Network(cmv1.NewNetwork().
			MachineCIDR("10.0.0.0/16").
			ServiceCIDR("172.30.0.0/16").
			PodCIDR("10.128.0.0/14").
			HostPrefix(23)).
		Version(v4140Builder).
		DNS(cmv1.NewDNS().BaseDomain("mycluster-api.example.com"))
	spec, err := baseSpecBuilder.Build()
	Expect(err).ToNot(HaveOccurred())

	b = new(strings.Builder)
	err = cmv1.MarshalCluster(spec, b)
	Expect(err).ToNot(HaveOccurred())
	template := b.String()

	Context("Create/Update/Delete", func() {
		baseSpecBuilder.AdditionalTrustBundle("REDACTED")
		specWithTrustBundle, err := baseSpecBuilder.Build()
		Expect(err).ToNot(HaveOccurred())
		b = new(strings.Builder)
		err = cmv1.MarshalCluster(specWithTrustBundle, b)
		Expect(err).ToNot(HaveOccurred())
		templateWithTrustBundle := b.String()
		Context("Availability zones", func() {
			It("invalid az for region", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				  name           = "my-cluster"
				  cloud_region   = "us-west-1"
				  availability_zones = ["us-east-1a"]
				  aws_account_id = "123456789012"
				  aws_billing_account_id = "123456789012"
				  sts = {
					  operator_role_prefix = "test"
					  role_arn = "",
					  support_role_arn = "",
					  instance_iam_roles = {
						  worker_role_arn = "",
					  }
				  }
				  aws_subnet_ids = [
					"id1", "id2", "id3"
				  ]
				  version = "4.14.1"
				}`)
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
		})

		Context("Version", func() {
			It("version with unsupported prefix error", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				  name           = "my-cluster"
				  cloud_region   = "us-west-1"
				  aws_account_id = "123456789012"
				  aws_billing_account_id = "123456789012"
				  sts = {
					  operator_role_prefix = "test"
					  role_arn = "",
					  support_role_arn = "",
					  instance_iam_roles = {
						  worker_role_arn = "",
					  }
				  }
				  aws_subnet_ids = [
					"id1", "id2", "id3"
				  ]
				  version = "openshift-v4.14.1"
				}`)
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
		})
		Context("Test channel groups", func() {
			appendVersionGetFallbackRejectionTest := func(versionBuilder *cmv1.VersionBuilder, extraTFAttributes string) {
				vSpec, err := versionBuilder.Build()
				Expect(err).ToNot(HaveOccurred())
				vBuilder := new(strings.Builder)
				err = cmv1.MarshalVersion(vSpec, vBuilder)
				Expect(err).ToNot(HaveOccurred())
				vInfo := vBuilder.String()

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v5.0.1-fast"),
						RespondWithJSON(http.StatusOK, vInfo),
					),
				)

				extra := ""
				if extraTFAttributes != "" {
					extra = "\n\t\t\t\t" + extraTFAttributes
				}
				Terraform.Source(fmt.Sprintf(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel_group = "fast"
					version = "5.0.1"%s
				}`, extra))
				Expect(Terraform.Apply()).NotTo(BeZero())
			}

			It("doesn't append the channel group when on the default channel", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.version.id`, "openshift-v4.14.1"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v4.14.1"
						}]`),
					))
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					version = "4.14.1"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("appends the channel group when on a non-default channel", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithPatchedJSON(http.StatusOK, versionListPage, `[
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
						}]`),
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
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel_group = "fast"
					version = "4.50.0"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("requests the hcp product versions and accepts a version only present there", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						verifyVersionsProduct("hcp"),
						RespondWithPatchedJSON(http.StatusOK, versionListPage, `[
						{
							"op": "add",
							"path": "/items/-",
							"value": {
								"kind": "Version",
								"id": "openshift-v5.0.1-fast",
								"href": "/api/clusters_mgmt/v1/versions/openshift-v5.0.1-fast",
								"raw_id": "5.0.1",
								"channel_group": "fast",
								"enabled": true,
								"rosa_enabled": true,
								"hosted_control_plane_enabled": true,
								"available_channels": ["fast-5.0", "stable-5.0"]
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.version.id`, "openshift-v5.0.1-fast"),
						VerifyJQ(`.version.channel_group`, "fast"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v5.0.1-fast"
						},
						{
							"op": "add",
							"path": "/version/channel_group",
							"value": "fast"
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel_group = "fast"
					version = "5.0.1"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("returns an error when the version is not found in the channel group", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithPatchedJSON(http.StatusOK, versionListPage, `[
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
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.99.99-fast"),
						RespondWithJSON(http.StatusNotFound, `{"kind":"Error","id":"404","code":"CLUSTERS-MGMT-404","reason":"Version not found"}`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					channel_group = "fast"
					version = "4.99.99"
				}`)
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
			It("accepts explicit version via GET when absent from paginated list", func() {
				v501FastSpec, err := cmv1.NewVersion().ChannelGroup("fast").
					Enabled(true).
					ROSAEnabled(true).
					HostedControlPlaneEnabled(true).
					ID("openshift-v5.0.1-fast").
					RawID("5.0.1").
					AvailableChannels("fast-5.0", "stable-5.0").Build()
				Expect(err).ToNot(HaveOccurred())
				v501FastBuilder := new(strings.Builder)
				err = cmv1.MarshalVersion(v501FastSpec, v501FastBuilder)
				Expect(err).ToNot(HaveOccurred())
				v501FastInfo := v501FastBuilder.String()

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v5.0.1-fast"),
						RespondWithJSON(http.StatusOK, v501FastInfo),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.version.id`, "openshift-v5.0.1-fast"),
						VerifyJQ(`.version.channel_group`, "fast"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v5.0.1-fast"
						},
						{
							"op": "add",
							"path": "/version/channel_group",
							"value": "fast"
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel_group = "fast"
					version = "5.0.1"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("accepts channel filter via GET fallback when list has no matching stream", func() {
				v501FastSpec, err := cmv1.NewVersion().ChannelGroup("fast").
					Enabled(true).
					ROSAEnabled(true).
					HostedControlPlaneEnabled(true).
					ID("openshift-v5.0.1-fast").
					RawID("5.0.1").
					AvailableChannels("fast-5.0", "stable-5.0").Build()
				Expect(err).ToNot(HaveOccurred())
				v501FastBuilder := new(strings.Builder)
				err = cmv1.MarshalVersion(v501FastSpec, v501FastBuilder)
				Expect(err).ToNot(HaveOccurred())
				v501FastInfo := v501FastBuilder.String()

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v5.0.1-fast"),
						RespondWithJSON(http.StatusOK, v501FastInfo),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.version.id`, "openshift-v5.0.1-fast"),
						VerifyJQ(`.channel`, "fast-5.0"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v5.0.1-fast"
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "fast-5.0"
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel = "fast-5.0"
					version = "5.0.1"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("rejects explicit version via GET when not enabled for HCP", func() {
				appendVersionGetFallbackRejectionTest(
					cmv1.NewVersion().ChannelGroup("fast").
						Enabled(true).
						ROSAEnabled(true).
						HostedControlPlaneEnabled(false).
						ID("openshift-v5.0.1-fast").
						RawID("5.0.1").
						AvailableChannels("fast-5.0", "stable-5.0"),
					"",
				)
			})
			It("rejects explicit version via GET when version is disabled", func() {
				appendVersionGetFallbackRejectionTest(
					cmv1.NewVersion().ChannelGroup("fast").
						Enabled(false).
						ROSAEnabled(true).
						HostedControlPlaneEnabled(true).
						ID("openshift-v5.0.1-fast").
						RawID("5.0.1").
						AvailableChannels("fast-5.0", "stable-5.0"),
					"",
				)
			})
			It("rejects explicit version via GET when channel stream is unsupported", func() {
				appendVersionGetFallbackRejectionTest(
					cmv1.NewVersion().ChannelGroup("fast").
						Enabled(true).
						ROSAEnabled(true).
						HostedControlPlaneEnabled(true).
						ID("openshift-v5.0.1-fast").
						RawID("5.0.1").
						AvailableChannels("stable-5.0"),
					`channel = "fast-5.0"`,
				)
			})
		})

		Context("Test channel parameter", func() {
			It("creates cluster with channel parameter", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.channel`, "stable-4.15"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.15"
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel = "stable-4.15"
					wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "stable-4.15"))
			})

			It("creates cluster with both channel and version specified", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.channel`, "fast-4.14"),
						VerifyJQ(`.version.id`, "openshift-v4.14.1-fast"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
								"id": "openshift-v4.14.1-fast",
								"raw_id": "4.14.1"
							}
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel = "fast-4.14"
					version = "4.14.1"
					wait_for_create_complete = false
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "fast-4.14"))
				Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.1"))
			})

			It("fails when channel and channel_group are both specified", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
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
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					// Create cluster - returns channel_group="stable" in version
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					// Refresh cluster state on re-apply (simulating provider upgrade)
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					wait_for_create_complete = false
				}`)

				// Initial apply - creates cluster
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel_group", "stable"))

				// Re-apply with same config (simulates provider upgrade)
				// Should not detect drift or send PATCH to nullify channel_group
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Verify state still has channel_group="stable"
				resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel_group", "stable"))
			})
		})

		Context("Update channel parameter", func() {
			BeforeEach(func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "stable-4.14"))
				Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
				Expect(resource).To(MatchJQ(".attributes.channel_group", "stable"))
				Expect(resource).To(MatchJQ(".attributes.version", nil))
			})

			It("successfully updates to a specific version", func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "stable",
								"available_upgrades": ["4.14.1"]
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.14"
						}]`),
					),
					// Get cluster info for upgrade validation
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "stable",
								"available_upgrades": ["4.14.1"]
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "stable-4.14"
						}]`),
					),
					// Validate upgrade versions
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
						RespondWithJSON(http.StatusOK, v4141Info),
					),
					// Look for existing upgrade policies
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
						RespondWithJSON(http.StatusOK, emptyControlPlaneUpgradePolicies),
					),
					// Look for gate agreements by posting an upgrade policy w/ dryRun
					CombineHandlers(
						VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies", "dryRun=true"),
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
						VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies"),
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

					// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusOK, template),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					version = "4.14.1"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.version", "4.14.1"))
			})

			It("successfully updates channel", func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
					CombineHandlers(
						VerifyRequest(http.MethodPatch, cluster123Route),
						VerifyJQ(`.channel`, "fast-4.14"),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "fast"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "fast-4.14"
						}]`),
					),
					// GET after cluster PATCH (authoritative state)
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
							"op": "add",
							"path": "/version",
							"value": {
								"id": "openshift-v4.14.0",
								"raw_id": "4.14.0",
								"channel_group": "fast"
							}
						},
						{
							"op": "add",
							"path": "/channel",
							"value": "fast-4.14"
						}]`),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					channel = "fast-4.14"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.channel", "fast-4.14"))
				Expect(resource).To(MatchJQ(".attributes.channel_group", "fast"))
			})

			It("fails when trying to change both channel and version simultaneously", func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					version = "4.14.1"
					channel = "fast-4.14"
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
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						VerifyRequest(http.MethodGet, cluster123Route),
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					wait_for_create_complete = true
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Waiting for cluster creation finished with the error Cluster '123' is in state 'error' and will not become ready")
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.state", "error"))
			})

			It("Create cluster and wait till it will be in ready state", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						VerifyRequest(http.MethodGet, cluster123Route),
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					wait_for_create_complete = true
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.state", "ready"))
			})

			// The two specs below are a matched pair that differ only in the value of
			// wait_for_create_complete. The provider's inline readiness waiter
			// (common.DefaultClusterWait) always begins by reading the cluster, and in a single
			// create apply nothing else reads it, so the number of GETs on the cluster path tells
			// the two behaviors apart without depending on how far a cluster has progressed or on
			// how long anything took. wait_for_std_compute_nodes_complete is left unset: the
			// provider rejects it without wait_for_create_complete = true, and its waiter is
			// nested inside the creation wait, so the creation wait is the entry condition.
			// The false case is the regression guard for the Day 1 no-waiter behavior that
			// tests/e2e exercises end to end in [id:74748]; the true case is its control, and
			// shows the count does detect a waiter that runs.
			Context("wait_for_create_complete", func() {
				const stsPatch = `{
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
					}`
				clusterPatch := func(state string) string {
					return fmt.Sprintf(`[%s,{"op": "add", "path": "/state", "value": %q}]`,
						stsPatch, state)
				}
				// clusterGets counts the reads sent to the cluster itself. Sub-resource paths
				// such as .../delete_protection are deliberately not counted.
				clusterGets := func() int {
					count := 0
					for _, req := range TestServer.ReceivedRequests() {
						if req.Method == http.MethodGet && req.URL.Path == cluster123Route {
							count++
						}
					}
					return count
				}
				clusterConfig := func(waitForCreateComplete bool) string {
					return fmt.Sprintf(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					wait_for_create_complete = %t
				}`, waitForCreateComplete)
				}

				It("does not poll for cluster readiness when wait_for_create_complete is false", func() {
					// No handler is registered for the cluster path on purpose: the mock server
					// rejects unhandled requests, so a readiness read would already fail the spec
					// before the explicit count below is evaluated.
					TestServer.AppendHandlers(
						CombineHandlers(
							VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
							RespondWithJSON(http.StatusOK, versionListPage),
						),
						CombineHandlers(
							VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
							RespondWithPatchedJSON(http.StatusCreated, template, clusterPatch("installing")),
						),
					)

					Terraform.Source(clusterConfig(false))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.id", "123"))
					Expect(resource).To(MatchJQ(".attributes.state", "installing"))
					Expect(clusterGets()).To(BeZero())
				})

				It("polls for cluster readiness when wait_for_create_complete is true", func() {
					TestServer.AppendHandlers(
						CombineHandlers(
							VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
							RespondWithJSON(http.StatusOK, versionListPage),
						),
						CombineHandlers(
							VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
							RespondWithPatchedJSON(http.StatusCreated, template, clusterPatch("installing")),
						),
						CombineHandlers(
							VerifyRequest(http.MethodGet, cluster123Route),
							RespondWithPatchedJSON(http.StatusOK, template, clusterPatch("ready")),
						),
					)

					Terraform.Source(clusterConfig(true))
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
					Expect(clusterGets()).To(Equal(1))
				})
			})
		})
		It("Create cluster and wait til std compute nodes are up", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					VerifyRequest(http.MethodGet, cluster123Route),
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
					},
					{
					"op": "add",
						"path": "/state",
						"value": "ready"
					}]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
					},
					{
						"op": "add",
						"path": "/status",
						"value": {
							"current_compute": 3
						}
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				wait_for_create_complete = true
				wait_for_std_compute_nodes_complete = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.state", "ready"))
		})
		Context("Create cluster and wait until std compute nodes are up", func() {
			BeforeEach(func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						VerifyRequest(http.MethodGet, cluster123Route),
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
				},
				{
				"op": "add",
					"path": "/state",
					"value": "ready"
				}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
				},
				{
					"op": "add",
					"path": "/status",
					"value": {
						"current_compute": 3
					}
				}]`),
					),
				)
			})
			When("not waiting for creating alongside", func() {
				It("fails - wait_for_create_complete = false", func() {
					// Run the apply command:
					Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				wait_for_create_complete = false
				wait_for_std_compute_nodes_complete = true
			}`)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("When waiting for standard compute nodes to complete it is also required to wait for creation of the cluster")
				})
				It("fails - wait_for_create_complete = nil", func() {
					// Run the apply command:
					Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				wait_for_std_compute_nodes_complete = true
			}`)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("When waiting for standard compute nodes to complete it is also required to wait for creation of the cluster")
				})
			})
			When("waiting for creating alongside", func() {
				It("succeeds", func() {
					// Run the apply command:
					Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				wait_for_create_complete = true
				wait_for_std_compute_nodes_complete = true
			}`)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
					resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
					Expect(resource).To(MatchJQ(".attributes.state", "ready"))
				})
			})
		})
		It("Creates basic cluster", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				ec2_metadata_http_tokens = "required"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
		})

		It("Creates basic cluster without set http tokens", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					// Provider omits the field when unset so the API default applies.
					VerifyJQ(`(.aws | has("ec2_metadata_http_tokens"))`, false),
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.ec2_metadata_http_tokens", "required"))
		})

		Context("Creates cluster with etcd encryption", func() {
			BeforeEach(func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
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
							  },
							  "etcd_encryption": {
								"kms_key_arn": "arn:aws:kms:us-west-2:111122223333:key/mrk-78dcc31c5865498cbe98ad5ab9769a04"
							  }
						  }
						},
						{
							"op": "add",
							"path": "/etcd_encryption",
							"value": true
						}]`),
					),
				)
			})
			When("Required together etcd_encryption and etcd_kms_key_arn", func() {
				It("fails if etcd encryption is false, but has kms key arn", func() {
					Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					etcd_encryption = false
					etcd_kms_key_arn = "kms"
				}`)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("When utilizing etcd encryption an etcd kms key arn must also be supplied and vice versa")
				})
				It("fails when no etcd_kms_key_arn", func() {
					Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					etcd_encryption = true
				}`)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("When utilizing etcd encryption an etcd kms key arn must also be supplied and vice versa")
				})
				It("fails when no etcd_encryption", func() {
					Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					etcd_kms_key_arn = "kms"
				}`)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("When utilizing etcd encryption an etcd kms key arn must also be supplied and vice versa")
				})
			})
			It("Creates cluster with etcd encryption", func() {
				// Run the apply command:
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					etcd_encryption = true
					etcd_kms_key_arn = "arn:aws:kms:us-west-2:111122223333:key/mrk-78dcc31c5865498cbe98ad5ab9769a04"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
			})
		})

		It("Creates basic cluster - and reconcile on a 404", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
			Expect(resource).To(MatchJQ(".attributes.id", "123")) // cluster has id 123

			// Prepare the server for reconcile
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusNotFound, "{}"),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),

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

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
			Expect(resource).To(MatchJQ(".attributes.id", "1234")) // reconciled cluster has id of 1234
		})

		It("Creates basic cluster with properties", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),

					VerifyJQ(`.properties.`+propKey, propValue),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "%s": "%s"
                      }
                    }]`, propKey, propValue)),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
					%s = "%s"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`, propKey, propValue))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates basic cluster and update billing acount ID", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.billing_account_id`, "123456789012"),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"%s",
                        "rosa_tf_version":"%s"
                      }
                    }]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.aws_billing_account_id`, "123456789012"))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.aws.billing_account_id`, "123456799012"),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws",
						"value": {
							"ec2_metadata_http_tokens": "required",
							"billing_account_id": "123456799012"
						}
					  },
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws/billing_account_id",
						"value": "123456799012"
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456799012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.aws_billing_account_id`, "123456799012"))
		})

		It("Creates basic cluster and update additional allowed principals", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.billing_account_id`, "123456789012"),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "required",
						  "sts": {
							  "oidc_endpoint_url": "https://127.0.0.1",
							  "thumbprint": "111111",
							  "role_arn": "",
							  "support_role_arn": "",
							  "instance_iam_roles" : {
								"worker_role_arn" : ""
							  },
							  "operator_role_prefix" : "test"
						  },
						  "additional_allowed_principals": ["arn:aws:iam::123456789012:role/dummy"]
					  }
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"%s",
                        "rosa_tf_version":"%s"
					}
                    }]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				aws_additional_allowed_principals = ["arn:aws:iam::123456789012:role/dummy"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.aws_additional_allowed_principals[0]`, "arn:aws:iam::123456789012:role/dummy"))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
						  },
						  "additional_allowed_principals": ["arn:aws:iam::123456789012:role/dummy"]
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
						  },
						  "additional_allowed_principals": ["arn:aws:iam::123456789012:role/dummy2"]
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
						  },
						  "additional_allowed_principals": ["arn:aws:iam::123456789012:role/dummy2"]
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				aws_additional_allowed_principals = ["arn:aws:iam::123456789012:role/dummy2"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.aws_additional_allowed_principals[0]`, "arn:aws:iam::123456789012:role/dummy2"))
		})

		It("Creates basic cluster with properties and update them", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),

					VerifyJQ(`.properties.`+propKey, propValue),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"%s",
                        "rosa_tf_version":"%s",
                        "%s": "%s"
                      }
                    }]`, build.Commit, build.Version, propKey, propValue)),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
					%s = "%s"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`, propKey, propValue))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.`+propKey, propValue))
			Expect(resource).To(MatchJQ(`.attributes.properties.`+propKey, propValue))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s",
						  	"%s": "%s"
						}
					}]`, build.Commit, build.Version, propKey, propValue)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.properties.`+propKey, propValue+"_1"),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s",
						  	"%s": "%s"
						}
					}]`, build.Commit, build.Version, propKey, propValue+"_1")),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s",
						  	"%s": "%s"
						}
					}]`, build.Commit, build.Version, propKey, propValue+"_1")),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
					%s = "%s"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`, propKey, propValue+"_1"))
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.`+propKey, propValue+"_1"))
			Expect(resource).To(MatchJQ(`.attributes.properties.`+propKey, propValue+"_1"))
		})

		It("Creates basic cluster with properties and delete them", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.properties.`+propKey, propValue),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
                    {
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s",
						  	"%s": "%s"
						}
					}]`, build.Commit, build.Version, propKey, propValue)),
				),
			)

			// Run the apply command:
			Terraform.Source(fmt.Sprintf(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
					%s = "%s"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`, propKey, propValue))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.`+propKey, propValue))
			Expect(resource).To(MatchJQ(`.attributes.properties.`+propKey, propValue))
			Expect(resource).To(MatchJQ(`.attributes.properties| keys | length`, 2))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties| keys | length`, 4))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
						  "rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  "rosa_tf_commit":"%s",
						  "rosa_tf_version":"%s",
						  "%s": "%s"
						}
					}]`, build.Commit, build.Version, propKey, propValue)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.properties.`+propKey, nil),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
                    {
						"op": "add",
						"path": "/properties",
						"value": {
						  "rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  "rosa_tf_commit":"%s",
						  "rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
                    {
						"op": "add",
						"path": "/properties",
						"value": {
						  "rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  "rosa_tf_commit":"%s",
						  "rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_commit`, build.Commit))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties.rosa_tf_version`, build.Version))
			Expect(resource).To(MatchJQ(`.attributes.properties | keys | length`, 1))
			Expect(resource).To(MatchJQ(`.attributes.ocm_properties | keys | length`, 3))
		})

		It("Creates cluster with dns base domain and tries to update it", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.billing_account_id`, "123456789012"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "required",
						  "sts": {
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
					},
					{
						"op": "add",
						"path": "/dns",
						"value": {
							"base_domain": "test.org"
						}
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				base_dns_domain = "test.org"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.base_dns_domain`, "test.org"))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				base_dns_domain = "newtest.org"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute base_dns_domain, cannot be changed from")
		})

		It("Creates cluster with shared vpc and without base domain", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.billing_account_id`, "123456789012"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "required",
						  "sts": {
							  "oidc_endpoint_url": "https://127.0.0.1",
							  "thumbprint": "111111",
							  "role_arn": "",
							  "support_role_arn": "",
							  "instance_iam_roles" : {
								"worker_role_arn" : ""
							  },
							  "operator_role_prefix" : "test"
						  },
						  "private_hosted_zone_id": "1",
						  "private_hosted_zone_role_arn": "arn:aws:iam::123456789012:role/r53",
						  "vpc_endpoint_role_arn": "arn:aws:iam::123456789012:role/vpce",
						  "hcp_internal_communication_hosted_zone_id": "2"
					  }
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				shared_vpc = {
					ingress_private_hosted_zone_id                = "1"
    				internal_communication_private_hosted_zone_id = "2"
					route53_role_arn                              = "arn:aws:iam::123456789012:role/r53"
    				vpce_role_arn                                 = "arn:aws:iam::123456789012:role/vpce"
				}
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute \"base_dns_domain\" must be specified when \"shared_vpc\"")
		})

		It("Creates cluster with shared vpc and tries to update it", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.billing_account_id`, "123456789012"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "required",
						  "sts": {
							  "oidc_endpoint_url": "https://127.0.0.1",
							  "thumbprint": "111111",
							  "role_arn": "",
							  "support_role_arn": "",
							  "instance_iam_roles" : {
								"worker_role_arn" : ""
							  },
							  "operator_role_prefix" : "test"
						  },
						  "private_hosted_zone_id": "1",
						  "private_hosted_zone_role_arn": "arn:aws:iam::123456789012:role/route53",
						  "vpc_endpoint_role_arn": "arn:aws:iam::123456789012:role/vpce",
						  "hcp_internal_communication_hosted_zone_id": "2"
					  }
					},
					{
						"op": "add",
						"path": "/dns",
						"value": {
							"base_domain": "test.org"
						}
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				shared_vpc = {
					ingress_private_hosted_zone_id                = "1"
    				internal_communication_private_hosted_zone_id = "2"
					route53_role_arn                              = "arn:aws:iam::123456789012:role/route53"
    				vpce_role_arn                                 = "arn:aws:iam::123456789012:role/vpce"
				}
				base_dns_domain = "test.org"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.base_dns_domain`, "test.org"))
			Expect(resource).To(MatchJQ(`.attributes.shared_vpc.ingress_private_hosted_zone_id`, "1"))
			Expect(resource).To(MatchJQ(`.attributes.shared_vpc.internal_communication_private_hosted_zone_id`, "2"))
			Expect(resource).To(MatchJQ(`.attributes.shared_vpc.route53_role_arn`, "arn:aws:iam::123456789012:role/route53"))
			Expect(resource).To(MatchJQ(`.attributes.shared_vpc.vpce_role_arn`, "arn:aws:iam::123456789012:role/vpce"))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
						  },
						  "private_hosted_zone_id": "1",
						  "private_hosted_zone_role_arn": "arn:aws:iam::123456789012:role/route53",
						  "vpc_endpoint_role_arn": "arn:aws:iam::123456789012:role/vpce",
						  "hcp_internal_communication_hosted_zone_id": "2"
					  }
					},
					{
						"op": "add",
						"path": "/dns",
						"value": {
							"base_domain": "test.org"
						}
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				base_dns_domain = "test.org"
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute shared_vpc, cannot be changed")
		})

		It("Creates basic cluster with custom worker disk size", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.ec2_metadata_http_tokens`, "required"),
					VerifyJQ(`.nodes.compute_root_volume.aws.size`, 400.0),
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
							"availability_zones": [
								"us-west-1a",
								"us-west-1b",
								"us-west-1c"
    						],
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				ec2_metadata_http_tokens = "required"
				worker_disk_size = 400
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
			Expect(resource).To(MatchJQ(".attributes.worker_disk_size", 400.0))
		})

		It("Fails to apply invalid worker disk size", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				ec2_metadata_http_tokens = "required"
				worker_disk_size = 20
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Invalid root disk size")
		})

		It("Should fail cluster creation when trying to override reserved properties", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
					rosa_tf_version = "bob"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can not override reserved properties keys. rosa_tf_version is a reserved property key")
		})

		It("Should fail cluster creation when cluster name length is more than 54", func() {
			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster-234567-foobar-foobar-foobar-foobar-fooobaaar-fooobaaz"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
					cluster_name = "too_long"
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute name string length must be at most 54, got: 64")
		})

		It("Creates hcp cluster with admin user - default username", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.htpasswd.users.items[0].username`, "cluster-admin"),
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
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
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.username", "cluster-admin"))
			Expect(strings.Contains(fmt.Sprintf("%v", resource), "password")).Should(BeTrue())
		})

		It("Creates hcp cluster with admin user - customized username/password", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.htpasswd.users.items[0].username`, "test-admin"),
					VerifyJQ(`.htpasswd.users.items[0].hashed_password`, "hash(1234AbB2341234)"),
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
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
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.username", "test-admin"))
			Expect(resource).To(MatchJQ(".attributes.admin_credentials.password", "1234AbB2341234"))
		})

		It("Creates basic cluster with blocked registries and update them", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.registry_config.registry_sources.blocked_registries.[0]`, "registry1.io"),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
							"allowed_registries_for_import": []
					  }
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"%s",
                        "rosa_tf_version":"%s"
                      }
                    }]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				registry_config = {
					registry_sources = {
						blocked_registries = [
							"registry1.io"
						]
					}
				}
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.registry_config.registry_sources.blocked_registries.[0]`, "registry1.io"))

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.registry_config.registry_sources.blocked_registries.[0]`, "registry2.io"),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws",
						"value": {
							"ec2_metadata_http_tokens": "required",
							"billing_account_id": "123456799012"
						}
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
						  "allowed_registries_for_import": []
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws/billing_account_id",
						"value": "123456799012"
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
						  "allowed_registries_for_import": []
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				registry_config = {
					registry_sources = {
						blocked_registries = [
							"registry2.io"
						]
					}
				}
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456799012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.registry_config.registry_sources.blocked_registries.[0]`,
				"registry2.io"))
		})

		It("Creates basic cluster without registry config then add parameters in day 2", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"%s",
                        "rosa_tf_version":"%s"
                      }
                    }]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.registry_config.registry_sources.allowed_registries.[0]`, "registry2.io"),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws",
						"value": {
							"ec2_metadata_http_tokens": "required",
							"billing_account_id": "123456799012"
						}
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
							"blocked_registries": ["registry2.io"],
							"allowed_registries_for_import": [{
								"domain_name": "registry2.io",
								"insecure": true
							}]
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws/billing_account_id",
						"value": "123456799012"
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
							"blocked_registries": ["registry2.io"],
							"allowed_registries_for_import": [{
								"domain_name": "registry2.io",
								"insecure": true
							}]
					  }
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				registry_config = {
					registry_sources = {
						allowed_registries = [
							"registry2.io"
						]
					},
					allowed_registries_for_import = [{
						"domain_name": "registry2.io",
						"insecure": true
					}]
				}
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456799012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.registry_config.registry_sources.allowed_registries.[0]`,
				"registry2.io"))
			Expect(resource).To(MatchJQ(`.attributes.registry_config.allowed_registries_for_import.[0].domain_name`,
				"registry2.io"))
			Expect(resource).To(MatchJQ(`.attributes.registry_config.allowed_registries_for_import.[0].insecure`,
				true))
		})

		It("Creates basic cluster without registry config then add additional trusted CA in day 2", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					RespondWithPatchedJSON(http.StatusCreated, template, fmt.Sprintf(`[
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
					},
                    {
                      "op": "add",
                      "path": "/properties",
                      "value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
                        "rosa_tf_commit":"%s",
                        "rosa_tf_version":"%s"
                      }
                    }]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")

			// Prepare server for update
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.registry_config.additional_trusted_ca.["registry7.io"]`, "PEM"),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws",
						"value": {
							"ec2_metadata_http_tokens": "required",
							"billing_account_id": "123456799012"
						}
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
							"additional_trusted_ca": {
							  "registry7.io": "REDACTED"
							},
							"registry_sources": {},
							"allowed_registries_for_import": []
					  	}
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
				// GET after cluster PATCH (authoritative state)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					{
						"op": "add",
						"path": "/aws/billing_account_id",
						"value": "123456799012"
					},
					{
					  "op": "add",
					  "path": "/registry_config",
					  "value": {
						  "platform_allowlist": {
								"id": "id1"
							},
							"additional_trusted_ca": {
							  "registry7.io": "REDACTED"
							},
							"registry_sources": {},
							"allowed_registries_for_import": []
					  	}
					},
					{
						"op": "add",
						"path": "/properties",
						"value": {
							"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						  	"rosa_tf_commit":"%s",
						  	"rosa_tf_version":"%s"
						}
					}]`, build.Commit, build.Version)),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				registry_config = {
					additional_trusted_ca = {
						"registry7.io": "PEM"
					}
					registry_sources = {}
				}
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456799012"
				properties = {
					rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.registry_config.additional_trusted_ca.["registry7.io"]`,
				"PEM"))
		})

		Context("Test destroy cluster", func() {
			BeforeEach(func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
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
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusOK, template),
					),
					CombineHandlers(
						VerifyRequest(http.MethodDelete, cluster123Route),
						RespondWithJSON(http.StatusOK, template),
					),
				)
			})

			It("Disable waiting in destroy resource", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					disable_waiting_in_destroy = true
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
			 		]
					 availability_zones = [
						 "us-west-1a",
						 "us-west-1b",
						 "us-west-1c",
					 ]
				}`)
				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Wait in destroy resource but use the default timeout", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusNotFound, template),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
			  		]
					  availability_zones = [
						  "us-west-1a",
						  "us-west-1b",
						  "us-west-1c",
					  ]
				}`)
				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Wait in destroy resource and set timeout to a negative value", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusNotFound, template),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					destroy_timeout = -1
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Wait in destroy resource and set timeout to a positive value", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusNotFound, template),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					destroy_timeout = 10
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				  }`)
				// it should return a warning so exit code will be "0":
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(Terraform.Destroy().ExitCode).To(BeZero())
			})

			It("Fails destroy when timeout expires and cluster still exists", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusOK, template),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					destroy_timeout = 1
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput = Terraform.Destroy()
				Expect(runOutput.ExitCode).NotTo(BeZero())
			})
		})

		Context("Test Proxy", func() {
			It("Creates cluster with http proxy and update it", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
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
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// apply for update the proxy's attributes
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
							"additional_trust_bundle" : "REDACTED"
						}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPatch, cluster123Route),
						VerifyJQ(`.proxy.https_proxy`, "https://proxy2.com"),
						VerifyJQ(`.proxy.no_proxy`, "test"),
						VerifyJQ(`.additional_trust_bundle`, "123"),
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
							"additional_trust_bundle" : "REDACTED"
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
							"additional_trust_bundle" : "REDACTED"
						}
						}]`),
					),
				)

				// update the attribute "proxy"
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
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
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(`.attributes.proxy.https_proxy`, "https://proxy2.com"))
				Expect(resource).To(MatchJQ(`.attributes.proxy.no_proxy`, "test"))
				Expect(resource).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, "123"))
			})

			It("Creates cluster without http proxy and update trust bundle - should successes", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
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

				// Run the apply command:
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// apply for update the proxy's attributes
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
					CombineHandlers(
						VerifyRequest(http.MethodPatch, cluster123Route),
						VerifyJQ(`.additional_trust_bundle`, "123"),
						RespondWithPatchedJSON(http.StatusCreated, templateWithTrustBundle, `[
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
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusCreated, templateWithTrustBundle, `[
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
				// update the attribute "proxy"
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					proxy = {
						additional_trust_bundle = "123",
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})

			It("Filters zero-egress default domains from no_proxy during create", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
						VerifyJQ(`.properties.zero_egress`, "true"),
						VerifyJQ(`.proxy.no_proxy`, "test.example.com"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com"
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route, "fetch_service_inquiries=true"),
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
								},
								"zero_egress": {
									"no_proxy_default_domains": [
										"s3.dualstack.us-east-1.amazonaws.com",
										".s3.us-east-1.amazonaws.com",
										"sts.us-east-1.amazonaws.com",
										"api.ecr.us-east-1.amazonaws.com",
										".dkr.ecr.us-east-1.amazonaws.com"
									]
								}
							}
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
				)

				// Run the apply command - user only specifies their custom domain
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					properties = {
						rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
						zero_egress = "true"
					}
					proxy = {
						no_proxy = "test.example.com"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				// Verify that the state correctly filters out default domains
				// even when the API returns them appended
				Expect(resource).To(MatchJQ(`.attributes.proxy.no_proxy`, "test.example.com"))
			})

			It("Filters zero-egress default domains from no_proxy during read (refresh)", func() {
				// Prepare the server for initial creation:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "custom.domain,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route, "fetch_service_inquiries=true"),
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
								},
								"zero_egress": {
									"no_proxy_default_domains": [
										"s3.dualstack.us-east-1.amazonaws.com",
										".s3.us-east-1.amazonaws.com",
										"sts.us-east-1.amazonaws.com",
										"api.ecr.us-east-1.amazonaws.com",
										".dkr.ecr.us-east-1.amazonaws.com"
									]
								}
							}
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "custom.domain,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
				)

				// Initial creation
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					properties = {
						rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
						zero_egress = "true"
					}
					proxy = {
						no_proxy = "custom.domain"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Now test the Read path (refresh) - mock the GET with fetch_service_inquiries
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "custom.domain,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route, "fetch_service_inquiries=true"),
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
								},
								"zero_egress": {
									"no_proxy_default_domains": [
										"s3.dualstack.us-east-1.amazonaws.com",
										".s3.us-east-1.amazonaws.com",
										"sts.us-east-1.amazonaws.com",
										"api.ecr.us-east-1.amazonaws.com",
										".dkr.ecr.us-east-1.amazonaws.com"
									]
								}
							}
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "custom.domain,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
				)

				// Trigger refresh by running apply again (no changes expected)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				// Verify Read path also filters default domains correctly
				Expect(resource).To(MatchJQ(`.attributes.proxy.no_proxy`, "custom.domain"))
			})

			It("Filters zero-egress default domains from no_proxy during update", func() {
				// Prepare the server for initial creation:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
						VerifyJQ(`.properties.zero_egress`, "true"),
						VerifyJQ(`.proxy.no_proxy`, "test.example.com"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com"
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route, "fetch_service_inquiries=true"),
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
								},
								"zero_egress": {
									"no_proxy_default_domains": [
										"s3.dualstack.us-east-1.amazonaws.com",
										".s3.us-east-1.amazonaws.com",
										"sts.us-east-1.amazonaws.com",
										"api.ecr.us-east-1.amazonaws.com",
										".dkr.ecr.us-east-1.amazonaws.com"
									]
								}
							}
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
				)

				// Initial creation
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					properties = {
						rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
						zero_egress = "true"
					}
					proxy = {
						no_proxy = "test.example.com"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Prepare server for update - user updates no_proxy to add another custom domain
				TestServer.AppendHandlers(
					// First GET to refresh state before update
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
					// Second GET to read state for comparison with plan
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPatch, cluster123Route),
						// Verify PATCH sends only user-specified domains (default domains filtered out)
						VerifyJQ(`.proxy.no_proxy`, "test.example.com,another.custom.com"),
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,another.custom.com"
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,another.custom.com"
							}
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route, "fetch_service_inquiries=true"),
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
								},
								"zero_egress": {
									"no_proxy_default_domains": [
										"s3.dualstack.us-east-1.amazonaws.com",
										".s3.us-east-1.amazonaws.com",
										"sts.us-east-1.amazonaws.com",
										"api.ecr.us-east-1.amazonaws.com",
										".dkr.ecr.us-east-1.amazonaws.com"
									]
								}
							}
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
								"zero_egress": "true"
							}
						},
						{
							"op": "add",
							"path": "/proxy",
							"value": {
								"no_proxy" : "test.example.com,another.custom.com,s3.dualstack.us-east-1.amazonaws.com,.s3.us-east-1.amazonaws.com,sts.us-east-1.amazonaws.com,api.ecr.us-east-1.amazonaws.com,.dkr.ecr.us-east-1.amazonaws.com"
							}
						}]`),
					),
				)

				// Update no_proxy to add another custom domain
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					properties = {
						rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
						zero_egress = "true"
					}
					proxy = {
						no_proxy = "test.example.com,another.custom.com"
					}
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				// Verify Update path filters default domains and state reflects only user domains
				Expect(resource).To(MatchJQ(`.attributes.proxy.no_proxy`, "test.example.com,another.custom.com"))
			})
		})

		It("Accepts to reset proxy values", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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
							"ec2_metadata_http_tokens": "required",
							"sts": {
								"oidc_endpoint_url": "https://127.0.0.1",
								"thumbprint": "111111",
								"role_arn": "",
								"support_role_arn": "",
								"instance_iam_roles": {
									"worker_role_arn": ""
								},
								"operator_role_prefix": "test"
							}
						}
					}]`),
				),
			)

			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				proxy = {
					additional_trust_bundle = "123",
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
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
					VerifyJQ(`.additional_trust_bundle`, ""),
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
			 resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				proxy = {
					additional_trust_bundle = ""
				}
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			 }`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, ""))

			// The cluster no longer reports a trust bundle, so the next plan is empty.
			TestServer.AppendHandlers(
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
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})
		Context("Remove additional trust bundle", func() {
			// The bundle is a placeholder, not a certificate. It is distinctive so
			// that the tests can check that plan and apply output never shows it.
			const trustBundle = "placeholder-additional-trust-bundle"
			// Adds STS details and keeps the template's account and subnet IDs,
			// which import needs to match the configuration.
			const stsPatch = `{
				"op": "add",
				"path": "/aws/sts",
				"value": {
					"oidc_endpoint_url": "https://127.0.0.1",
					"thumbprint": "111111",
					"role_arn": "",
					"support_role_arn": "",
					"instance_iam_roles": {
						"worker_role_arn": ""
					},
					"operator_role_prefix": "test"
				}
			}`

			// clusterResponse returns the mocked cluster. Like the API, it reports
			// a set trust bundle as REDACTED and omits the field when none is set.
			clusterResponse := func(withTrustBundle bool, httpProxy string, property string) http.HandlerFunc {
				body := template
				if withTrustBundle {
					body = templateWithTrustBundle
				}
				patches := []string{stsPatch, fmt.Sprintf(`{
					"op": "add",
					"path": "/properties",
					"value": {
						"rosa_creator_arn": "arn:aws:iam::123456789012:user/dummy",
						"rosa_tf_commit": %q,
						"rosa_tf_version": %q,
						%q: %q
					}
				}`, build.Commit, build.Version, propKey, property)}
				if httpProxy != "" {
					patches = append(patches, fmt.Sprintf(
						`{"op": "add", "path": "/proxy", "value": {"http_proxy": %q}}`, httpProxy))
				}
				return RespondWithPatchedJSON(http.StatusOK, body, "["+strings.Join(patches, ",")+"]")
			}
			clusterSource := func(property string, proxyBlock string) string {
				return fmt.Sprintf(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					properties = {
						rosa_creator_arn = "arn:aws:iam::123456789012:user/dummy",
						%s = %q
					}
					%s
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
				}`, propKey, property, proxyBlock)
			}
			expectApplied := func(runOutput RunOutput) {
				GinkgoHelper()
				// Checked before the exit code so that a regression reports this error.
				runOutput.VerifyErrorDoesNotContainSubstring("Provider produced inconsistent result")
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputDoesNotContainSubstring(trustBundle)
			}
			createCluster := func(proxyBlock string, response http.HandlerFunc, verifiers ...http.HandlerFunc) {
				GinkgoHelper()
				post := append([]http.HandlerFunc{
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
				}, verifiers...)
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(append(post, response)...),
				)
				Terraform.Source(clusterSource(propValue, proxyBlock))
				expectApplied(Terraform.Apply())
			}
			// updateCluster applies the configuration: refresh, PATCH checked by
			// the verifiers, then the GET that populates the state.
			updateCluster := func(source string, before, after http.HandlerFunc, verifiers ...http.HandlerFunc) {
				GinkgoHelper()
				patch := append([]http.HandlerFunc{
					VerifyRequest(http.MethodPatch, cluster123Route),
				}, verifiers...)
				TestServer.AppendHandlers(
					CombineHandlers(VerifyRequest(http.MethodGet, cluster123Route), before),
					CombineHandlers(append(patch, after)...),
					CombineHandlers(VerifyRequest(http.MethodGet, cluster123Route), after),
				)
				Terraform.Source(source)
				expectApplied(Terraform.Apply())
			}
			expectNoChanges := func(refresh http.HandlerFunc) {
				GinkgoHelper()
				TestServer.AppendHandlers(CombineHandlers(VerifyRequest(http.MethodGet, cluster123Route), refresh))
				runOutput := Terraform.Run("plan", "-detailed-exitcode")
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputDoesNotContainSubstring(trustBundle)
			}
			clusterResource := func() any {
				return Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			}

			It("Removes the trust bundle when the proxy is removed after it was added", func() {
				// No proxy on create.
				createCluster("", clusterResponse(false, "", propValue),
					VerifyJQ(`.additional_trust_bundle`, nil))
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy`, nil))

				// An unrelated update sends no trust bundle when none was set.
				updateCluster(clusterSource(propValue+"_1", ""),
					clusterResponse(false, "", propValue),
					clusterResponse(false, "", propValue+"_1"),
					VerifyJQ(`.properties.`+propKey, propValue+"_1"),
					VerifyJQ(`.additional_trust_bundle`, nil),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy`, nil))
				expectNoChanges(clusterResponse(false, "", propValue+"_1"))

				// Add the bundle. The API then reports REDACTED and the state keeps the configured value.
				updateCluster(clusterSource(propValue+"_1", fmt.Sprintf(`proxy = {
						additional_trust_bundle = %q
					}`, trustBundle)),
					clusterResponse(false, "", propValue+"_1"),
					clusterResponse(true, "", propValue+"_1"),
					VerifyJQ(`.additional_trust_bundle`, trustBundle),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, trustBundle))
				expectNoChanges(clusterResponse(true, "", propValue+"_1"))

				// Remove the proxy. The PATCH clears the bundle with an empty string.
				updateCluster(clusterSource(propValue+"_1", ""),
					clusterResponse(true, "", propValue+"_1"),
					clusterResponse(false, "", propValue+"_1"),
					VerifyJQ(`.additional_trust_bundle`, ""),
					VerifyJQ(`.proxy`, nil),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy`, nil))
				expectNoChanges(clusterResponse(false, "", propValue+"_1"))
			})

			It("Removes the trust bundle and keeps http_proxy when only the trust bundle is removed", func() {
				createCluster(fmt.Sprintf(`proxy = {
						http_proxy = "http://proxy.com"
						additional_trust_bundle = %q
					}`, trustBundle),
					clusterResponse(true, "http://proxy.com", propValue),
					VerifyJQ(`.additional_trust_bundle`, trustBundle),
				)

				updateCluster(clusterSource(propValue, `proxy = {
						http_proxy = "http://proxy.com"
					}`),
					clusterResponse(true, "http://proxy.com", propValue),
					clusterResponse(false, "http://proxy.com", propValue),
					VerifyJQ(`.additional_trust_bundle`, ""),
					VerifyJQ(`.proxy.http_proxy`, "http://proxy.com"),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy.http_proxy`, "http://proxy.com"))
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, nil))
				expectNoChanges(clusterResponse(false, "http://proxy.com", propValue))
			})

			It("Removes the trust bundle and keeps a proxy object whose attributes are all null", func() {
				createCluster(fmt.Sprintf(`proxy = {
						additional_trust_bundle = %q
					}`, trustBundle),
					clusterResponse(true, "", propValue),
					VerifyJQ(`.additional_trust_bundle`, trustBundle),
				)

				updateCluster(clusterSource(propValue, `proxy = {
						additional_trust_bundle = null
					}`),
					clusterResponse(true, "", propValue),
					clusterResponse(false, "", propValue),
					VerifyJQ(`.additional_trust_bundle`, ""),
					VerifyJQ(`.proxy`, nil),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy | type`, "object"))
				Expect(clusterResource()).To(MatchJQ(`[.attributes.proxy[]] | all(. == null)`, true))
				expectNoChanges(clusterResponse(false, "", propValue))
			})

			It("Removes an imported REDACTED trust bundle when the configuration omits the proxy", func() {
				TestServer.AppendHandlers(
					CombineHandlers(VerifyRequest(http.MethodGet, cluster123Route), clusterResponse(true, "", propValue)),
				)
				Terraform.Source(clusterSource(propValue, ""))
				runOutput := Terraform.Import("rhcs_cluster_rosa_hcp.my_cluster", "123")
				Expect(runOutput.ExitCode).To(BeZero())
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, "REDACTED"))

				// The plan shows the proxy removal before anything is applied.
				TestServer.AppendHandlers(
					CombineHandlers(VerifyRequest(http.MethodGet, cluster123Route), clusterResponse(true, "", propValue)),
				)
				runOutput = Terraform.Run("plan", "-detailed-exitcode")
				Expect(runOutput.ExitCode).To(Equal(2))
				runOutput.VerifyOutputContainsSubstring("additional_trust_bundle")
				runOutput.VerifyOutputContainsSubstring("(sensitive value)")
				runOutput.VerifyOutputDoesNotContainSubstring("REDACTED")

				updateCluster(clusterSource(propValue, ""),
					clusterResponse(true, "", propValue),
					clusterResponse(false, "", propValue),
					VerifyJQ(`.additional_trust_bundle`, ""),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy`, nil))
				expectNoChanges(clusterResponse(false, "", propValue))
			})

			It("Does not send the trust bundle when it is unchanged during an unrelated update", func() {
				createCluster(fmt.Sprintf(`proxy = {
						additional_trust_bundle = %q
					}`, trustBundle),
					clusterResponse(true, "", propValue),
					VerifyJQ(`.additional_trust_bundle`, trustBundle),
				)

				updateCluster(clusterSource(propValue+"_1", fmt.Sprintf(`proxy = {
						additional_trust_bundle = %q
					}`, trustBundle)),
					clusterResponse(true, "", propValue),
					clusterResponse(true, "", propValue+"_1"),
					VerifyJQ(`.properties.`+propKey, propValue+"_1"),
					VerifyJQ(`.additional_trust_bundle`, nil),
				)
				Expect(clusterResource()).To(MatchJQ(`.attributes.proxy.additional_trust_bundle`, trustBundle))
				expectNoChanges(clusterResponse(true, "", propValue+"_1"))
			})
		})
		It("Creates private cluster with aws subnet ids & private link", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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
						  "ec2_metadata_http_tokens": "required",
						  "private_link": true,
						  "subnet_ids": ["id1", "id2", "id3"],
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
      						"us-west-1a",
							"us-west-1b",
							"us-west-1c"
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				private = true
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates private cluster with aws subnet ids & additional security groups", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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
					VerifyJQ(`.aws.additional_compute_security_group_ids.[0]`, "id1"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "required",
						  "private_link": true,
						  "subnet_ids": ["id1", "id2", "id3"],
						  "additional_compute_security_group_ids": ["id1"],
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
      						"us-west-1a",
							"us-west-1b",
							"us-west-1c"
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				private = true
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				aws_additional_compute_security_group_ids = [
					"id1"
				]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.aws_additional_compute_security_group_ids.[0]", "id1"))
		})

		It("Creates cluster when private link is false", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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
						  "ec2_metadata_http_tokens": "required",
						  "private_link": false,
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

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				private = false
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Creates rosa sts cluster with OIDC Configuration ID", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.sts.role_arn`, ""),
					VerifyJQ(`.aws.sts.support_role_arn`, ""),
					VerifyJQ(`.aws.sts.instance_iam_roles.worker_role_arn`, ""),
					VerifyJQ(`.aws.sts.operator_role_prefix`, "terraform-operator"),
					VerifyJQ(`.aws.sts.oidc_config.id`, "aaa"),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/aws",
					  "value": {
						  "ec2_metadata_http_tokens": "required",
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
					worker_role_arn = ""
					},
					"operator_role_prefix" : "terraform-operator",
					"oidc_config_id" = "aaa"
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
		  	}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Fails to create cluster with 'openshift-v' prefix in version", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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
						  "ec2_metadata_http_tokens": "required",
						  "sts" : {
							  "oidc_endpoint_url": "https://127.0.0.1",
							  "thumbprint": "111111",
							  "role_arn": "arn:aws:iam::765374464689:role/terr-account-Installer-Role",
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

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				version = "openshift-v4.12"
				sts = {
					operator_role_prefix = "test"
					role_arn = "arn:aws:iam::765374464689:role/terr-account-Installer-Role",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			// expect to get an error
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(`Openshift version must be provided without the "openshift-v" prefix`)
		})
	})

	Context("Upgrade", func() {
		BeforeEach(func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
			)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					},
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.0"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			// Verify initial cluster version
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
		})
		It("Upgrades Cluster", func() {
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, emptyControlPlaneUpgradePolicies),
				),
				// Look for gate agreements by posting an upgrade policy w/ dryRun
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies", "dryRun=true"),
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
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies"),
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
				// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusCreated, template, `
					[
						{
						  "op": "add",
						  "path": "/properties",
						  "value": {
							"rosa_tf_commit": "",
							"rosa_tf_version": ""
						  }
						}
					]`),
				),
			)
			// Perform upgrade w/ auto-ack of sts-only gate agreements
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.1"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Does nothing if upgrade is in progress to a different version than the desired", func() {
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
						"page": 1,
						"size": 1,
						"total": 1,
						"items": [
							{
								"id": "456",
								"schedule_type": "manual",
								"upgrade_type": "ControlPlane",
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
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/456"),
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
			// Perform try the upgrade
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.1"
			}`)
			// Will fail due to upgrade in progress
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("Cancels and upgrade for the wrong version & schedules new", func() {
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				// Look for existing upgrade policies
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
						"kind": "UpgradePolicyState",
						"page": 1,
						"size": 0,
						"total": 0,
						"items": [
							{
								"id": "456",
								"schedule_type": "manual",
								"upgrade_type": "ControlPlane",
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
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, `{
						"id": "456",
						"state": {
							"description": "",
							"value": "scheduled"
						}
					}`),
				),
				// Delete existing upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodDelete, cluster123Route+"/control_plane/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, "{}"),
				),
				// Look for gate agreements by posting an upgrade policy w/ dryRun (no gates necessary)
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies", "dryRun=true"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusNoContent, ""),
				),
				// Create an upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusCreated, `{
						"id": "123",
						"schedule_type": "manual",
						"upgrade_type": "ControlPlane",
						"version": "4.14.1",
						"next_run": "2023-06-09T20:59:00Z",
						"cluster_id": "123",
						"enable_minor_version_upgrades": true
					}`),
				),
				// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
			)
			// Perform try the upgrade
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.1"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Ignores recurring automatic upgrade policy with no pinned version", func() {
			// Subsystem coverage for #1215 / #1186 (mirrored in classic/cluster_resource_rosa_upgrade_test.go):
			// OCM recurring automatic policies may have an empty version; apply must succeed without
			// semver-parsing or cancelling policy 789.
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
					"page": 1,
					"size": 1,
					"total": 1,
					"items": [
						{
							"id": "789",
							"schedule_type": "automatic",
							"upgrade_type": "ControlPlane",
							"version": "",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}
					]
				}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/789"),
					RespondWithJSON(http.StatusOK, `{
						"id": "789",
						"schedule_type": "automatic",
						"upgrade_type": "ControlPlane",
						"version": "",
						"state": {
							"description": "",
							"value": "scheduled"
						}
					}`),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
			)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.0"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			for _, req := range TestServer.ReceivedRequests() {
				Expect(req.Method == http.MethodDelete && strings.Contains(req.URL.Path, "upgrade_policies/789")).To(BeFalse(),
					"automatic recurring upgrade policy must not be cancelled")
			}
		})

		It("Schedules manual upgrade while ignoring recurring automatic policy with no pinned version", func() {
			// When Terraform requests a new version, the provider schedules a manual upgrade while
			// leaving the empty-version automatic policy (789) untouched.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
					"page": 1,
					"size": 1,
					"total": 1,
					"items": [
						{
							"id": "789",
							"schedule_type": "automatic",
							"upgrade_type": "ControlPlane",
							"version": "",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}
					]
				}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/789"),
					RespondWithJSON(http.StatusOK, `{
						"id": "789",
						"schedule_type": "automatic",
						"upgrade_type": "ControlPlane",
						"version": "",
						"state": {
							"description": "",
							"value": "scheduled"
						}
					}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies", "dryRun=true"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusNoContent, ""),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusCreated, `{
						"id": "123",
						"schedule_type": "manual",
						"upgrade_type": "ControlPlane",
						"version": "4.14.1",
						"next_run": "2023-06-09T20:59:00Z",
						"cluster_id": "123",
						"enable_minor_version_upgrades": true
					}`),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
			)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.1"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			for _, req := range TestServer.ReceivedRequests() {
				Expect(req.Method == http.MethodDelete && strings.Contains(req.URL.Path, "upgrade_policies/789")).To(BeFalse(),
					"automatic recurring upgrade policy must not be cancelled")
			}
		})

		It("Deletes stale manual upgrade policy but leaves automatic empty-version policy", func() {
			// Combined scenario: OCM returns both an automatic empty-version policy and a stale
			// manual pinned policy; only the manual one should be deleted during apply.
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `
					[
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
						},
						{
							"op": "add",
							"path": "/properties",
							"value": {
								"rosa_tf_commit": "",
								"rosa_tf_version": ""
							}
						}
					]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
					RespondWithJSON(http.StatusOK, v4141Info),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
					"page": 1,
					"size": 2,
					"total": 2,
					"items": [
						{
							"id": "789",
							"schedule_type": "automatic",
							"upgrade_type": "ControlPlane",
							"version": "",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						},
						{
							"id": "456",
							"schedule_type": "manual",
							"upgrade_type": "ControlPlane",
							"version": "4.14.0",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}
					]
				}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/789"),
					RespondWithJSON(http.StatusOK, `{
						"id": "789",
						"schedule_type": "automatic",
						"upgrade_type": "ControlPlane",
						"version": "",
						"state": {
							"description": "",
							"value": "scheduled"
						}
					}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, `{
						"id": "456",
						"state": {
							"description": "",
							"value": "scheduled"
						}
					}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodDelete, cluster123Route+"/control_plane/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, "{}"),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies", "dryRun=true"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusNoContent, ""),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies"),
					VerifyJQ(".version", "4.14.1"),
					RespondWithJSON(http.StatusCreated, `{
						"id": "123",
						"schedule_type": "manual",
						"upgrade_type": "ControlPlane",
						"version": "4.14.1",
						"next_run": "2023-06-09T20:59:00Z",
						"cluster_id": "123",
						"enable_minor_version_upgrades": true
					}`),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
			)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.1"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			deletedManual := false
			for _, req := range TestServer.ReceivedRequests() {
				if req.Method == http.MethodDelete && strings.Contains(req.URL.Path, "upgrade_policies/456") {
					deletedManual = true
				}
				Expect(req.Method == http.MethodDelete && strings.Contains(req.URL.Path, "upgrade_policies/789")).To(BeFalse(),
					"automatic recurring upgrade policy must not be cancelled")
			}
			Expect(deletedManual).To(BeTrue(), "stale manual upgrade policy must be cancelled")
		})

		It("Cancels upgrade if version=current_version", func() {
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
					RespondWithJSON(http.StatusOK, `{
					"kind": "UpgradePolicyState",
					"page": 1,
					"size": 0,
					"total": 0,
					"items": [
						{
							"id": "456",
							"schedule_type": "manual",
							"upgrade_type": "ControlPlane",
							"version": "4.14.1",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}
					]
				}`),
				),
				// Check it's state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, `{
						"id": "456",
						"state": {
							"description": "",
							"value": "scheduled"
						}
					}`),
				),
				// Delete existing upgrade policy
				CombineHandlers(
					VerifyRequest(http.MethodDelete, cluster123Route+"/control_plane/upgrade_policies/456"),
					RespondWithJSON(http.StatusOK, "{}"),
				),
				// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
			)
			// Set version to match current cluster version
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.0"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("is an error to request a version older than current", func() {
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template,
						`[
					{
						"op": "replace",
						"path": "/version/id",
						"value": "openshift-v4.14.2"
					},
					{
						"op": "replace",
						"path": "/version/raw_id",
						"value": "4.14.2"
					}]`),
				),
			)
			// Set version to before current cluster version, but after version from create
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.1"
			}`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("older than current is allowed as long as not changed", func() {
			TestServer.AppendHandlers(
				// Refresh cluster state
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template,
						`[
						{
							"op": "replace",
							"path": "/version/id",
							"value": "openshift-v4.14.1"
						},
						{
							"op": "replace",
							"path": "/version/raw_id",
							"value": "4.14.1"
						}]`),
				),
				// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithJSON(http.StatusOK, template),
				),
			)
			// Set version to before current cluster version, but matching what was
			// used during creation (i.e. in state file)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
				version = "4.14.0"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		Context("Un-acked gates", func() {
			BeforeEach(func() {
				TestServer.AppendHandlers(
					// Refresh cluster state
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `
						[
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
							},
							{
								"op": "add",
								"path": "/properties",
								"value": {
									"rosa_tf_commit": "",
									"rosa_tf_version": ""
								}
							}
						]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `
						[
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
							},
							{
								"op": "add",
								"path": "/properties",
								"value": {
									"rosa_tf_commit": "",
									"rosa_tf_version": ""
								}
							}
						]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions/openshift-v4.14.1"),
						RespondWithJSON(http.StatusOK, v4141Info),
					),
					// Look for existing upgrade policies
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route+"/control_plane/upgrade_policies"),
						RespondWithJSON(http.StatusOK, emptyControlPlaneUpgradePolicies),
					),
					// Look for gate agreements by posting an upgrade policy w/ dryRun
					CombineHandlers(
						VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies", "dryRun=true"),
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
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = ""
						support_role_arn = ""
						instance_iam_roles = {
							worker_role_arn = ""
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					version = "4.14.1"
				}`)
				Expect(Terraform.Apply()).NotTo(BeZero())
			})
			It("Fails upgrade if wrong version is acked", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = ""
						support_role_arn = ""
						instance_iam_roles = {
							worker_role_arn = ""
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					version = "4.14.1"
					upgrade_acknowledgements_for = "1.1"
				}`)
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
						VerifyRequest(http.MethodPost, cluster123Route+"/control_plane/upgrade_policies"),
						VerifyJQ(".version", "4.14.1"),
						RespondWithJSON(http.StatusCreated, `
						{
							"kind": "UpgradePolicy",
							"id": "123",
							"href": "/api/clusters_mgmt/v1/clusters/123/upgrade_policies/123",
							"schedule_type": "manual",
							"upgrade_type": "ControlPlane",
							"version": "4.14.1",
							"next_run": "2023-06-09T20:59:00Z",
							"cluster_id": "123",
							"enable_minor_version_upgrades": true
						}`),
					),
					// Refresh the cluster (no attribute PATCH; version upgrade already scheduled)
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusCreated, template),
					),
				)
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = ""
						support_role_arn = ""
						instance_iam_roles = {
							worker_role_arn = ""
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					version = "4.14.1"
					upgrade_acknowledgements_for = "4.14"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
		})
	})

	Context("Import", func() {
		It("leaves replicas null on import with empty config", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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

			Terraform.Source(`resource "rhcs_cluster_rosa_hcp" "my_cluster" {}`)
			runOutput := Terraform.Import("rhcs_cluster_rosa_hcp.my_cluster", "123")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.current_version", "4.14.0"))
			Expect(resource).To(MatchJQ(".attributes.replicas", nil))
		})

		It("leaves replicas null on import when compute is inflated", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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

			Terraform.Source(`resource "rhcs_cluster_rosa_hcp" "my_cluster" {}`)
			runOutput := Terraform.Import("rhcs_cluster_rosa_hcp.my_cluster", "123")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.replicas", nil))
		})

		It("leaves replicas null on import when compute is high", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "add",
						  "path": "/nodes",
						  "value": {
							"availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							"compute": 15,
							"compute_machine_type": {"id": "r5.xlarge"}
						  }
						}]`),
				),
			)
			Terraform.Source(`resource "rhcs_cluster_rosa_hcp" "my_cluster" {}`)
			Expect(Terraform.Import("rhcs_cluster_rosa_hcp.my_cluster", "123").ExitCode).To(BeZero())
			Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
				To(MatchJQ(".attributes.replicas", nil))
		})
	})

	Context("External Authentication", func() {
		It("creates cluster without external auth and field remains unknown", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),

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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.external_auth_providers_enabled", nil))
		})

		It("can enable external auth providers", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.external_auth_config.enabled`, true),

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
					},
					{
						"op": "add",
						"path": "/external_auth_config",
						"value": {
							"enabled": true
						}
					}]`),
				),
			)

			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				external_auth_providers_enabled = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.external_auth_providers_enabled", true))
		})

		It("validates external auth is immutable on update", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.external_auth_config.enabled`, true),

					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
						"op": "replace",
						"path": "/id",
						"value": "123"
					},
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
					},
					{
						"op": "add",
						"path": "/external_auth_config",
						"value": {
							"enabled": true
						}
					}]`),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
						"op": "replace",
						"path": "/id",
						"value": "123"
					},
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
					},
					{
						"op": "add",
						"path": "/external_auth_config",
						"value": {
							"enabled": true
						}
					}]`),
				),
			)

			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				external_auth_providers_enabled = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Try to update external_auth_providers_enabled - should fail
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				external_auth_providers_enabled = false
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("external_auth_providers_enabled")
			runOutput.VerifyErrorContainsSubstring("cannot be changed")
		})
	})

	Context("FIPS", func() {
		It("creates cluster with fips enabled", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.fips`, true),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
						"op": "replace",
						"path": "/id",
						"value": "123"
					},
					{
						"op": "add",
						"path": "/fips",
						"value": true
					},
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				fips = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.fips", true))
		})

		It("validates fips is immutable on update", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.fips`, true),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
					{
						"op": "replace",
						"path": "/id",
						"value": "123"
					},
					{
						"op": "add",
						"path": "/fips",
						"value": true
					},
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
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
						"op": "replace",
						"path": "/id",
						"value": "123"
					},
					{
						"op": "add",
						"path": "/fips",
						"value": true
					},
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
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				fips = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				fips = false
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("fips")
			runOutput.VerifyErrorContainsSubstring("cannot be changed")
		})
	})

	Context("Day 1 Log Forwarders", func() {
		It("allows log forwarder groups without version field", func() {
			// Verify that the version field is optional in log_forwarders_at_cluster_creation groups
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				sts = {
					operator_role_prefix = "test"
					role_arn = ""
					support_role_arn = ""
					instance_iam_roles = {
						worker_role_arn = ""
					}
				}
				aws_subnet_ids = ["id1", "id2", "id3"]
				log_forwarders_at_cluster_creation = [
					{
						s3 = {
							bucket_name = "my-logs"
						}
						groups = [
							{
								id = "api"
							}
						]
					}
				]
			}`)
			runOutput := Terraform.Validate()
			Expect(runOutput.ExitCode).To(BeZero())
		})
	})

	Context("Autoscaling", func() {
		Context("Validation", func() {
			It("Fails when replicas is less than 2", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 1
				}`)
				Expect(Terraform.Validate()).NotTo(BeZero())
			})

			It("Fails when min_replicas is negative", func() {
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = -1
					max_replicas = 5
				}`)
				Expect(Terraform.Validate()).NotTo(BeZero())
			})

		})

		Context("Create cluster with autoscaling", func() {
			It("Creates cluster with autoscaling enabled", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
						VerifyJQ(`.nodes.autoscale_compute.min_replicas`, float64(2)),
						VerifyJQ(`.nodes.autoscale_compute.max_replicas`, float64(6)),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "autoscale_compute": {
								  "min_replicas": 2,
								  "max_replicas": 6
							  },
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 2
					max_replicas = 6
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.autoscaling_enabled", true))
				Expect(resource).To(MatchJQ(".attributes.min_replicas", float64(2)))
				Expect(resource).To(MatchJQ(".attributes.max_replicas", float64(6)))
			})

			It("Reads cluster with autoscaling via data source", func() {
				// Prepare the server to return a cluster with autoscaling:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "autoscale_compute": {
								  "min_replicas": 2,
								  "max_replicas": 6
							  },
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Read cluster via data source:
				Terraform.Source(`
				data "rhcs_cluster_rosa_hcp" "my_cluster" {
					id = "123"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Verify autoscaling fields are null (deprecated for data source):
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.id", "123"))
				Expect(resource).To(MatchJQ(".attributes.autoscaling_enabled", nil))
				Expect(resource).To(MatchJQ(".attributes.min_replicas", nil))
				Expect(resource).To(MatchJQ(".attributes.max_replicas", nil))
			})

			It("Creates cluster with fixed replicas", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.name`, "my-cluster"),
						VerifyJQ(`.cloud_provider.id`, "aws"),
						VerifyJQ(`.region.id`, "us-west-1"),
						VerifyJQ(`.product.id`, "rosa"),
						VerifyJQ(`.nodes.compute`, float64(3)),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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

				// Run the apply command:
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))
			})

			It("Keeps replicas when cluster-wide compute includes extra pools", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						VerifyJQ(`.nodes.compute`, float64(3)),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 15,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				requestsBefore := len(TestServer.ReceivedRequests())
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))
				for _, req := range TestServer.ReceivedRequests()[requestsBefore:] {
					Expect(req.Method).NotTo(Equal(http.MethodPatch),
						"extra-pool compute drift must not trigger a cluster PATCH")
				}
			})

			It("Reads cluster with fixed replicas via data source", func() {
				// Prepare the server to return a cluster with fixed replicas:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Read cluster via data source:
				Terraform.Source(`
				data "rhcs_cluster_rosa_hcp" "my_cluster" {
					id = "123"
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Verify replicas field is null (deprecated for data source):
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.id", "123"))
				Expect(resource).To(MatchJQ(".attributes.replicas", nil))
			})
		})

		Context("Immutability tests", func() {
			It("Fails when trying to change autoscaling_enabled", func() {
				// Prepare the server for initial creation:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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

				// Create cluster initially
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Prepare server for update attempt:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithJSON(http.StatusOK, template),
					),
				)

				// Try to change to autoscaling
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 2
					max_replicas = 6
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("autoscaling_enabled")
				runOutput.VerifyErrorContainsSubstring("cannot be changed")
			})

			It("Fails when trying to change min_replicas", func() {
				// Prepare the server for initial creation:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "autoscale_compute": {
								  "min_replicas": 2,
								  "max_replicas": 6
							  },
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Create cluster with autoscaling
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 2
					max_replicas = 6
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Prepare server for update attempt:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "autoscale_compute": {
								  "min_replicas": 2,
								  "max_replicas": 6
							  },
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Try to change min_replicas
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 3
					max_replicas = 6
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("min_replicas")
				runOutput.VerifyErrorContainsSubstring("cannot be changed")
			})

			It("Fails when trying to change max_replicas", func() {
				// Prepare the server for initial creation:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "autoscale_compute": {
								  "min_replicas": 2,
								  "max_replicas": 6
							  },
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Create cluster with autoscaling
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 2
					max_replicas = 6
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				// Prepare server for update attempt:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "autoscale_compute": {
								  "min_replicas": 2,
								  "max_replicas": 6
							  },
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				// Try to change max_replicas
				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 2
					max_replicas = 10
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("max_replicas")
				runOutput.VerifyErrorContainsSubstring("cannot be changed")
			})

			It("Syncs replicas change with warning (3 to 5)", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 5
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(5)))
			})

		})

		Context("create-only replicas", func() {
			createCluster := func(source string, postPatch string) {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, postPatch),
					),
				)
				Terraform.Source(source)
				Expect(Terraform.Apply().ExitCode).To(BeZero())
			}

			clusterGetHandler := func(compute int) http.HandlerFunc {
				return CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": %d,
						  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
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
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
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

			const createPatch15 = `[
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
				},
				{
				  "op": "replace",
				  "path": "/nodes",
				  "value": {
					  "compute": 15,
					  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
					  "compute_machine_type": {"id": "r5.xlarge"}
				  }
				}]`

			const createPatch3 = `[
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
				},
				{
				  "op": "replace",
				  "path": "/nodes",
				  "value": {
					  "compute": 3,
					  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
					  "compute_machine_type": {"id": "r5.xlarge"}
				  }
				}]`

			const sourceNoReplicas = `
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = ["id1", "id2", "id3"]
					availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
				}
			`

			sourceWithReplicas := func(n int) string {
				return fmt.Sprintf(`
					resource "rhcs_cluster_rosa_hcp" "my_cluster" {
						name           = "my-cluster"
						cloud_region   = "us-west-1"
						aws_account_id = "123456789012"
						aws_billing_account_id = "123456789012"
						replicas       = %d
						sts = {
							operator_role_prefix = "test"
							role_arn = "",
							support_role_arn = "",
							instance_iam_roles = {
								worker_role_arn = "",
							}
						}
						aws_subnet_ids = ["id1", "id2", "id3"]
						availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
					}
				`, n)
			}

			It("Omit on create leaves replicas null", func() {
				createCluster(sourceNoReplicas, createPatch15)
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", nil))
			})

			It("Keeps matching replicas when compute grows", func() {
				createCluster(sourceWithReplicas(3), createPatch3)
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))

				TestServer.AppendHandlers(
					clusterGetHandler(15), // refresh Read
				)
				Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
				resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))
			})

			It("Omitting replicas nulls prior state", func() {
				createCluster(sourceWithReplicas(15), createPatch15)
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(15)))

				TestServer.AppendHandlers(replicasOmitHandlers(15)...)
				Terraform.Source(sourceNoReplicas)
				Expect(Terraform.Apply().ExitCode).To(BeZero())
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", nil))
			})

			It("Syncs mismatch with warning (inflation-style)", func() {
				createCluster(sourceWithReplicas(15), createPatch15)

				TestServer.AppendHandlers(replicasReconcileHandlers(15)...)
				Terraform.Source(sourceWithReplicas(3))
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(3)))
			})

			It("Syncs with mutable attribute", func() {
				createCluster(sourceWithReplicas(15), createPatch15)

				clusterGetWithProps := CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
					{
					  "op": "replace",
					  "path": "/nodes",
					  "value": {
						  "compute": 15,
						  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
						  "compute_machine_type": {"id": "r5.xlarge"}
					  }
					},
					{
					  "op": "add",
					  "path": "/properties",
					  "value": {
						"rosa_tf_commit":"%s",
						"rosa_tf_version":"%s",
						"test_key":"test_value"
					  }
					}]`, build.Commit, build.Version)),
				)
				TestServer.AppendHandlers(
					clusterGetHandler(15), // refresh Read
					CombineHandlers(
						VerifyRequest(http.MethodPatch, cluster123Route),
						VerifyJQ(`.properties.test_key`, "test_value"),
						RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 15,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {"id": "r5.xlarge"}
						  }
						},
						{
						  "op": "add",
						  "path": "/properties",
						  "value": {
							"rosa_tf_commit":"%s",
							"rosa_tf_version":"%s",
							"test_key":"test_value"
						  }
						}]`, build.Commit, build.Version)),
					),
					clusterGetWithProps, // GET after PATCH
				)
				Terraform.Source(fmt.Sprintf(`
					resource "rhcs_cluster_rosa_hcp" "my_cluster" {
						name           = "my-cluster"
						cloud_region   = "us-west-1"
						aws_account_id = "123456789012"
						aws_billing_account_id = "123456789012"
						replicas       = 3
						sts = {
							operator_role_prefix = "test"
							role_arn = "",
							support_role_arn = "",
							instance_iam_roles = {
								worker_role_arn = "",
							}
						}
						aws_subnet_ids = ["id1", "id2", "id3"]
						availability_zones = ["us-west-1a", "us-west-1b", "us-west-1c"]
						properties = {
							test_key = "test_value"
						}
					}
				`))
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
				resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
				Expect(resource).To(MatchJQ(".attributes.replicas", float64(3)))
				Expect(resource).To(MatchJQ(`.attributes.properties.test_key`, "test_value"))
			})

			It("Keeps when config matches inflated state", func() {
				createCluster(sourceWithReplicas(15), createPatch15)

				TestServer.AppendHandlers(
					clusterGetHandler(15), // refresh Read
				)
				Terraform.Source(sourceWithReplicas(15))
				Expect(Terraform.Apply().ExitCode).To(BeZero())
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(15)))
			})

			It("state > compute: config differs syncs with warning", func() {
				createCluster(sourceWithReplicas(15), createPatch15)

				TestServer.AppendHandlers(replicasReconcileHandlers(6)...)
				Terraform.Source(sourceWithReplicas(6))
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(6)))
			})

			It("state < compute: matching config keeps", func() {
				createCluster(sourceWithReplicas(3), createPatch3)

				TestServer.AppendHandlers(
					clusterGetHandler(15), // refresh Read (compute grew)
				)
				Terraform.Source(sourceWithReplicas(3))
				Expect(Terraform.Apply().ExitCode).To(BeZero())
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(3)))
			})

			It("state < compute: config differs syncs with warning", func() {
				createCluster(sourceWithReplicas(3), createPatch3)

				TestServer.AppendHandlers(replicasReconcileHandlers(15)...)
				Terraform.Source(sourceWithReplicas(6))
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(6)))
			})

			It("refresh-only keeps known replicas", func() {
				createCluster(sourceWithReplicas(15), createPatch15)

				TestServer.AppendHandlers(
					clusterGetHandler(15), // refresh Read
				)
				Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(15)))
			})

			It("refresh-only keeps null", func() {
				createCluster(sourceNoReplicas, createPatch15)
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", nil))

				TestServer.AppendHandlers(
					clusterGetHandler(15), // refresh Read
				)
				Expect(Terraform.Run("apply", "-refresh-only", "-auto-approve").ExitCode).To(BeZero())
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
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

			It("Genuine change 3 to 6 with warning succeeds", func() {
				createCluster(sourceWithReplicas(3), createPatch3)

				TestServer.AppendHandlers(
					clusterGetHandler(3), // refresh Read
					clusterGetHandler(3), // Update GET (state-only, no PATCH)
				)
				Terraform.Source(sourceWithReplicas(6))
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
				runOutput.VerifyOutputContainsSubstring("replicas is only used on cluster creation")
				Expect(Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")).
					To(MatchJQ(".attributes.replicas", float64(6)))
			})
		})

		Context("Immutability tests (continued)", func() {
			It("Fails when trying to change compute_machine_type", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					compute_machine_type = "r5.xlarge"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					compute_machine_type = "m5.xlarge"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Attribute compute_machine_type, cannot be changed from")
			})

			It("Fails when trying to set replicas below minimum on update", func() {
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
					CombineHandlers(
						VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
						RespondWithPatchedJSON(http.StatusCreated, template, `[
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
						},
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())

				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, cluster123Route),
						RespondWithPatchedJSON(http.StatusOK, template, `[
						{
						  "op": "replace",
						  "path": "/nodes",
						  "value": {
							  "compute": 3,
							  "availability_zones": ["us-west-1a", "us-west-1b", "us-west-1c"],
							  "compute_machine_type": {
								  "id": "r5.xlarge"
							  }
						  }
						}]`),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 1
				}`)
				runOutput = Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Attribute replicas value must be at least 2")
			})
		})

		Context("Conflict tests", func() {
			It("Fails when autoscaling is enabled but replicas is also set", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					autoscaling_enabled = true
					min_replicas = 2
					max_replicas = 6
					replicas = 3
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("autoscaling is enabled")
				runOutput.VerifyErrorContainsSubstring("replicas should not be configured")
			})

			It("Fails when autoscaling is disabled but min/max replicas are set", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
						RespondWithJSON(http.StatusOK, versionListPage),
					),
				)

				Terraform.Source(`
				resource "rhcs_cluster_rosa_hcp" "my_cluster" {
					name           = "my-cluster"
					cloud_region   = "us-west-1"
					aws_account_id = "123456789012"
					aws_billing_account_id = "123456789012"
					sts = {
						operator_role_prefix = "test"
						role_arn = "",
						support_role_arn = "",
						instance_iam_roles = {
							worker_role_arn = "",
						}
					}
					aws_subnet_ids = [
						"id1", "id2", "id3"
					]
					availability_zones = [
						"us-west-1a",
						"us-west-1b",
						"us-west-1c",
					]
					replicas = 3
					min_replicas = 2
					max_replicas = 6
				}`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).NotTo(BeZero())
				runOutput.VerifyErrorContainsSubstring("Autoscaling must be enabled")
			})
		})
	})

	Context("Delete Protection", func() {
		const deleteProtectionRoute = cluster123Route + "/delete_protection"
		const hcpClusterWithDeleteProtectionPatch = `[
					{
					  "op": "add",
					  "path": "/delete_protection",
					  "value": {"enabled": true}
					},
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
					}]`
		const hcpClusterBase = `
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					},
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			`

		It("Enables delete protection during cluster creation", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
				delete_protection = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
		})

		It("Updates delete protection from false to true", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
			Terraform.Source(hcpClusterBase + `}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
				CombineHandlers(
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
				delete_protection = true
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
		})

		It("Updates delete protection from true to false", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, hcpClusterWithDeleteProtectionPatch),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/delete_protection",
					  "value": {"enabled": false}
					},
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
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, false),
					RespondWithJSON(http.StatusOK, `{"enabled": false}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
				delete_protection = false
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", false))
			SetDeleteProtectionEnabled(false)
		})

		It("Blocks destroy when delete protection is enabled", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, hcpClusterWithDeleteProtectionPatch),
				),
			)
			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("delete_protection = false")
		})

		It("Adopts out-of-band delete protection from cluster GET", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
			Terraform.Source(hcpClusterBase + `}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/delete_protection",
					  "value": {"enabled": true}
					},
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
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
		})

		It("Persists delete_protection = true on create PATCH failure", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
			Terraform.Source(hcpClusterBase + `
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
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
				delete_protection = true
			}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())
			SetDeleteProtectionEnabled(true)

			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, hcpClusterWithDeleteProtectionPatch),
				),
				// No cluster attribute changes — refresh via GET instead of empty PATCH.
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, hcpClusterWithDeleteProtectionPatch),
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
			Terraform.Source(hcpClusterBase + `
				delete_protection = false
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't update delete protection")
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
			SetDeleteProtectionEnabled(false)
		})

		It("Preserves delete_protection = true during unrelated update when resolution warns", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
					VerifyRequest(http.MethodPatch, deleteProtectionRoute),
					VerifyJQ(`.enabled`, true),
					RespondWithJSON(http.StatusOK, `{"enabled": true}`),
				),
			)
			Terraform.Source(hcpClusterBase + `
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
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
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
			Terraform.Source(hcpClusterBase + `
				delete_protection = true
				properties = {
					"test_key" = "test_value"
				}
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(".attributes.delete_protection", true))
			SetDeleteProtectionError(false)
		})

		It("Blocks destroy when delete_protection check fails", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
			Terraform.Source(hcpClusterBase + `}`)
			Expect(Terraform.Apply().ExitCode).To(BeZero())

			SetDeleteProtectionError(true)
			TestServer.AppendHandlers(
				// Read refresh
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
				// CheckDeleteProtectionEnabled fallback cluster GET
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
			runOutput := Terraform.Destroy()
			Expect(runOutput.ExitCode).NotTo(BeZero())
			runOutput.VerifyErrorContainsSubstring("Can't verify delete protection")
			SetDeleteProtectionError(false)
		})
	})

	Context("Spot termination queue URL", func() {
		It("Creates cluster with spot_termination_queue_url", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.termination_handler_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.spot_termination_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"))
		})

		It("Update cluster - add spot_termination_queue_url", func() {
			// Prepare the server for initial creation:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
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

			// Run the apply command without spot_termination_queue_url:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Prepare server for update to add spot_termination_queue_url
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.aws.termination_handler_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"),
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
			)

			// Update to add spot_termination_queue_url
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.spot_termination_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"))
		})

		It("Update cluster - change spot_termination_queue_url", func() {
			// Prepare the server for initial creation:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.termination_handler_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
			)

			// Run the apply command with initial spot_termination_queue_url:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Prepare server for update to change spot_termination_queue_url
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.aws.termination_handler_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-updated-queue"),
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-updated-queue"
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-updated-queue"
						}
					}]`),
				),
			)

			// Update to change spot_termination_queue_url
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.us-west-1.amazonaws.com/123456789012/my-updated-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.spot_termination_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-updated-queue"))
		})

		It("Update cluster - remove spot_termination_queue_url", func() {
			// Prepare the server for initial creation with spot_termination_queue_url:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.termination_handler_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
			)

			// Run the apply command with initial spot_termination_queue_url:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Prepare server for update to remove spot_termination_queue_url
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route),
					VerifyJQ(`.aws.termination_handler_queue_url`, ""),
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
					VerifyRequest(http.MethodGet, cluster123Route),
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

			// Update to remove spot_termination_queue_url (attribute removed from config)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.spot_termination_queue_url`, nil))
		})

		It("Update fails - SQS URL region mismatch", func() {
			// Prepare the server for initial creation with spot_termination_queue_url:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.name`, "my-cluster"),
					VerifyJQ(`.cloud_provider.id`, "aws"),
					VerifyJQ(`.region.id`, "us-west-1"),
					VerifyJQ(`.product.id`, "rosa"),
					VerifyJQ(`.aws.termination_handler_queue_url`, "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"),
					RespondWithPatchedJSON(http.StatusCreated, template, `[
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
			)

			// Run the apply command with initial spot_termination_queue_url:
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Prepare server for update (GET to read current state)
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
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
							},
							"termination_handler_queue_url": "https://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
						}
					}]`),
				),
			)

			// Update to change spot_termination_queue_url to a different region (eu-west-1)
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.eu-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("spot termination queue URL region 'eu-west-1' does not match cluster region 'us-west-1'")
		})

		It("Plan fails - invalid SQS URL (not HTTPS)", func() {
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "http://sqs.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("Plan fails - invalid SQS URL (wrong host pattern)", func() {
			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://s3.us-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			Expect(Terraform.Apply()).NotTo(BeZero())
		})

		It("Apply fails - SQS URL region mismatch", func() {
			// Prepare the server for version check and POST (even though POST won't be reached):
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
			)

			Terraform.Source(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				spot_termination_queue_url = "https://sqs.eu-west-1.amazonaws.com/123456789012/my-spot-queue"
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("spot termination queue URL region 'eu-west-1' does not match cluster region 'us-west-1'")
		})
	})

	Context("Sensitive proxy attributes", func() {
		It("fails when an output exposes the data source http_proxy without sensitive = true", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					RespondWithPatchedJSON(http.StatusOK, template, `[
					{
					  "op": "add",
					  "path": "/proxy",
					  "value": {
						  "http_proxy": "http://proxy.example.com:3128",
						  "https_proxy": "https://proxy.example.com:3128"
					  }
					}]`),
				),
			)

			Terraform.Source(`
				data "rhcs_cluster_rosa_hcp" "my_cluster" {
					id = "123"
				}

				output "http_proxy" {
					value = data.rhcs_cluster_rosa_hcp.my_cluster.proxy.http_proxy
				}
			`)
			runOutput := Terraform.Run("plan")
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Output refers to sensitive values")
		})
	})

	Context("Day-2 AWS tags", func() {
		// clusterResponse renders the cluster with the given control-plane version and AWS tags.
		// clusterResponseWithAWS renders the cluster with the given control-plane version, AWS tags,
		// and extra AWS fields (a JSON fragment starting with a comma, or empty).
		clusterResponseWithAWS := func(rawVersion string, tags map[string]string, extraAWS string) http.HandlerFunc {
			tagsJSON, err := json.Marshal(tags)
			Expect(err).NotTo(HaveOccurred())
			return RespondWithPatchedJSON(http.StatusOK, template, fmt.Sprintf(`[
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
					},
					"tags": %s%s
				}
			},
			{
				"op": "replace",
				"path": "/version/raw_id",
				"value": "%s"
			}]`, tagsJSON, extraAWS, rawVersion))
		}
		// clusterResponse renders the cluster with the given control-plane version and AWS tags.
		clusterResponse := func(rawVersion string, tags map[string]string) http.HandlerFunc {
			return clusterResponseWithAWS(rawVersion, tags, "")
		}
		// refreshCluster expects the Read GET to request customer-only tags.
		refreshCluster := func(rawVersion string, tags map[string]string) http.HandlerFunc {
			return CombineHandlers(
				VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
				clusterResponse(rawVersion, tags),
			)
		}
		clusterSource := func(tags string) string {
			return fmt.Sprintf(`
			resource "rhcs_cluster_rosa_hcp" "my_cluster" {
				name           = "my-cluster"
				cloud_region   = "us-west-1"
				aws_account_id = "123456789012"
				aws_billing_account_id = "123456789012"
				%s
				sts = {
					operator_role_prefix = "test"
					role_arn = "",
					support_role_arn = "",
					instance_iam_roles = {
						worker_role_arn = "",
					}
				}
				aws_subnet_ids = [
					"id1", "id2", "id3"
				]
				availability_zones = [
					"us-west-1a",
					"us-west-1b",
					"us-west-1c",
				]
			}`, tags)
		}
		createdTags := map[string]string{"team": "platform", "old": "value"}
		createdTagsSource := `tags = {
					team = "platform"
					old  = "value"
				}`
		createClusterWithTags := func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					VerifyJQ(`.aws.tags.team`, "platform"),
					VerifyJQ(`.aws.tags.old`, "value"),
					clusterResponse("4.14.0", createdTags),
				),
			)
			Terraform.Source(clusterSource(createdTagsSource))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		}

		It("Updates and removes cluster tags on OpenShift 4.20 and later", func() {
			createClusterWithTags()

			// Replace tags: update one, add one with spaces, remove one.
			updatedTags := map[string]string{"team": "data", "Cost Center": "Finance Team"}
			TestServer.AppendHandlers(
				refreshCluster("4.20.1", createdTags),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"team":"platform","old":"value"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route, "fetchUserTagsOnly=true"),
					VerifyJQ(`.aws.tags | length`, 3),
					VerifyJQ(`.aws.tags.team`, "data"),
					VerifyJQ(`.aws.tags["Cost Center"]`, "Finance Team"),
					VerifyJQ(`.aws.tags | has("old")`, true),
					VerifyJQ(`.aws.tags.old == null`, true),
					clusterResponse("4.20.1", updatedTags),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					clusterResponse("4.20.1", updatedTags),
				),
			)
			Terraform.Source(clusterSource(`tags = {
					team = "data"
					"Cost Center" = "Finance Team"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags | length`, 2))
			Expect(resource).To(MatchJQ(`.attributes.tags.team`, "data"))
			Expect(resource).To(MatchJQ(`.attributes.tags["Cost Center"]`, "Finance Team"))

			// Removing the attribute removes all customer tags.
			TestServer.AppendHandlers(
				refreshCluster("4.20.1", updatedTags),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"team":"data","Cost Center":"Finance Team"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route, "fetchUserTagsOnly=true"),
					VerifyJQ(`.aws.tags | length`, 2),
					VerifyJQ(`[.aws.tags[]] | all(. == null)`, true),
					clusterResponse("4.20.1", nil),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					clusterResponse("4.20.1", nil),
				),
			)
			Terraform.Source(clusterSource(""))
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource = Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags`, nil))

			// A refresh with no tags on either side stays clean.
			TestServer.AppendHandlers(refreshCluster("4.20.1", nil))
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Detects out-of-band tag changes and reverts them on OpenShift 4.20 and later", func() {
			createClusterWithTags()

			// Unchanged tags produce an empty plan.
			TestServer.AppendHandlers(refreshCluster("4.20.1", createdTags))
			runOutput := Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())

			// Tags edited outside Terraform show up as drift.
			outOfBand := map[string]string{"team": "data", "added": "elsewhere"}
			TestServer.AppendHandlers(refreshCluster("4.20.1", outOfBand))
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(Equal(2))
			runOutput.VerifyOutputContainsSubstring("tags")

			// Apply restores the configured tags.
			TestServer.AppendHandlers(
				refreshCluster("4.20.1", outOfBand),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"team":"data","added":"elsewhere"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route, "fetchUserTagsOnly=true"),
					VerifyJQ(`.aws.tags | length`, 3),
					VerifyJQ(`.aws.tags.team`, "platform"),
					VerifyJQ(`.aws.tags.old`, "value"),
					VerifyJQ(`.aws.tags | has("added")`, true),
					VerifyJQ(`.aws.tags.added == null`, true),
					clusterResponse("4.20.1", createdTags),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					clusterResponse("4.20.1", createdTags),
				),
			)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags.team`, "platform"))
			Expect(resource).To(MatchJQ(`.attributes.tags.old`, "value"))
		})

		It("Keeps configured empty tags without drift", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					clusterResponse("4.14.0", nil),
				),
			)
			Terraform.Source(clusterSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			TestServer.AppendHandlers(refreshCluster("4.20.1", nil))
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})

		createClusterWithoutTags := func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					clusterResponse("4.14.0", nil),
				),
			)
			Terraform.Source(clusterSource(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		}
		unmanagedTags := map[string]string{"added": "elsewhere"}

		It("Removes unmanaged tags when the configuration starts managing an empty tag set", func() {
			createClusterWithoutTags()

			TestServer.AppendHandlers(
				refreshCluster("4.20.1", unmanagedTags),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"added":"elsewhere"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route, "fetchUserTagsOnly=true"),
					VerifyJQ(`.aws.tags | length`, 1),
					VerifyJQ(`.aws.tags | has("added")`, true),
					VerifyJQ(`.aws.tags.added == null`, true),
					clusterResponse("4.20.1", nil),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					clusterResponse("4.20.1", nil),
				),
			)
			Terraform.Source(clusterSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags | length`, 0))

			TestServer.AppendHandlers(refreshCluster("4.20.1", nil))
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Removes unmanaged tags when an empty tag set is adopted alongside another change", func() {
			createClusterWithoutTags()

			principals := `, "additional_allowed_principals": ["arn:aws:iam::123456789012:role/allowed"]`
			TestServer.AppendHandlers(
				refreshCluster("4.20.1", unmanagedTags),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"added":"elsewhere"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPatch, cluster123Route, "fetchUserTagsOnly=true"),
					VerifyJQ(`.aws.additional_allowed_principals[0]`, "arn:aws:iam::123456789012:role/allowed"),
					VerifyJQ(`.aws.tags | length`, 1),
					VerifyJQ(`.aws.tags.added == null`, true),
					clusterResponseWithAWS("4.20.1", nil, principals),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					clusterResponseWithAWS("4.20.1", nil, principals),
				),
			)
			Terraform.Source(clusterSource(`tags = {}
				aws_additional_allowed_principals = ["arn:aws:iam::123456789012:role/allowed"]`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags | length`, 0))
			Expect(resource).To(MatchJQ(`.attributes.aws_additional_allowed_principals[0]`,
				"arn:aws:iam::123456789012:role/allowed"))
		})

		It("Adopts matching tags without an edit on clusters older than 4.20", func() {
			createClusterWithoutTags()

			TestServer.AppendHandlers(
				refreshCluster("4.19.12", map[string]string{"team": "platform"}),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"team":"platform"}}}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route),
					clusterResponse("4.19.12", map[string]string{"team": "platform"}),
				),
			)
			Terraform.Source(clusterSource(`tags = {
					team = "platform"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags.team`, "platform"))
		})

		It("Rejects adopting different tags on clusters older than 4.20", func() {
			createClusterWithoutTags()

			TestServer.AppendHandlers(
				refreshCluster("4.19.12", map[string]string{"team": "platform"}),
				CombineHandlers(
					VerifyRequest(http.MethodGet, cluster123Route, "fetchUserTagsOnly=true"),
					RespondWithJSON(http.StatusOK, `{"aws":{"tags":{"team":"platform"}}}`),
				),
			)
			Terraform.Source(clusterSource(`tags = {}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("editing AWS tags requires OpenShift version 4.20.0 or greater")
		})

		It("Keeps detecting drift after all managed tags are removed outside Terraform", func() {
			createClusterWithTags()

			// All managed tags removed externally, persisted with a refresh-only apply.
			TestServer.AppendHandlers(refreshCluster("4.20.1", nil))
			runOutput := Terraform.Run("apply", "-refresh-only", "-auto-approve")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags | length`, 0))

			// Tags added externally again are still reported.
			TestServer.AppendHandlers(refreshCluster("4.20.1", map[string]string{"added": "elsewhere"}))
			runOutput = Terraform.Run("plan", "-refresh-only", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(Equal(2))
		})

		It("Does not detect tag drift before OpenShift 4.20", func() {
			createClusterWithTags()

			TestServer.AppendHandlers(refreshCluster("4.19.12", map[string]string{"team": "data"}))
			runOutput := Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags.team`, "platform"))
		})

		It("Leaves tags unmanaged on import", func() {
			TestServer.AppendHandlers(refreshCluster("4.20.1", map[string]string{"team": "platform"}))
			Terraform.Source(`resource "rhcs_cluster_rosa_hcp" "my_cluster" {}`)
			runOutput := Terraform.Import("rhcs_cluster_rosa_hcp.my_cluster", "123")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags`, nil))
		})

		It("Does not manage tags when the configuration omits them", func() {
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, versionListPage),
				),
				CombineHandlers(
					VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters"),
					clusterResponse("4.14.0", nil),
				),
			)
			Terraform.Source(clusterSource(""))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Tags added outside Terraform are neither reported nor removed.
			TestServer.AppendHandlers(refreshCluster("4.20.1", map[string]string{"added": "elsewhere"}))
			runOutput = Terraform.Run("plan", "-detailed-exitcode")
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags`, nil))
		})

		It("Reports customer tags in the data source", func() {
			TestServer.AppendHandlers(refreshCluster("4.19.12", map[string]string{"team": "platform"}))
			Terraform.Source(`data "rhcs_cluster_rosa_hcp" "my_cluster" {
				id = "123"
			}`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_cluster_rosa_hcp", "my_cluster")
			Expect(resource).To(MatchJQ(`.attributes.tags.team`, "platform"))
		})

		It("Fails to update cluster tags before OpenShift 4.20", func() {
			createClusterWithTags()

			TestServer.AppendHandlers(refreshCluster("4.19.12", createdTags))
			Terraform.Source(clusterSource(`tags = {
					team = "data"
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("editing AWS tags requires OpenShift version 4.20.0 or greater")
		})

		It("Fails to update cluster tags with an empty value", func() {
			createClusterWithTags()

			TestServer.AppendHandlers(refreshCluster("4.20.1", createdTags))
			Terraform.Source(clusterSource(`tags = {
					team = ""
				}`))
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("AWS tag value for key 'team' cannot be empty")
		})
	})
})
