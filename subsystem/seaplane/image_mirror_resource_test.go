// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"encoding/json"
	"net/http"

	. "github.com/onsi/ginkgo/v2/dsl/core"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/ghttp"

	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

var _ = Describe("rhcs_image_mirror_seaplane", func() {
	const (
		clusterName = "cluster-a"
		mirrorID    = "mirror-a"
		source      = "registry.example.com/team/app"
		mirrorHost  = "mirror.example.com/team/app"
		otherMirror = "other.example.com/team/app"
	)

	view := func(mirrors []string, lastUpdate string) string {
		encoded, err := json.Marshal(map[string]any{
			"id":                  mirrorID,
			"type":                "digest",
			"source":              source,
			"mirrors":             mirrors,
			"creationTimestamp":   "2026-12-03T10:00:00Z",
			"lastUpdateTimestamp": lastUpdate,
		})
		Expect(err).NotTo(HaveOccurred())
		return string(encoded)
	}
	createdView := view([]string{mirrorHost}, "2026-12-03T10:00:00Z")
	updatedView := view([]string{otherMirror}, "2026-12-03T10:05:00Z")
	header := http.Header{"Content-Type": []string{"application/json"}}

	collectionPath := "/api/v0/clusters/" + clusterName + "/image_mirrors"
	entryPath := collectionPath + "/" + mirrorID

	config := func(serverURL, mirrors string) string {
		return `
			provider "rhcs" {
				alias          = "sp"
				seaplane_url   = "` + serverURL + `"
				aws_account_id = "123456789012"
				aws_region     = "us-east-1"
			}

			resource "rhcs_image_mirror_seaplane" "test" {
				provider     = rhcs.sp
				cluster_name = "` + clusterName + `"
				id           = "` + mirrorID + `"
				source       = "` + source + `"
				mirrors      = [` + mirrors + `]
			}
		`
	}

	It("creates, updates, refreshes, and deletes an image mirror", func() {
		server := NewServer()
		DeferCleanup(server.Close)

		server.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodPost, collectionPath),
				func(_ http.ResponseWriter, req *http.Request) {
					var body struct {
						ID      string   `json:"id"`
						Type    string   `json:"type"`
						Source  string   `json:"source"`
						Mirrors []string `json:"mirrors"`
					}
					Expect(json.NewDecoder(req.Body).Decode(&body)).To(Succeed())
					Expect(body.ID).To(Equal(mirrorID))
					Expect(body.Type).To(Equal("digest"))
					Expect(body.Source).To(Equal(source))
					Expect(body.Mirrors).To(Equal([]string{mirrorHost}))
				},
				RespondWith(http.StatusCreated, createdView, header),
			),
		)

		Terraform.Source(config(server.URL(), `"`+mirrorHost+`"`))
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())
		stateResource := Terraform.Resource("rhcs_image_mirror_seaplane", "test")
		Expect(stateResource).To(matchJQ(".attributes.cluster_name", clusterName))
		Expect(stateResource).To(matchJQ(".attributes.id", mirrorID))
		Expect(stateResource).To(matchJQ(".attributes.type", "digest"))
		Expect(stateResource).To(matchJQ(".attributes.source", source))
		Expect(stateResource).To(matchJQ(`.attributes.mirrors[0]`, mirrorHost))
		Expect(stateResource).To(matchJQ(".attributes.creation_timestamp", "2026-12-03T10:00:00Z"))

		Terraform.Source(config(server.URL(), `"`+otherMirror+`"`))
		server.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, entryPath),
				RespondWith(http.StatusOK, createdView, header),
			),
			CombineHandlers(
				VerifyRequest(http.MethodPatch, entryPath),
				func(_ http.ResponseWriter, req *http.Request) {
					var body map[string]any
					Expect(json.NewDecoder(req.Body).Decode(&body)).To(Succeed())
					Expect(body).To(HaveKeyWithValue("mirrors", []any{otherMirror}))
					Expect(body).NotTo(HaveKey("id"))
					Expect(body).NotTo(HaveKey("source"))
				},
				RespondWith(http.StatusOK, updatedView, header),
			),
		)
		runOutput = Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())
		stateResource = Terraform.Resource("rhcs_image_mirror_seaplane", "test")
		Expect(stateResource).To(matchJQ(`.attributes.mirrors[0]`, otherMirror))
		Expect(stateResource).To(matchJQ(".attributes.last_update_timestamp", "2026-12-03T10:05:00Z"))

		server.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, entryPath),
				RespondWith(http.StatusOK, updatedView, header),
			),
			CombineHandlers(
				VerifyRequest(http.MethodDelete, entryPath),
				RespondWith(http.StatusNoContent, nil, header),
			),
		)
		runOutput = Terraform.Destroy()
		Expect(runOutput.ExitCode).To(BeZero())
	})

	It("imports by cluster_name/mirror_id", func() {
		server := NewServer()
		DeferCleanup(server.Close)

		server.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, entryPath),
				RespondWith(http.StatusOK, createdView, header),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, entryPath),
				RespondWith(http.StatusOK, createdView, header),
			),
		)

		Terraform.Source(config(server.URL(), `"`+mirrorHost+`"`))
		runOutput := Terraform.Import("rhcs_image_mirror_seaplane.test", clusterName+"/"+mirrorID)
		Expect(runOutput.ExitCode).To(BeZero())
		stateResource := Terraform.Resource("rhcs_image_mirror_seaplane", "test")
		Expect(stateResource).To(matchJQ(".attributes.cluster_name", clusterName))
		Expect(stateResource).To(matchJQ(".attributes.id", mirrorID))
		Expect(stateResource).To(matchJQ(".attributes.type", "digest"))
		Expect(stateResource).To(matchJQ(".attributes.source", source))
	})

	It("lists image mirrors through the data source", func() {
		server := NewServer()
		DeferCleanup(server.Close)

		server.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, collectionPath),
				RespondWith(http.StatusOK,
					`{"kind":"ImageMirrorList","total":1,"items":[`+createdView+`]}`, header),
			),
		)

		Terraform.Source(`
			provider "rhcs" {
				alias          = "sp"
				seaplane_url   = "` + server.URL() + `"
				aws_account_id = "123456789012"
				aws_region     = "us-east-1"
			}

			data "rhcs_image_mirrors_seaplane" "list" {
				provider     = rhcs.sp
				cluster_name = "` + clusterName + `"
			}
		`)

		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())
		dataSource := Terraform.Resource("rhcs_image_mirrors_seaplane", "list")
		Expect(dataSource).To(matchJQ(".attributes.cluster_name", clusterName))
		Expect(dataSource).To(matchJQ(`.attributes.image_mirrors[0].id`, mirrorID))
		Expect(dataSource).To(matchJQ(`.attributes.image_mirrors[0].type`, "digest"))
		Expect(dataSource).To(matchJQ(`.attributes.image_mirrors[0].mirrors[0]`, mirrorHost))
	})

	It("rejects an invalid mirror id at plan time", func() {
		Terraform.Source(`
			provider "rhcs" {
				alias          = "sp"
				seaplane_url   = "https://example.com"
				aws_account_id = "123456789012"
				aws_region     = "us-east-1"
			}

			resource "rhcs_image_mirror_seaplane" "test" {
				provider     = rhcs.sp
				cluster_name = "cluster-a"
				id           = "Mirror-A"
				source       = "registry.example.com/team/app"
				mirrors      = ["mirror.example.com/team/app"]
			}
		`)

		runOutput := Terraform.Run("plan", "-no-color")
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("must be lowercase alphanumeric")
	})

	It("rejects an unsupported type at plan time", func() {
		Terraform.Source(`
			provider "rhcs" {
				alias          = "sp"
				seaplane_url   = "https://example.com"
				aws_account_id = "123456789012"
				aws_region     = "us-east-1"
			}

			resource "rhcs_image_mirror_seaplane" "test" {
				provider     = rhcs.sp
				cluster_name = "cluster-a"
				id           = "mirror-a"
				type         = "tag"
				source       = "registry.example.com/team/app"
				mirrors      = ["mirror.example.com/team/app"]
			}
		`)

		runOutput := Terraform.Run("plan", "-no-color")
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("value must be one of")
	})

	It("returns an actionable error without Seaplane configuration", func() {
		Terraform.Source(`
			resource "rhcs_image_mirror_seaplane" "test" {
				cluster_name = "cluster-a"
				id           = "mirror-a"
				source       = "registry.example.com/team/app"
				mirrors      = ["mirror.example.com/team/app"]
			}
		`)

		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("seaplane_url")
	})
})
