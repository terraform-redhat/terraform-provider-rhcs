// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package cms

import (
	"net/http"

	. "github.com/onsi/ginkgo/v2"                      // nolint
	. "github.com/onsi/gomega"                         // nolint
	. "github.com/onsi/gomega/ghttp"                   // nolint
	. "github.com/openshift-online/ocm-sdk-go/testing" // nolint

	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

// mixedMajorVersions holds 4.x and 5.x versions at the same minor versions, so that a
// selection comparing only minor versions would cross the major version boundary.
var mixedMajorVersions = []VersionUpgrades{
	{Version: "4.19.5", AvailableUpgrades: []string{"4.19.6", "4.19.7", "4.20.0"}},
	{Version: "4.20.1", AvailableUpgrades: []string{"4.20.2", "5.20.0"}},
	{Version: "5.19.0", AvailableUpgrades: []string{"5.19.1"}},
	{Version: "5.20.0", AvailableUpgrades: []string{"5.20.1"}},
}

// mixedMajorVersionsResponse is the OCM answer that mixedMajorVersions mirrors.
const mixedMajorVersionsResponse = `{
  "kind": "VersionList",
  "page": 1,
  "size": 4,
  "total": 4,
  "items": [
    {
      "kind": "Version",
      "id": "openshift-v4.19.5",
      "raw_id": "4.19.5",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["4.19.6", "4.19.7", "4.20.0"]
    },
    {
      "kind": "Version",
      "id": "openshift-v4.20.1",
      "raw_id": "4.20.1",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["4.20.2", "5.20.0"]
    },
    {
      "kind": "Version",
      "id": "openshift-v5.19.0",
      "raw_id": "5.19.0",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["5.19.1"]
    },
    {
      "kind": "Version",
      "id": "openshift-v5.20.0",
      "raw_id": "5.20.0",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["5.20.1"]
    }
  ]
}`

var _ = Describe("CMS Z-stream upgrade edge", func() {
	Context("SelectZStreamUpgradePair", func() {
		It("keeps the edge on the constrained major version", func() {
			pair, err := SelectZStreamUpgradePair(mixedMajorVersions, "4")

			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}))
		})

		It("keeps the edge on the constrained minor version", func() {
			pair, err := SelectZStreamUpgradePair(mixedMajorVersions, "4.19")

			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "4.19.5", Target: "4.19.7"}))
		})

		It("selects a newer major version when it is the constrained one", func() {
			pair, err := SelectZStreamUpgradePair(mixedMajorVersions, "5")

			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "5.20.0", Target: "5.20.1"}))
		})

		It("selects the newest eligible version when unconstrained", func() {
			pair, err := SelectZStreamUpgradePair(mixedMajorVersions, "")

			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "5.20.0", Target: "5.20.1"}))
		})

		It("takes the newest target whatever order OCM reports", func() {
			versions := []VersionUpgrades{
				{Version: "4.19.5", AvailableUpgrades: []string{"4.19.8", "4.19.6", "4.19.7"}},
			}

			pair, err := SelectZStreamUpgradePair(versions, "4")

			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "4.19.5", Target: "4.19.8"}))
		})

		It("rejects an upgrade that only shares the minor version", func() {
			versions := []VersionUpgrades{
				{Version: "4.20.1", AvailableUpgrades: []string{"5.20.0"}},
			}

			_, err := SelectZStreamUpgradePair(versions, "4")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("eligible Z-stream upgrade"))
			Expect(err.Error()).To(ContainSubstring("major version 4"))
		})

		It("rejects an upgrade that is not newer", func() {
			versions := []VersionUpgrades{
				{Version: "4.19.5", AvailableUpgrades: []string{"4.19.5", "4.19.4", "4.20.1"}},
			}

			_, err := SelectZStreamUpgradePair(versions, "4")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("newer patch version"))
		})

		It("rejects a pre-release on either end of the edge", func() {
			versions := []VersionUpgrades{
				{Version: "4.19.0-rc.1", AvailableUpgrades: []string{"4.19.0", "4.19.1"}},
				{Version: "4.19.5", AvailableUpgrades: []string{"4.19.6-rc.0"}},
			}

			_, err := SelectZStreamUpgradePair(versions, "4")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("released versions"))
		})

		It("fails when no version carries the constrained major version", func() {
			_, err := SelectZStreamUpgradePair(mixedMajorVersions, "6")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("major version 6"))
		})

		It("fails on an empty version list", func() {
			_, err := SelectZStreamUpgradePair(nil, "4")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("none of the 0 candidate versions"))
		})

		It("skips versions that are not valid semantic versions", func() {
			versions := []VersionUpgrades{
				{Version: "not-a-version", AvailableUpgrades: []string{"4.19.6"}},
				{Version: "4.19.5", AvailableUpgrades: []string{"also-not-a-version", "4.19.6"}},
			}

			pair, err := SelectZStreamUpgradePair(versions, "4")

			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "4.19.5", Target: "4.19.6"}))
		})

		DescribeTable("rejects an invalid version constraint",
			func(constraint string) {
				_, err := SelectZStreamUpgradePair(mixedMajorVersions, constraint)

				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("invalid version constraint"))
			},
			Entry("patch version included", "4.19.5"),
			Entry("not a number", "four"),
			Entry("signed", "+4"),
			Entry("negative", "-4"),
			Entry("blank", " "),
			Entry("trailing separator", "4."),
		)
	})

	Context("ZStreamUpgradePair.Validate", func() {
		It("accepts a Z-stream upgrade edge", func() {
			Expect(ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}.Validate()).To(Succeed())
		})

		DescribeTable("rejects an edge that is not a Z-stream upgrade",
			func(pair ZStreamUpgradePair, expected string) {
				err := pair.Validate()

				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring(expected))
			},
			Entry("Y-stream", ZStreamUpgradePair{Source: "4.20.1", Target: "4.21.0"},
				"is not a Z-stream upgrade edge"),
			Entry("other major version", ZStreamUpgradePair{Source: "4.20.1", Target: "5.20.2"},
				"is not a Z-stream upgrade edge"),
			Entry("downgrade", ZStreamUpgradePair{Source: "4.20.2", Target: "4.20.1"},
				"is not a Z-stream upgrade edge"),
			Entry("pre-release target", ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2-rc.0"},
				"is not a Z-stream upgrade edge"),
			Entry("source is not a version", ZStreamUpgradePair{Source: "", Target: "4.20.2"},
				"is not a valid version"),
			Entry("target is not a version", ZStreamUpgradePair{Source: "4.20.1", Target: ""},
				"is not a valid version"),
		)
	})

	Context("MatchesVersionConstraint", func() {
		DescribeTable("checks a version against a constraint",
			func(version string, constraint string, expected bool) {
				matches, err := MatchesVersionConstraint(version, constraint)

				Expect(err).ToNot(HaveOccurred())
				Expect(matches).To(Equal(expected))
			},
			Entry("unconstrained", "5.20.0", "", true),
			Entry("matching major version", "4.20.1", "4", true),
			Entry("other major version", "5.20.1", "4", false),
			Entry("matching minor version", "4.19.5", "4.19", true),
			Entry("other minor version", "4.20.1", "4.19", false),
		)

		It("fails on a version that is not a semantic version", func() {
			_, err := MatchesVersionConstraint("not-a-version", "4")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("is not a valid version"))
		})

		It("fails on an invalid constraint", func() {
			_, err := MatchesVersionConstraint("4.20.1", "4.19.5")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("invalid version constraint"))
		})
	})

	Context("GetZStreamUpgradePair", func() {
		It("resolves an edge on the constrained major version", func() {
			By("Prepare the server")
			var search string
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					func(_ http.ResponseWriter, request *http.Request) {
						search = request.URL.Query().Get("search")
					},
					RespondWithJSON(http.StatusOK, mixedMajorVersionsResponse),
				),
			)

			By("Resolve the edge")
			pair, err := GetZStreamUpgradePair(connection, "stable", "4", true, false)

			By("Check the edge and the applied filters")
			Expect(err).ToNot(HaveOccurred())
			Expect(pair).To(Equal(ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}))
			Expect(search).To(ContainSubstring("enabled='t'"))
			Expect(search).To(ContainSubstring("channel_group='stable'"))
			Expect(search).To(ContainSubstring("available_upgrades != ''"))
			Expect(search).To(ContainSubstring("rosa_enabled='t'"))
			Expect(search).ToNot(ContainSubstring("hosted_control_plane_enabled"))
		})

		It("applies the hosted control plane filter when it is required", func() {
			By("Prepare the server")
			var search string
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					func(_ http.ResponseWriter, request *http.Request) {
						search = request.URL.Query().Get("search")
					},
					RespondWithJSON(http.StatusOK, mixedMajorVersionsResponse),
				),
			)

			By("Resolve the edge")
			_, err := GetZStreamUpgradePair(connection, "stable", "4", true, true)

			Expect(err).ToNot(HaveOccurred())
			Expect(search).To(ContainSubstring("hosted_control_plane_enabled='t'"))
		})

		It("fails when no version offers an eligible edge", func() {
			By("Prepare the server")
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/versions"),
					RespondWithJSON(http.StatusOK, mixedMajorVersionsResponse),
				),
			)

			By("Resolve the edge")
			_, err := GetZStreamUpgradePair(connection, "stable", "6", true, false)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("major version 6"))
		})

		It("fails without calling OCM when the constraint is invalid", func() {
			_, err := GetZStreamUpgradePair(connection, "stable", "4.19.5", true, false)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("invalid version constraint"))
			Expect(TestServer.ReceivedRequests()).To(BeEmpty())
		})

		It("fails when the version data cannot be retrieved", func() {
			By("Prepare the server")
			// The SDK retries a server error, so route every attempt to the same response.
			TestServer.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/versions",
				RespondWithJSON(http.StatusInternalServerError, `{
				  "kind":"Error",
				  "id":"500",
				  "href":"/api/clusters_mgmt/v1/errors/500",
				  "code":"CLUSTERS-MGMT-500",
				  "reason":"Internal Server Error"
				}`),
			)

			By("Resolve the edge")
			_, err := GetZStreamUpgradePair(connection, "stable", "4", true, false)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("Internal Server Error"))
		})
	})
})
