// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"net/http"
	"strings"

	. "github.com/onsi/ginkgo/v2/dsl/core"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/ghttp"

	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

var _ = Describe("rhcs_seaplane_operator_roles", func() {
	const (
		prefix    = "sp-subsys"
		issuerURL = "https://oidc.example.com/abc123"
	)

	jsonHeader := http.Header{"Content-Type": []string{"application/json"}}

	// discoveryResponse wraps discovery documents in the list envelope. The
	// resource fetches via RoleDiscoveries().List, rewritten by the clientset
	// transport to /api/v0/seaplane_discovery/role_policy_mapping.
	discoveryResponse := func(items ...string) string {
		return `{"kind":"RoleDiscoveryList","apiVersion":"seaplane.io/v1alpha1",` +
			`"metadata":{},"items":[` + strings.Join(items, ",") + `]}`
	}

	roleDiscoveryItem := func(version, roles string) string {
		return `{"kind":"RoleDiscovery","apiVersion":"seaplane.io/v1alpha1",` +
			`"metadata":{"name":"operator-roles"},` +
			`"spec":{"version":"` + version + `","roles":[` + roles + `]}}`
	}

	// fullRoleSet carries two operator roles, the worker role, and an
	// installer role. The resource must create three roles and skip the
	// installer, mirroring the rosa CLI behaviour.
	fullRoleSet := roleDiscoveryItem("0.3.1", strings.Join([]string{
		`{"name":"ingress","kind":"OperatorRole",` +
			`"serviceAccounts":["system:serviceaccount:openshift-ingress-operator:ingress-operator"],` +
			`"managedPolicyArns":["arn:aws:iam::aws:policy/service-role/ROSAIngressOperatorPolicy"],` +
			`"description":"Ingress operator"}`,
		`{"name":"cloud-controller-manager","kind":"OperatorRole",` +
			`"serviceAccounts":["system:serviceaccount:kube-system:kube-controller-manager"],` +
			`"managedPolicyArns":["arn:aws:iam::aws:policy/service-role/ROSAKubeControllerPolicy"]}`,
		`{"name":"ROSA-Worker-Role","kind":"WorkerRole",` +
			`"managedPolicyArns":["arn:aws:iam::aws:policy/service-role/ROSAWorkerInstancePolicy"]}`,
		`{"name":"rosa-installer","kind":"InstallerRole",` +
			`"serviceAccounts":["system:serviceaccount:kube-system:installer"],` +
			`"managedPolicyArns":["arn:aws:iam::aws:policy/service-role/ROSAInstallerPolicy"]}`,
	}, ","))
	tfSource := func(serverURL string) string {
		return `
			provider "rhcs" {
				alias          = "sp"
				seaplane_url   = "` + serverURL + `"
				aws_account_id = "123456789012"
				aws_region     = "us-east-1"
			}

			resource "rhcs_seaplane_operator_roles" "test" {
				provider              = rhcs.sp
				operator_roles_prefix = "` + prefix + `"
				oidc_issuer_url       = "` + issuerURL + `"
			}
		`
	}

	routeDiscovery := func(server *Server, body string) {
		server.RouteToHandler(http.MethodGet, "/api/v0/seaplane_discovery/role_policy_mapping",
			RespondWith(http.StatusOK, body, jsonHeader))
	}

	It("creates the role set from discovery, filtering installer roles", func() {
		server := NewServer()
		DeferCleanup(server.Close)
		routeDiscovery(server, discoveryResponse(fullRoleSet))

		Terraform.Source(tfSource(server.URL()))

		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		state := Terraform.Resource("rhcs_seaplane_operator_roles", "test")
		Expect(state).To(matchJQ(".attributes.id", prefix))
		Expect(state).To(matchJQ(".attributes.account_id", "123456789012"))
		Expect(state).To(matchJQ(".attributes.partition", "aws"))
		Expect(state).To(matchJQ(".attributes.definition_version", "0.3.1"))
		// Installer role filtered out: 3 roles, not 4.
		Expect(state).To(matchJQ(".attributes.roles | length == 3", true))
		Expect(state).To(matchJQ(`.attributes.roles | all(.name != "`+prefix+`-rosa-installer")`, true))
		// Operator role: web-identity trust bound to the issuer and subject.
		Expect(state).To(matchJQ(".attributes.roles[0].name", prefix+"-ingress"))
		Expect(state).To(matchJQ(".attributes.roles[0].arn", "arn:aws:iam::123456789012:role/"+prefix+"-ingress"))
		Expect(state).To(matchJQ(".attributes.roles[0].is_worker_role", false))
		Expect(state).To(matchJQ(`.attributes.roles[0].trust_policy | contains("oidc-provider/oidc.example.com/abc123")`, true))
		Expect(state).To(matchJQ(`.attributes.roles[0].trust_policy | contains("system:serviceaccount:openshift-ingress-operator:ingress-operator")`, true))
		// Worker role: EC2 trust and the instance profile sharing its name.
		Expect(state).To(matchJQ(".attributes.roles[2].name", prefix+"-ROSA-Worker-Role"))
		Expect(state).To(matchJQ(".attributes.roles[2].is_worker_role", true))
		Expect(state).To(matchJQ(`.attributes.roles[2].trust_policy | contains("ec2.amazonaws.com")`, true))
		Expect(state).To(matchJQ(".attributes.instance_profile_name", prefix+"-ROSA-Worker-Role"))

		// Refresh reconciles in the fake (re-materializing the roles in the
		// new provider process) and produces a clean re-plan.
		planOutput := Terraform.Run("plan", "-detailed-exitcode")
		Expect(planOutput.ExitCode).To(BeZero(), "expected no-op plan after create")

		runOutput = Terraform.Destroy()
		Expect(runOutput.ExitCode).To(BeZero())
	})

	It("fails when the discovery document carries no operator or worker roles", func() {
		server := NewServer()
		DeferCleanup(server.Close)
		installerOnly := roleDiscoveryItem("0.3.1",
			`{"name":"rosa-installer","kind":"InstallerRole",`+
				`"serviceAccounts":["system:serviceaccount:kube-system:installer"]}`)
		routeDiscovery(server, discoveryResponse(installerOnly))

		Terraform.Source(tfSource(server.URL()))

		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("operator role discovery returned no roles")
	})

	It("fails when the platform returns multiple discovery documents", func() {
		server := NewServer()
		DeferCleanup(server.Close)
		routeDiscovery(server, discoveryResponse(fullRoleSet, fullRoleSet))

		Terraform.Source(tfSource(server.URL()))

		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("expected one role discovery from platform, got 2")
	})

	It("returns an actionable error without Seaplane configuration", func() {
		Terraform.Source(`
			resource "rhcs_seaplane_operator_roles" "test" {
				operator_roles_prefix = "` + prefix + `"
				oidc_issuer_url       = "` + issuerURL + `"
			}
		`)

		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("seaplane_url")
	})
})
