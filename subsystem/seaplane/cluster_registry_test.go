// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/ghttp"

	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

func registryClusterResponse(image map[string]any, certificates map[string]string) string {
	var cluster map[string]any
	Expect(json.Unmarshal([]byte(seaplaneClusterProxyResponse("", "", "")), &cluster)).To(Succeed())
	spec := cluster["spec"].(map[string]any)
	spec["registryAdditionalTrustedCA"] = certificates
	spec["hostedCluster"].(map[string]any)["configuration"] = map[string]any{"image": image}
	encoded, err := json.Marshal(cluster)
	Expect(err).NotTo(HaveOccurred())
	return string(encoded)
}

func registryClusterConfig(url string, image map[string]any, certificates map[string]string) string {
	attributes := ""
	sources := image["registrySources"].(map[string]any)
	for _, field := range []struct{ tf, api string }{
		{"allowed_registries", "allowedRegistries"},
		{"blocked_registries", "blockedRegistries"},
		{"insecure_registries", "insecureRegistries"},
	} {
		if value, ok := sources[field.api]; ok {
			encoded, err := json.Marshal(value)
			Expect(err).NotTo(HaveOccurred())
			attributes += fmt.Sprintf("\n%s = %s\n", field.tf, encoded)
		}
	}
	locations, err := json.Marshal(image["allowedRegistriesForImport"])
	Expect(err).NotTo(HaveOccurred())
	certs, err := json.Marshal(certificates)
	Expect(err).NotTo(HaveOccurred())
	attributes += fmt.Sprintf("\nallowed_registries_for_import = %q\nregistry_additional_trusted_ca = %s\n", string(locations), certs)
	source := seaplaneClusterTerraformConfig(url, "", "", "", false)
	return strings.Replace(source, `operator_roles_prefix = "my-cluster"`, `operator_roles_prefix = "my-cluster"`+attributes, 1)
}

var _ = Describe("Seaplane registry passthrough", func() {
	It("rejects cluster attributes removed from the public API SDK", func() {
		source := seaplaneClusterTerraformConfig("https://example.com", "", "", "", false)
		Terraform.Source(strings.Replace(source, `operator_roles_prefix = "my-cluster"`, "operator_roles_prefix = \"my-cluster\"\nmax_pods = 100", 1))
		result := Terraform.Run("plan")
		Expect(result.ExitCode).NotTo(BeZero())
		result.VerifyErrorContainsSubstring("Unsupported argument")
		result.VerifyErrorContainsSubstring("max_pods")
	})

	It("passes registry configuration through create, refresh, and an in-place update", func() {
		server := NewServer()
		DeferCleanup(server.Close)
		header := http.Header{"Content-Type": []string{"application/json"}}
		certificates := map[string]string{"registry.example.com:5000": "test CA bundle"}
		image := map[string]any{
			"registrySources": map[string]any{
				"blockedRegistries":  []string{"blocked.example.com"},
				"insecureRegistries": []string{"insecure.example.com:5000"},
			},
			"allowedRegistriesForImport": []map[string]any{
				{"domainName": "registry.example.com:5000", "insecure": true},
				{"domainName": "secure.example.com"},
			},
		}
		response := registryClusterResponse(image, certificates)
		verifyPayload := func(expectedImage map[string]any, expectedCertificates map[string]string) http.HandlerFunc {
			return func(_ http.ResponseWriter, request *http.Request) {
				var actual map[string]any
				Expect(json.NewDecoder(request.Body).Decode(&actual)).To(Succeed())
				var expected map[string]any
				Expect(json.Unmarshal([]byte(registryClusterResponse(expectedImage, expectedCertificates)), &expected)).To(Succeed())
				expectSeaplaneJSONSubset(actual["spec"], expected["spec"], "spec")
			}
		}
		server.RouteToHandler(http.MethodGet, "/api/v0/clusters/my-cluster", RespondWith(http.StatusOK, response, header))
		server.AppendHandlers(CombineHandlers(
			VerifyRequest(http.MethodPost, "/api/v0/clusters"),
			verifyPayload(image, certificates),
			RespondWith(http.StatusCreated, response, header),
		))
		Terraform.Source(registryClusterConfig(server.URL(), image, certificates))
		Expect(Terraform.Apply().ExitCode).To(BeZero())
		Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
		state := Terraform.Run("show", "-json")
		Expect(state.ExitCode).To(BeZero())
		state.VerifyOutputContainsSubstring(`"blocked_registries":["blocked.example.com"]`)
		state.VerifyOutputContainsSubstring(`"registry_additional_trusted_ca":{"registry.example.com:5000":"test CA bundle"}`)

		By("updating the lists, import locations, and CA content without replacing the cluster")
		updatedImage := map[string]any{
			"registrySources": map[string]any{
				"blockedRegistries":  []string{"other.example.com"},
				"insecureRegistries": []string{"other-insecure.example.com:5000"},
			},
			"allowedRegistriesForImport": []map[string]any{{"domainName": "other-import.example.com"}},
		}
		updatedCertificates := map[string]string{"registry.example.com:5000": "updated test CA bundle"}
		updated := registryClusterResponse(updatedImage, updatedCertificates)
		server.AppendHandlers(CombineHandlers(
			VerifyRequest(http.MethodPut, "/api/v0/clusters/my-cluster"),
			verifyPayload(updatedImage, updatedCertificates),
			RespondWith(http.StatusOK, updated, header),
		))
		Terraform.Source(registryClusterConfig(server.URL(), updatedImage, updatedCertificates))
		plan := Terraform.Run("plan", "-detailed-exitcode")
		Expect(plan.ExitCode).To(Equal(2))
		plan.VerifyOutputContainsSubstring("0 to add, 1 to change, 0 to destroy")
		Expect(Terraform.Apply().ExitCode).To(BeZero())
		server.RouteToHandler(http.MethodGet, "/api/v0/clusters/my-cluster", RespondWith(http.StatusOK, updated, header))
		Expect(Terraform.Run("plan", "-detailed-exitcode").ExitCode).To(BeZero())
	})

	It("surfaces registry validation errors from the Platform API", func() {
		server := NewServer()
		DeferCleanup(server.Close)
		server.AppendHandlers(CombineHandlers(
			VerifyRequest(http.MethodPost, "/api/v0/clusters"),
			RespondWith(http.StatusBadRequest,
				`{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"Invalid","message":"cannot specify both allowedRegistries and blockedRegistries","code":400}`,
				http.Header{"Content-Type": []string{"application/json"}}),
		))
		image := map[string]any{
			"registrySources": map[string]any{
				"allowedRegistries": []string{"allowed.example.com"},
				"blockedRegistries": []string{"blocked.example.com"},
			},
			"allowedRegistriesForImport": []any{},
		}
		Terraform.Source(registryClusterConfig(server.URL(), image, map[string]string{}))
		result := Terraform.Apply()
		result.VerifyErrorContainsSubstring("cannot specify both allowedRegistries")
	})
})
