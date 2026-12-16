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
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo/v2/dsl/core"             // nolint
	. "github.com/onsi/gomega"                         // nolint
	. "github.com/onsi/gomega/ghttp"                   // nolint
	. "github.com/openshift-online/ocm-sdk-go/testing" // nolint

	"github.com/terraform-redhat/terraform-provider-rhcs/build"
	. "github.com/terraform-redhat/terraform-provider-rhcs/subsystem/framework"
)

const htpasswdValidPass = "123PasS8901234"
const htpasswdValidPass2 = "123PasS89012342"
const hashedPass = "hash(123PasS8901234)"
const htpasswdInValidPass = "my-pass"

var _ = Describe("Identity provider creation", func() {

	const users1 = `"items": [{
					"username": "my-user",
					"password": "` + htpasswdValidPass + `"
				}]`

	const users2 = `"items": [{
					"username": "my-user",
					"password": "` + htpasswdValidPass2 + `"
				}]`

	const users3 = `
				"items": [{
						"username": "my-user",
						"password": "` + htpasswdValidPass2 + `"
					},
					{
						"username": "my-user2",
						"password": "` + htpasswdValidPass2 + `"
				}]`

	const templatePt1 = `
		{
			"kind": "IdentityProvider",
			"id": "456",
			"mapping_method": "claim",
			"htpasswd": {
				"users": {`

	const templatePt2 = `
				}
			},
			"name": "my-ip"
		}`

	const template = templatePt1 + users1 + templatePt2
	const template2 = templatePt1 + users2 + templatePt2
	const template3 = templatePt1 + users3 + templatePt2

	Context("Identity Provider Failure", func() {
		It("fails if name is empty", func() {
			Terraform.Source(`
			resource "rhcs_identity_provider" "my_idp" {
					cluster = ""
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(`The argument "name" is required, but no definition was found`)
		})
		It("fails if cluster is empty", func() {
			Terraform.Source(`
			resource "rhcs_identity_provider" "my_idp" {
					name = "my-idp"
					cluster = ""
				}
			`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(`Attribute cluster cluster ID may not be empty/blank string`)
		})
		It("cluster_id not found", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusNotFound, `{
			    	  "id": "123",
			    	  "name": "my-cluster",
			    	  "state": "ready"
			    	}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
	    	  resource "rhcs_identity_provider" "my_idp" {
	    	    cluster = "123"
	    	    name    = "my-ip"
	    	    htpasswd = {
                  users = [{
                    username = "my-user"
	    	        password = "` + htpasswdValidPass + `"
                  }]
	    	    }
	    	  }
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Cluster 123 not found")
		})
		Context("Cluster exists, but invalid config", func() {
			BeforeEach(func() {
				// The first thing that the provider will do for any operation on identity providers
				// is check that the cluster is ready, so we always need to prepare the server to
				// respond to that:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusOK, `{
			        	  "id": "123",
			        	  "name": "my-cluster",
			        	  "state": "ready"
			        	}`),
					),
					CombineHandlers(
						VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
						RespondWithJSON(http.StatusOK, `{
			        	  "id": "123",
			        	  "name": "my-cluster",
			        	  "state": "ready"
			        	}`),
					),
				)
			})

			It("Can't create a 'htpasswd' identity provider. No users provided", func() {
				// Run the apply command:
				Terraform.Source(`
	    	      resource "rhcs_identity_provider" "my_idp" {
	    	        cluster = "123"
	    	        name    = "my-ip"
	    	        htpasswd = {
                      users = []
	    	        }
	    	      }
	    	    `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Attribute htpasswd.users list must contain at least 1 elements")
			})
			It("Can't create a 'htpasswd' identity provider. duplication of username", func() {
				// Run the apply command:
				Terraform.Source(`
	    	      resource "rhcs_identity_provider" "my_idp" {
	    	        cluster = "123"
	    	        name    = "my-ip"
	    	        htpasswd = {
                      users = [
                        {
                            username = "foo"
                            password = "` + htpasswdValidPass + `"
                        },
                        {
                            username = "foo"
                            password = "` + htpasswdValidPass + `"
                        }
                      ]
	    	        }
	    	      }
	    	    `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Usernames in HTPasswd user list must be unique")
			})
			It("Can't create a 'htpasswd' identity provider. invalid username", func() {
				// Run the apply command:
				Terraform.Source(`
	    	      resource "rhcs_identity_provider" "my_idp" {
	    	        cluster = "123"
	    	        name    = "my-ip"
	    	        htpasswd = {
                      users = [{
	    	            username = "my%user"
	    	            password = "` + htpasswdValidPass + `"
                      }]
	    	        }
	    	      }
	    	    `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Attribute htpasswd.users[0].username username may not contain the characters")
			})
			It("Can't create a 'htpasswd' identity provider. invalid password", func() {
				// Run the apply command:
				Terraform.Source(`
	    	      resource "rhcs_identity_provider" "my_idp" {
	    	        cluster = "123"
	    	        name    = "my-ip"
	    	        htpasswd = {
                      users = [{
	    	            username = "my-user"
	    	            password = "` + htpasswdInValidPass + `"
                      }]
	    	        }
	    	      }
	    	    `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).ToNot(BeZero())
				runOutput.VerifyErrorContainsSubstring("Attribute htpasswd.users[0].password password must contain uppercase characters")
			})
		})
	})

	Context("Identity Provider Success", func() {
		BeforeEach(func() {
			// The first thing that the provider will do for any operation on identity providers
			// is check that the cluster is ready, so we always need to prepare the server to
			// respond to that:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "123",
			    	  "name": "my-cluster",
			    	  "state": "ready"
			    	}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "123",
			    	  "name": "my-cluster",
			    	  "state": "ready"
			    	}`),
				),
			)
		})

		It("Can create a 'htpasswd' identity provider", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/identity_providers",
					),
					VerifyJSON(`{
			    	  "kind": "IdentityProvider",
			    	  "type": "HTPasswdIdentityProvider",
                      "mapping_method": "claim",
			    	  "name": "my-ip",
			    	  "htpasswd": {
                        "users": {"items":[{"username": "my-user", "hashed_password": "`+hashedPass+`"}]}
			    	  }
			    	}`),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "456",
			    	  "name": "my-ip",
                      "mapping_method": "claim",
			    	  "htpasswd": {
                        "users": {"items":[{"username": "my-user", "password": "`+htpasswdValidPass+`"}]}
			    	  }
			    	}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
	    	  resource "rhcs_identity_provider" "my_idp" {
	    	    cluster = "123"
	    	    name    = "my-ip"
	    	    htpasswd = {
                  users = [{
	    	        username = "my-user"
	    	        password = "` + htpasswdValidPass + `"
                  }]
	    	    }
	    	  }
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		It("Reconcile an 'htpasswd' identity provider, when state exists but 404 from server", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/identity_providers",
					),
					VerifyJSON(`{
			    	  "kind": "IdentityProvider",
			    	  "type": "HTPasswdIdentityProvider",
                      "mapping_method": "claim",
			    	  "name": "my-ip",
			    	  "htpasswd": {
                        "users": {"items":[{"username": "my-user", "hashed_password": "`+hashedPass+`"}]}
			    	  }
			    	}`),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "456",
			    	  "name": "my-ip",
                      "mapping_method": "claim",
			    	  "htpasswd": {
                        "users": {"items":[{"username": "my-user", "password": "`+htpasswdValidPass+`"}]}
			    	  }
			    	}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
	    	  resource "rhcs_identity_provider" "my_idp" {
	    	    cluster = "123"
	    	    name    = "my-ip"
	    	    htpasswd = {
                  users = [{
	    	        username = "my-user"
	    	        password = "` + htpasswdValidPass + `"
                  }]
	    	    }
	    	  }
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())

			// Prepare the server for upgrade
			TestServer.AppendHandlers(
				// read from server (404)
				CombineHandlers(
					VerifyRequest(
						http.MethodGet,
						"/api/clusters_mgmt/v1/clusters/123/identity_providers/456",
					),
					RespondWithJSON(http.StatusNotFound, "{}"),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "123",
			    	  "name": "my-cluster",
			    	  "state": "ready"
			    	}`),
				),
				CombineHandlers(
					VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "123",
			    	  "name": "my-cluster",
			    	  "state": "ready"
			    	}`),
				),
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/identity_providers",
					),
					VerifyJSON(`{
			    	  "kind": "IdentityProvider",
			    	  "type": "HTPasswdIdentityProvider",
                      "mapping_method": "claim",
			    	  "name": "my-ip",
			    	  "htpasswd": {
                        "users": {"items":[{"username": "my-user", "hashed_password": "`+hashedPass+`"}]}
			    	  }
			    	}`),
					RespondWithJSON(http.StatusOK, `{
			    	  "id": "457",
			    	  "name": "my-ip",
                      "mapping_method": "claim",
			    	  "htpasswd": {
                        "users": {"items":[{"username": "my-user", "password": "`+htpasswdValidPass+`"}]}
			    	  }
			    	}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
	    	  resource "rhcs_identity_provider" "my_idp" {
	    	    cluster = "123"
	    	    name    = "my-ip"
	    	    htpasswd = {
                  users = [{
	    	        username = "my-user"
	    	        password = "` + htpasswdValidPass + `"
                  }]
	    	    }
	    	  }
	    	`)
			runOutput = Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_identity_provider", "my_idp")
			Expect(resource).To(MatchJQ(".attributes.id", "457"))
		})

		It("Can create a 'gitlab' identity provider", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/identity_providers",
					),
					VerifyJSON(`{
	    			  "kind": "IdentityProvider",
	    			  "type": "GitlabIdentityProvider",
                      "mapping_method": "claim",
	    			  "name": "my-ip",
	    			  "gitlab": {
	    			    "ca": "test-ca",
	    			    "url": "https://test.gitlab.com",
	    			    "client_id": "test-client",
	    			    "client_secret": "test-secret"
	    			  }
	    			}`),
					RespondWithJSON(http.StatusOK, `{
	    			  "id": "456",
	    			  "name": "my-ip",
                      "mapping_method": "claim",
	    			  "gitlab": {
	    			    "ca": "test-ca",
	    			    "url": "https://test.gitlab.com",
	    			    "client_id": "test-client",
	    			    "client_secret": "test-secret"
	    			  }
	    			}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
	    	  resource "rhcs_identity_provider" "my_idp" {
	    	    cluster = "123"
	    	    name    = "my-ip"
	    	    gitlab = {
	    	      ca = "test-ca"
	    	      url = "https://test.gitlab.com"
	    		  client_id = "test-client"
	    		  client_secret = "test-secret"
	    	    }
	    	  }
	    	`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
		})

		Context("Can create a 'github' identity provider", func() {
			Context("Invalid 'github' identity provider config", func() {
				It("Should fail with both 'teams' and 'organizations'", func() {
					Terraform.Source(`
	    	          resource "rhcs_identity_provider" "my_idp" {
	    	            cluster = "123"
	    	            name    = "my-ip"
	    	            github = {
	    	              ca = "test-ca"
	    	        	  client_id = "test-client"
	    	        	  client_secret = "test-secret"
                          organizations = ["my-org"]
                          teams = ["valid/team"]
	    	            }
	    	          }
	    	        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("2 attributes specified when one (and only one) of [github.teams.<.teams,github.teams.<.organizations] is required")
				})

				It("Should fail without 'teams' or 'organizations'", func() {
					Terraform.Source(`
	    	          resource "rhcs_identity_provider" "my_idp" {
	    	            cluster = "123"
	    	            name    = "my-ip"
	    	            github = {
	    	              ca = "test-ca"
	    	        	  client_id = "test-client"
	    	        	  client_secret = "test-secret"
	    	            }
	    	          }
	    	        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("No attribute specified when one (and only one) of [github.teams.<.teams,github.teams.<.organizations] is required")
				})

				It("Should fail if teams contain an invalid format", func() {
					Terraform.Source(`
	    	          resource "rhcs_identity_provider" "my_idp" {
	    	            cluster = "123"
	    	            name    = "my-ip"
	    	            github = {
	    	              ca = "test-ca"
	    	        	  client_id = "test-client"
	    	        	  client_secret = "test-secret"
                          teams = ["invalidteam"]
	    	            }
	    	          }
	    	        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Expected a GitHub team to follow the form '<org>/<team>', Got invalidteam")
					Terraform.Source(`
	    	          resource "rhcs_identity_provider" "my_idp" {
	    	            cluster = "123"
	    	            name    = "my-ip"
	    	            github = {
	    	              ca = "test-ca"
	    	        	  client_id = "test-client"
	    	        	  client_secret = "test-secret"
                          teams = ["valid/team", "invalidteam"]
	    	            }
	    	          }
	    	        `)
					runOutput = Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Expected a GitHub team to follow the form '<org>/<team>', Got invalidteam")
				})

				It("Should fail with an Invalid hostname", func() {
					Terraform.Source(`
	    	          resource "rhcs_identity_provider" "my_idp" {
	    	            cluster = "123"
	    	            name    = "my-ip"
	    	            github = {
	    	              ca = "test-ca"
	    	        	  client_id = "test-client"
	    	        	  client_secret = "test-secret"
                          organizations = ["org"]
                          hostname = "Invalidhostname"
	    	            }
	    	          }
	    	        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("'Invalidhostname' hostname must be a valid DNS subdomain or IP address")
				})
			})
			It("Happy flow with org restriction", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(
							http.MethodPost,
							"/api/clusters_mgmt/v1/clusters/123/identity_providers",
						),
						VerifyJSON(`{
    				      "kind": "IdentityProvider",
    				      "type": "GithubIdentityProvider",
                          "mapping_method": "claim",
    				      "name": "my-ip",
    				      "github": {
    				        "ca": "test-ca",
    				        "client_id": "test-client",
    				        "client_secret": "test-secret",
                            "organizations": ["my-org"]
    				      }
    				    }`),
						RespondWithJSON(http.StatusOK, `{
    				      "id": "456",
    				      "name": "my-ip",
                          "mapping_method": "claim",
    				      "github": {
    				        "ca": "test-ca",
    				        "url": "https://test.gitlab.com",
    				        "client_id": "test-client",
    				        "client_secret": "test-secret",
                            "organizations": ["my-org"]
    				      }
    				    }`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
    		      resource "rhcs_identity_provider" "my_idp" {
    		        cluster = "123"
    		        name    = "my-ip"
    		        github = {
    		          ca = "test-ca"
    		    	  client_id = "test-client"
    		    	  client_secret = "test-secret"
                      organizations = ["my-org"]
    		        }
    		      }
    		    `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})

			It("Happy flow with team restriction", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(
							http.MethodPost,
							"/api/clusters_mgmt/v1/clusters/123/identity_providers",
						),
						VerifyJSON(`{
    				      "kind": "IdentityProvider",
    				      "type": "GithubIdentityProvider",
                          "mapping_method": "claim",
    				      "name": "my-ip",
    				      "github": {
    				        "ca": "test-ca",
    				        "client_id": "test-client",
    				        "client_secret": "test-secret",
                            "teams": ["valid/team"]
    				      }
    				    }`),
						RespondWithJSON(http.StatusOK, `{
    				      "id": "456",
    				      "name": "my-ip",
                          "mapping_method": "claim",
    				      "github": {
    				        "ca": "test-ca",
    				        "url": "https://test.gitlab.com",
    				        "client_id": "test-client",
    				        "client_secret": "test-secret",
                            "teams": ["valid/team"]
    				      }
    				    }`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
		          resource "rhcs_identity_provider" "my_idp" {
		            cluster = "123"
		            name    = "my-ip"
		            github = {
		              ca = "test-ca"
		        	  client_id = "test-client"
		        	  client_secret = "test-secret"
                      teams = ["valid/team"]
		            }
		          }
		        `)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
		})

		Context("Can create 'LDAP' Identity provider", func() {
			Context("Invalid LDAP config", func() {
				It("Should fail if not both bind properties are set", func() {
					// Run the apply command:
					Terraform.Source(`
        		      resource "rhcs_identity_provider" "my_idp" {
        		        cluster    = "123"
        		        name       = "my-ip"
        		        ldap = {
        		          bind_dn       = "my-bind-dn"
        		          insecure      = false
        		          ca            = "my-ca"
        		          url           = "ldap://my-server.com"
        		          attributes    = {
        		            id                 = ["dn"]
        		            email              = ["mail"]
        		            name               = ["cn"]
        		            preferred_username = ["uid"]
        		          }
        		        }
        		      }
        		    `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring(`Attribute "ldap.bind_password" must be specified`)
				})

			})
			It("Happy flow with default attributes", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(
							http.MethodPost,
							"/api/clusters_mgmt/v1/clusters/123/identity_providers",
						),
						VerifyJSON(`{
				          "kind": "IdentityProvider",
				          "type": "LDAPIdentityProvider",
                          "mapping_method": "claim",
				          "name": "my-ip",
				          "ldap": {
				            "ca": "my-ca",
				            "insecure": false,
				            "url": "ldap://my-server.com",
				            "attributes": {
				              "id": ["dn"],
				              "email": ["mail"],
				              "name": ["cn"],
				              "preferred_username": ["uid"]
				            }
				          }
				        }`),
						RespondWithJSON(http.StatusOK, `{
				          "id": "456",
				          "name": "my-ip",
                          "mapping_method": "claim",
				          "ldap": {
				            "ca": "my-ca",
				            "insecure": false,
				            "url": "ldap://my-server.com",
				            "attributes": {
				              "id": ["dn"],
				              "email": ["mail"],
				              "name": ["cn"],
				              "preferred_username": ["uid"]
				            }
				          }
				        }`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
        		  resource "rhcs_identity_provider" "my_idp" {
        		    cluster    = "123"
        		    name       = "my-ip"
        		    ldap = {
        		      insecure      = false
        		      ca            = "my-ca"
        		      url           = "ldap://my-server.com"
									attributes    = {}
        		    }
        		  }
        		`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
			It("Happy flow with bind values", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(
							http.MethodPost,
							"/api/clusters_mgmt/v1/clusters/123/identity_providers",
						),
						VerifyJSON(`{
				          "kind": "IdentityProvider",
				          "type": "LDAPIdentityProvider",
                          "mapping_method": "claim",
				          "name": "my-ip",
				          "ldap": {
				            "bind_dn": "my-bind-dn",
				            "bind_password": "my-bind-password",
				            "ca": "my-ca",
				            "insecure": false,
				            "url": "ldap://my-server.com",
				            "attributes": {
				              "id": ["dn"],
				              "email": ["mail"],
				              "name": ["cn"],
				              "preferred_username": ["uid"]
				            }
				          }
				        }`),
						RespondWithJSON(http.StatusOK, `{
				          "id": "456",
				          "name": "my-ip",
                          "mapping_method": "claim",
				          "ldap": {
				            "bind_dn": "my-bind-dn",
				            "bind_password": "my-bind-password",
				            "ca": "my-ca",
				            "insecure": false,
				            "url": "ldap://my-server.com",
				            "attributes": {
				              "id": ["dn"],
				              "email": ["mail"],
				              "name": ["cn"],
				              "preferred_username": ["uid"]
				            }
				          }
				        }`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
        		  resource "rhcs_identity_provider" "my_idp" {
        		    cluster    = "123"
        		    name       = "my-ip"
        		    ldap = {
        		      bind_dn       = "my-bind-dn"
        		      bind_password = "my-bind-password"
        		      insecure      = false
        		      ca            = "my-ca"
        		      url           = "ldap://my-server.com"
        		      attributes    = {
										id                 = ["dn"]
										email              = ["mail"]
										name               = ["cn"]
										preferred_username = ["uid"]
        		      }
        		    }
        		  }
        		`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})

			It("Happy flow without bind values", func() {
				// Prepare the server:
				TestServer.AppendHandlers(
					CombineHandlers(
						VerifyRequest(
							http.MethodPost,
							"/api/clusters_mgmt/v1/clusters/123/identity_providers",
						),
						VerifyJSON(`{
				          "kind": "IdentityProvider",
				          "type": "LDAPIdentityProvider",
                          "mapping_method": "claim",
				          "name": "my-ip",
				          "ldap": {
				            "ca": "my-ca",
				            "insecure": false,
				            "url": "ldap://my-server.com",
				            "attributes": {
				              "id": ["dn"],
				              "email": ["mail"],
				              "name": ["cn"],
				              "preferred_username": ["uid"]
				            }
				          }
				        }`),
						RespondWithJSON(http.StatusOK, `{
				          "id": "456",
				          "name": "my-ip",
                          "mapping_method": "claim",
				          "ldap": {
				            "ca": "my-ca",
				            "insecure": false,
				            "url": "ldap://my-server.com",
				            "attributes": {
				              "id": ["dn"],
				              "email": ["mail"],
				              "name": ["cn"],
				              "preferred_username": ["uid"]
				            }
				          }
				        }`),
					),
				)

				// Run the apply command:
				Terraform.Source(`
        		  resource "rhcs_identity_provider" "my_idp" {
        		    cluster    = "123"
        		    name       = "my-ip"
        		    ldap = {
        		      insecure      = false
        		      ca            = "my-ca"
        		      url           = "ldap://my-server.com"
        		      attributes    = {
										id                 = ["dn"]
										email              = ["mail"]
										name               = ["cn"]
										preferred_username = ["uid"]
        		      }
        		    }
        		  }
        		`)
				runOutput := Terraform.Apply()
				Expect(runOutput.ExitCode).To(BeZero())
			})
		})

		Context("Google identity provider", func() {
			Context("Invalid google config", func() {
				It("Should fail with invalid hosted_domain", func() {
					// Run the apply command:
					Terraform.Source(`
    		          resource "rhcs_identity_provider" "my_idp" {
    		            cluster = "123"
    		            name    = "my-ip"
    		            google = {
    		        	  client_id = "test-client"
    		        	  client_secret = "test-secret"
                          hosted_domain = "examplecom"
    		            }
    		          }
    		        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Expected a valid Google hosted_domain. Got examplecom")
				})

				It("Should fail when mapping_method is not lookup and no hosted_domain", func() {
					// Run the apply command:
					Terraform.Source(`
    		          resource "rhcs_identity_provider" "my_idp" {
    		            cluster = "123"
    		            name    = "my-ip"
    		            google = {
    		        	  client_id = "test-client"
    		        	  client_secret = "test-secret"
    		            }
    		          }
    		        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).ToNot(BeZero())
					runOutput.VerifyErrorContainsSubstring("Expected a valid hosted_domain since mapping_method is set to claim")
				})
			})

			Context("Happy flow", func() {
				It("Should create provider", func() {
					// Prepare the server:
					TestServer.AppendHandlers(
						CombineHandlers(
							VerifyRequest(
								http.MethodPost,
								"/api/clusters_mgmt/v1/clusters/123/identity_providers",
							),
							VerifyJSON(`{
    			    	      "kind": "IdentityProvider",
    			    	      "type": "GoogleIdentityProvider",
                              "mapping_method": "claim",
    			    	      "name": "my-ip",
    			    	      "google": {
    			    	        "client_id": "test-client",
    			    	        "client_secret": "test-secret",
                                "hosted_domain": "example.com"
    			    	      }
    			    	    }`),
							RespondWithJSON(http.StatusOK, `{
    			    	      "id": "456",
    			    	      "name": "my-ip",
                              "mapping_method": "claim",
    			    	      "google": {
    			    	        "client_id": "test-client",
    			    	        "client_secret": "test-secret",
                                "hosted_domain": "example.com"
    			    	      }
    			    	    }`),
						),
					)

					// Run the apply command:
					Terraform.Source(`
    		          resource "rhcs_identity_provider" "my_idp" {
    		            cluster = "123"
    		            name    = "my-ip"
    		            google = {
    		        	  client_id = "test-client"
    		        	  client_secret = "test-secret"
                          hosted_domain = "example.com"
    		            }
    		          }
    		        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
				})

				Describe("Htpasswd IDP tests", func() {

					It("Should create htpasswd IDP", func() {
						// Prepare the server:
						TestServer.AppendHandlers(
							CombineHandlers(
								VerifyRequest(
									http.MethodPost,
									"/api/clusters_mgmt/v1/clusters/123/identity_providers",
								),
								VerifyJSON(`{
									"kind": "IdentityProvider",
									"htpasswd": {
										"users": {
											"items": [{
												"hashed_password": "hash(123PasS8901234)",
												"username": "my-user"
											},
											{
												"hashed_password": "hash(123PasS89012342)",
												"username": "my-user2"
											}]
										}
									},
									"mapping_method": "claim",
									"name": "my-ip",
									"type": "HTPasswdIdentityProvider"
								}`),
								RespondWithJSON(http.StatusOK, `{
									"id": "456",
									"name": "my-ip",
									"mapping_method": "claim",
									"htpasswd": {
										"client_id": "test-client",
										"client_secret": "test-secret",
										"hosted_domain": "example.com"
									}
								}`),
							),
						)

						// Run the apply command:
						Terraform.Source(`
	    	  				resource "rhcs_identity_provider" "my_idp" {
	    	    				cluster = "123"
					    	    name    = "my-ip"
	    					    htpasswd = {
    	              				users = [{
										username = "my-user",
										password = "` + htpasswdValidPass + `"
									},
									{
										username = "my-user2",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
	    		  			}
	    				`)
						runOutput := Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
					})

					It("Should delete htpasswd provider user (update)", func() {
						// Prepare the server:
						TestServer.AppendHandlers(
							CombineHandlers(
								VerifyRequest(
									http.MethodPost,
									"/api/clusters_mgmt/v1/clusters/123/identity_providers",
								),
								RespondWithPatchedJSON(http.StatusOK, template, `[{
									"kind": "IdentityProvider",
								    "op": "replace",
				    				"path": "/htpasswd/users",
									"mapping_method": "claim",
									"value": {
										"username": "my-user",
										"password": "`+htpasswdValidPass+`"
									}
								}]`),
							),
						)

						// Run the apply command:
						Terraform.Source(`
	    	  				resource "rhcs_identity_provider" "my_idp" {
	    	    				cluster = "123"
					    	    name    = "my-ip"
	    					    htpasswd = {
    	              				users = [{
										username = "my-user"
										password = "` + htpasswdValidPass + `"
									}]
								}
	    		  			}
	    				`)
						runOutput := Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
					})

					It("Should edit htpasswd provider user's password (update)", func() {
						// Prepare the server:
						TestServer.AppendHandlers(
							CombineHandlers(
								VerifyRequest(
									http.MethodPost,
									"/api/clusters_mgmt/v1/clusters/123/identity_providers",
								),
								RespondWithPatchedJSON(http.StatusOK, template2, `[{
									"kind": "IdentityProvider",
								    "op": "replace",
				    				"path": "/htpasswd/users",
									"mapping_method": "claim",
									"value": {
										"username": "my-user",
										"password": "`+htpasswdValidPass2+`"
									}
								}]`),
							),
						)

						// Run the apply command:
						Terraform.Source(`
	    	  				resource "rhcs_identity_provider" "my_idp" {
	    	    				cluster = "123"
					    	    name    = "my-ip"
	    					    htpasswd = {
    	              				users = [{
										username = "my-user"
										password = "` + htpasswdValidPass2 + `"
									}]
								}
	    		  			}
	    				`)
						runOutput := Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
					})

					It("Should add htpasswd provider user (update)", func() {
						// Prepare the server:
						TestServer.AppendHandlers(
							CombineHandlers(
								VerifyRequest(
									http.MethodPost,
									"/api/clusters_mgmt/v1/clusters/123/identity_providers",
								),
								RespondWithPatchedJSON(http.StatusOK, template3, `[{
									"kind": "IdentityProvider",
								    "op": "replace",
				    				"path": "/htpasswd/users",
									"mapping_method": "claim",
									"value": {
										"items": [{
											"username": "my-user",
											"password": "`+htpasswdValidPass2+`"
										},
										{
											"username": "my-user2",
											"password": "`+htpasswdValidPass2+`"
										}]
									}
								}]`),
							),
						)

						// Run the apply command:
						Terraform.Source(`
	    	  				resource "rhcs_identity_provider" "my_idp" {
	    	    				cluster = "123"
					    	    name    = "my-ip"
	    					    htpasswd = {
    	              				users = [{
											username = "my-user"
											password = "` + htpasswdValidPass2 + `"
										},
										{
											username = "my-user2",
											password = "` + htpasswdValidPass2 + `"
										}
									]
								}
	    		  			}
	    				`)
						runOutput := Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
					})

					It("Should refresh htpasswd users from the server when an update fails partway and reconcile on retry", func() {
						const (
							idpsPath  = "/api/clusters_mgmt/v1/clusters/123/identity_providers"
							idpPath   = idpsPath + "/456"
							usersPath = idpPath + "/htpasswd_users"
						)

						// Model of the htpasswd users the server holds, keyed by username.
						// Terraform drives the provider sequentially, so the handlers below
						// are never called concurrently.
						serverUsers := map[string]string{}
						lastUserID := 0
						addUser := func(username string) string {
							lastUserID++
							id := strconv.Itoa(lastUserID)
							serverUsers[username] = id
							return id
						}

						// failSecondAdd reproduces the partial failure: the backend accepts
						// the first htpasswd user and then rejects the next one with
						// CLUSTERS-MGMT-409 'Another IDP update in progress'.
						failSecondAdd := false
						addsSeen := 0
						addedBeforeFailure := ""
						// failUserList makes the htpasswd user list unreadable;
						// failListAfterConflict arms it the moment the update fails, to
						// exercise the fallback that keeps the prior state.
						failUserList := false
						failListAfterConflict := false
						// failAdds rejects every add, so that an apply that both patches
						// and adds can only get the patch through. failPatches rejects
						// every patch, so that an update fails before it reaches a user
						// it was meant to patch.
						failAdds := false
						failPatches := false
						addedUsernames := []string{}
						addedPasswords := map[string]string{}
						patchedIDs := []string{}
						patchedPasswords := map[string]string{}
						rejectedPatchIDs := []string{}
						deletedIDs := []string{}
						emptyIDRequests := []string{}
						decodeErrors := []string{}

						// Decode a request body, or record the failure and reject the request
						// before touching the model. Only the error is recorded: the body
						// carries credentials and must not reach the failure output.
						decodeBody := func(w http.ResponseWriter, r *http.Request, into any) bool {
							if err := json.NewDecoder(r.Body).Decode(into); err != nil {
								decodeErrors = append(decodeErrors,
									fmt.Sprintf("%s %s: %v", r.Method, r.URL.Path, err))
								RespondWithJSON(http.StatusBadRequest, `{
									"kind": "Error",
									"id": "400",
									"code": "CLUSTERS-MGMT-400",
									"reason": "Malformed request body"
								}`)(w, r)
								return false
							}
							return true
						}

						idpJSON := `{
							"kind": "IdentityProvider",
							"id": "456",
							"type": "HTPasswdIdentityProvider",
							"mapping_method": "claim",
							"name": "my-ip",
							"htpasswd": {}
						}`

						// The refresh response deliberately carries no user list: Read appends
						// the returned users to the ones already in state, and that separate
						// defect is out of the scope of this test.
						TestServer.RouteToHandler(http.MethodGet, idpPath,
							RespondWithJSON(http.StatusOK, idpJSON))

						TestServer.RouteToHandler(http.MethodPost, idpsPath,
							func(w http.ResponseWriter, r *http.Request) {
								var body struct {
									HTPasswd struct {
										Users struct {
											Items []struct {
												Username string `json:"username"`
											} `json:"items"`
										} `json:"users"`
									} `json:"htpasswd"`
								}
								if !decodeBody(w, r, &body) {
									return
								}
								for _, item := range body.HTPasswd.Users.Items {
									addUser(item.Username)
								}
								RespondWithJSON(http.StatusOK, idpJSON)(w, r)
							})

						TestServer.RouteToHandler(http.MethodGet, usersPath,
							func(w http.ResponseWriter, r *http.Request) {
								if failUserList {
									RespondWithJSON(http.StatusInternalServerError, `{
										"kind": "Error",
										"id": "500",
										"code": "CLUSTERS-MGMT-500",
										"reason": "Unable to list htpasswd users"
									}`)(w, r)
									return
								}
								items := []string{}
								for username, id := range serverUsers {
									items = append(items, fmt.Sprintf(
										`{"kind": "HTPasswdUser", "id": %q, "username": %q}`, id, username))
								}
								RespondWithJSON(http.StatusOK, fmt.Sprintf(
									`{"kind": "HTPasswdUserList", "page": 1, "size": %d, "total": %d, "items": [%s]}`,
									len(items), len(items), strings.Join(items, ", ")))(w, r)
							})

						TestServer.RouteToHandler(http.MethodPost, usersPath,
							func(w http.ResponseWriter, r *http.Request) {
								var body struct {
									Username string `json:"username"`
									Password string `json:"password"`
								}
								if !decodeBody(w, r, &body) {
									return
								}
								addsSeen++
								if failAdds {
									RespondWithJSON(http.StatusConflict, `{
										"kind": "Error",
										"id": "409",
										"code": "CLUSTERS-MGMT-409",
										"reason": "Another IDP update in progress"
									}`)(w, r)
									return
								}
								if failSecondAdd && addsSeen > 1 {
									// Arm the list failure exactly when the update fails, so
									// that the refresh that follows is the call that cannot
									// read the server's users.
									if failListAfterConflict {
										failUserList = true
									}
									RespondWithJSON(http.StatusConflict, `{
										"kind": "Error",
										"id": "409",
										"code": "CLUSTERS-MGMT-409",
										"reason": "Another IDP update in progress"
									}`)(w, r)
									return
								}
								if _, ok := serverUsers[body.Username]; ok {
									// Adding a user that the server already has is what the
									// provider used to do after a partially applied update.
									RespondWithJSON(http.StatusConflict, `{
										"kind": "Error",
										"id": "409",
										"code": "CLUSTERS-MGMT-409",
										"reason": "User already exists"
									}`)(w, r)
									return
								}
								if failSecondAdd {
									addedBeforeFailure = body.Username
								}
								addedUsernames = append(addedUsernames, body.Username)
								addedPasswords[body.Username] = body.Password
								id := addUser(body.Username)
								RespondWithJSON(http.StatusCreated, fmt.Sprintf(
									`{"kind": "HTPasswdUser", "id": %q, "username": %q}`, id, body.Username))(w, r)
							})

						// An empty user id collapses to the collection path. That is the
						// CLUSTERS-MGMT-404 this fix must never trigger again, so record it
						// instead of serving it.
						emptyIDGuard := func(w http.ResponseWriter, r *http.Request) {
							emptyIDRequests = append(emptyIDRequests, r.Method)
							RespondWithJSON(http.StatusNotFound, `{
								"kind": "Error",
								"id": "404",
								"code": "CLUSTERS-MGMT-404",
								"reason": "The path does not exist"
							}`)(w, r)
						}
						TestServer.RouteToHandler(http.MethodDelete, usersPath, emptyIDGuard)
						TestServer.RouteToHandler(http.MethodPatch, usersPath, emptyIDGuard)

						userPathRE := regexp.MustCompile(`^` + regexp.QuoteMeta(usersPath) + `/[^/]+$`)
						TestServer.RouteToHandler(http.MethodPatch, userPathRE,
							func(w http.ResponseWriter, r *http.Request) {
								var body struct {
									Password string `json:"password"`
								}
								if !decodeBody(w, r, &body) {
									return
								}
								id := strings.TrimPrefix(r.URL.Path, usersPath+"/")
								if failPatches {
									rejectedPatchIDs = append(rejectedPatchIDs, id)
									RespondWithJSON(http.StatusConflict, `{
										"kind": "Error",
										"id": "409",
										"code": "CLUSTERS-MGMT-409",
										"reason": "Another IDP update in progress"
									}`)(w, r)
									return
								}
								patchedIDs = append(patchedIDs, id)
								patchedPasswords[id] = body.Password
								RespondWithJSON(http.StatusOK, fmt.Sprintf(
									`{"kind": "HTPasswdUser", "id": %q}`, id))(w, r)
							})
						TestServer.RouteToHandler(http.MethodDelete, userPathRE,
							func(w http.ResponseWriter, r *http.Request) {
								id := strings.TrimPrefix(r.URL.Path, usersPath+"/")
								deletedIDs = append(deletedIDs, id)
								for username, userID := range serverUsers {
									if userID == id {
										delete(serverUsers, username)
									}
								}
								w.WriteHeader(http.StatusNoContent)
							})

						// Create the identity provider with two users:
						Terraform.Source(`
							resource "rhcs_identity_provider" "my_idp" {
								cluster = "123"
								name    = "my-ip"
								htpasswd = {
									users = [{
										username = "my-user",
										password = "` + htpasswdValidPass + `"
									},
									{
										username = "my-user2",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
							}
						`)
						runOutput := Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(serverUsers).To(HaveLen(2))
						myUser2ID := serverUsers["my-user2"]
						Expect(myUser2ID).ToNot(BeEmpty())

						// Drop one user and add two. The delete and the first add succeed,
						// then the second add fails:
						failSecondAdd = true
						addsSeen = 0
						Terraform.Source(`
							resource "rhcs_identity_provider" "my_idp" {
								cluster = "123"
								name    = "my-ip"
								htpasswd = {
									users = [{
										username = "my-user",
										password = "` + htpasswdValidPass + `"
									},
									{
										username = "my-user3",
										password = "` + htpasswdValidPass2 + `"
									},
									{
										username = "my-user4",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
							}
						`)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).ToNot(BeZero())
						runOutput.VerifyErrorContainsSubstring("Can't patch/add identity provider user")
						Expect(addedBeforeFailure).ToNot(BeEmpty())
						// The user dropped from the configuration was deleted by its own id:
						Expect(deletedIDs).To(ConsistOf(myUser2ID))

						// The update was only partially applied, so the state must describe
						// the users the server actually holds, not the plan: the user that
						// was created before the failure is in state, the user the plan
						// never managed to create is not, and the user that was deleted is
						// gone:
						expectedAfterFailure := []string{"my-user", addedBeforeFailure}
						sort.Strings(expectedAfterFailure)
						resource := Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(`.attributes.htpasswd.users | length`, 2))
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							strings.Join(expectedAfterFailure, ",")))
						// The password of the user that was already in state is preserved,
						// and the user created before the failure carries the password the
						// plan created it with:
						Expect(resource).To(MatchJQ(
							`.attributes.htpasswd.users[] | select(.username == "my-user") .password`,
							htpasswdValidPass))
						Expect(resource).To(MatchJQ(
							fmt.Sprintf(`.attributes.htpasswd.users[] | select(.username == %q) .password`,
								addedBeforeFailure),
							htpasswdValidPass2))

						// Applying the same configuration again reconciles the difference:
						failSecondAdd = false
						addsSeen = 0
						addsBeforeRetry := len(addedUsernames)
						patchesBeforeRetry := len(patchedIDs)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())

						// No request was sent with an empty user id, and only the user that
						// is still missing was created:
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(addedUsernames[addsBeforeRetry:]).To(HaveLen(1))
						Expect(addedUsernames[addsBeforeRetry:]).ToNot(
							ContainElement(addedBeforeFailure))
						// The user the failed update had already created is left alone. The
						// refresh put it into state with the password it was created with,
						// so the retry sees no change for it. Patching it would start
						// another identity provider update and make the retry fail again:
						Expect(patchedIDs[patchesBeforeRetry:]).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(3))
						Expect(serverUsers).To(HaveKey("my-user"))
						Expect(serverUsers).To(HaveKey("my-user3"))
						Expect(serverUsers).To(HaveKey("my-user4"))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							"my-user,my-user3,my-user4"))

						// Remove a user on the server only, as another client would, so that
						// state lists a user whose server id can no longer be resolved. Then
						// remove it from the configuration too. There is nothing left to
						// delete, so the apply must succeed without sending the empty id:
						delete(serverUsers, "my-user4")
						addsSoFar := len(addedUsernames)
						deletesSoFar := len(deletedIDs)
						Terraform.Source(`
							resource "rhcs_identity_provider" "my_idp" {
								cluster = "123"
								name    = "my-ip"
								htpasswd = {
									users = [{
										username = "my-user",
										password = "` + htpasswdValidPass + `"
									},
									{
										username = "my-user3",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
							}
						`)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						// This apply must send no delete at all: the only candidate is the
						// user the server already lost, and it has no id to delete by.
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(serverUsers).To(HaveLen(2))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							"my-user,my-user3"))

						// Putting that user back in the configuration creates it again:
						Terraform.Source(`
							resource "rhcs_identity_provider" "my_idp" {
								cluster = "123"
								name    = "my-ip"
								htpasswd = {
									users = [{
										username = "my-user",
										password = "` + htpasswdValidPass + `"
									},
									{
										username = "my-user3",
										password = "` + htpasswdValidPass2 + `"
									},
									{
										username = "my-user4",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
							}
						`)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(addedUsernames[addsSoFar:]).To(ConsistOf("my-user4"))
						Expect(serverUsers).To(HaveLen(3))
						Expect(serverUsers).To(HaveKey("my-user4"))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							"my-user,my-user3,my-user4"))

						// Lose that user on the server again, but keep it in the
						// configuration, and change another user so that the update runs.
						// The planned user is still in state yet has no server id, so it has
						// to be created, not patched with an empty id:
						delete(serverUsers, "my-user4")
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar := len(patchedIDs)
						Terraform.Source(`
							resource "rhcs_identity_provider" "my_idp" {
								cluster = "123"
								name    = "my-ip"
								htpasswd = {
									users = [{
										username = "my-user",
										password = "` + htpasswdValidPass2 + `"
									},
									{
										username = "my-user3",
										password = "` + htpasswdValidPass2 + `"
									},
									{
										username = "my-user4",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
							}
						`)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(addedUsernames[addsSoFar:]).To(ConsistOf("my-user4"))
						Expect(addedPasswords).To(HaveKeyWithValue("my-user4", htpasswdValidPass2))
						Expect(patchedIDs[patchesSoFar:]).To(ConsistOf(serverUsers["my-user"]))
						Expect(serverUsers).To(HaveLen(3))

						// One apply that both changes the password of a user already in state
						// and adds a new one. The changed user is patched by its server id and
						// the new user is created; nothing else is touched:
						myUserID := serverUsers["my-user"]
						Expect(myUserID).ToNot(BeEmpty())
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar := addsSeen
						Terraform.Source(`
							resource "rhcs_identity_provider" "my_idp" {
								cluster = "123"
								name    = "my-ip"
								htpasswd = {
									users = [{
										username = "my-user",
										password = "` + htpasswdValidPass + `"
									},
									{
										username = "my-user3",
										password = "` + htpasswdValidPass2 + `"
									},
									{
										username = "my-user4",
										password = "` + htpasswdValidPass2 + `"
									},
									{
										username = "my-user5",
										password = "` + htpasswdValidPass2 + `"
									}]
								}
							}
						`)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())

						// Exactly one patch, for the changed user, carrying the new value in
						// the `password` field:
						Expect(patchedIDs[patchesSoFar:]).To(ConsistOf(myUserID))
						Expect(patchedPasswords).To(HaveKeyWithValue(myUserID, htpasswdValidPass))
						// Exactly one add, for the new user, with its username and password.
						// addsSeen counts every POST that reached the collection, so a
						// rejected attempt would show up here too:
						Expect(addsSeen - postAttemptsSoFar).To(Equal(1))
						Expect(addedUsernames[addsSoFar:]).To(ConsistOf("my-user5"))
						Expect(addedPasswords).To(HaveKeyWithValue("my-user5", htpasswdValidPass2))
						// No delete, and no PATCH or DELETE against the collection path, which
						// is what an empty user id resolves to. A POST add legitimately targets
						// that same collection path, so the add above is the only request there:
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(4))
						Expect(serverUsers).To(HaveKey("my-user5"))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							"my-user,my-user3,my-user4,my-user5"))
						Expect(resource).To(MatchJQ(
							`.attributes.htpasswd.users[] | select(.username == "my-user") .password`,
							htpasswdValidPass))
						Expect(resource).To(MatchJQ(
							`.attributes.htpasswd.users[] | select(.username == "my-user5") .password`,
							htpasswdValidPass2))

						// Applying the very same configuration again must not touch the server:
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar = addsSeen
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(addsSeen).To(Equal(postAttemptsSoFar))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(patchedIDs).To(HaveLen(patchesSoFar))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(4))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							"my-user,my-user3,my-user4,my-user5"))
						Expect(resource).To(MatchJQ(
							`.attributes.htpasswd.users[] | select(.username == "my-user") .password`,
							htpasswdValidPass))

						// The rounds below have to name the user the server accepted before
						// a failure, which is only known at run time, so their configuration
						// is rendered instead of written out.
						baseUsers := [][2]string{
							{"my-user", htpasswdValidPass},
							{"my-user3", htpasswdValidPass2},
							{"my-user4", htpasswdValidPass2},
							{"my-user5", htpasswdValidPass2},
						}
						htpasswdConfig := func(users ...[2]string) string {
							blocks := []string{}
							for _, user := range users {
								blocks = append(blocks, fmt.Sprintf(
									"{ username = %q, password = %q }", user[0], user[1]))
							}
							return `
								resource "rhcs_identity_provider" "my_idp" {
									cluster = "123"
									name    = "my-ip"
									htpasswd = {
										users = [` + strings.Join(blocks, ",\n") + `]
									}
								}
							`
						}
						withExtraUsers := func(extra ...[2]string) [][2]string {
							users := append([][2]string{}, baseUsers...)
							return append(users, extra...)
						}
						expectedUsernames := func(extra ...string) string {
							names := []string{}
							for _, user := range baseUsers {
								names = append(names, user[0])
							}
							names = append(names, extra...)
							sort.Strings(names)
							return strings.Join(names, ",")
						}
						passwordOfJQ := func(username string) string {
							return fmt.Sprintf(
								`.attributes.htpasswd.users[] | select(.username == %q) .password`,
								username)
						}

						// Fail another update partway, this time while adding two brand new
						// users, so that one of them is created and the other is not:
						failSecondAdd = true
						addsSeen = 0
						addedBeforeFailure = ""
						Terraform.Source(htpasswdConfig(withExtraUsers(
							[2]string{"my-user6", htpasswdValidPass2},
							[2]string{"my-user7", htpasswdValidPass2})...))
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).ToNot(BeZero())
						Expect(addedBeforeFailure).ToNot(BeEmpty())
						createdUser := addedBeforeFailure
						createdUserID := serverUsers[createdUser]
						Expect(createdUserID).ToNot(BeEmpty())
						// State follows the server: the created user is in it, the user the
						// failure stopped is not:
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							expectedUsernames(createdUser)))

						// Dropping the created user from the configuration now deletes it by
						// its server id. Without the refresh the state never learned about
						// that user, so nothing deleted it and it stayed on the cluster:
						failSecondAdd = false
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						Terraform.Source(htpasswdConfig(baseUsers...))
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(deletedIDs[deletesSoFar:]).To(ConsistOf(createdUserID))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(patchedIDs).To(HaveLen(patchesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(4))
						Expect(serverUsers).ToNot(HaveKey(createdUser))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							expectedUsernames()))

						// Fail an update partway again, then change the password of the user
						// it created. The refresh recorded that user with the password it was
						// created with, so the change is a single patch by its server id:
						failSecondAdd = true
						addsSeen = 0
						addedBeforeFailure = ""
						Terraform.Source(htpasswdConfig(withExtraUsers(
							[2]string{"my-user8", htpasswdValidPass2},
							[2]string{"my-user9", htpasswdValidPass2})...))
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).ToNot(BeZero())
						Expect(addedBeforeFailure).ToNot(BeEmpty())
						createdUser = addedBeforeFailure
						createdUserID = serverUsers[createdUser]
						Expect(createdUserID).ToNot(BeEmpty())
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							expectedUsernames(createdUser)))
						Expect(resource).To(MatchJQ(passwordOfJQ(createdUser), htpasswdValidPass2))

						failSecondAdd = false
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar = addsSeen
						Terraform.Source(htpasswdConfig(withExtraUsers(
							[2]string{createdUser, htpasswdValidPass})...))
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						// Exactly one patch, for the created user, carrying the new password:
						Expect(patchedIDs[patchesSoFar:]).To(ConsistOf(createdUserID))
						Expect(patchedPasswords).To(HaveKeyWithValue(createdUserID, htpasswdValidPass))
						Expect(addsSeen).To(Equal(postAttemptsSoFar))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(5))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(passwordOfJQ(createdUser), htpasswdValidPass))

						// Re-applying that reconciled configuration touches nothing:
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar = addsSeen
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(addsSeen).To(Equal(postAttemptsSoFar))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(patchedIDs).To(HaveLen(patchesSoFar))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(5))

						// Last, a partial failure whose refresh cannot read the user list.
						// The provider has nothing trustworthy to save, so it falls back to
						// the prior state:
						failSecondAdd = true
						failListAfterConflict = true
						addsSeen = 0
						addedBeforeFailure = ""
						Terraform.Source(htpasswdConfig(withExtraUsers(
							[2]string{createdUser, htpasswdValidPass},
							[2]string{"my-user10", htpasswdValidPass2},
							[2]string{"my-user11", htpasswdValidPass2})...))
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).ToNot(BeZero())
						Expect(addedBeforeFailure).ToNot(BeEmpty())
						Expect(failUserList).To(BeTrue())
						orphanedUser := addedBeforeFailure
						orphanedUserID := serverUsers[orphanedUser]
						Expect(orphanedUserID).ToNot(BeEmpty())
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							expectedUsernames(createdUser)))
						Expect(emptyIDRequests).To(BeEmpty())

						// With the user list readable again the next apply still converges:
						// the user created before the failure is on the server but not in
						// state, so it is patched to its planned password, and the remaining
						// user is created:
						failUserList = false
						failListAfterConflict = false
						failSecondAdd = false
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(patchedIDs[patchesSoFar:]).To(ConsistOf(orphanedUserID))
						Expect(patchedPasswords).To(HaveKeyWithValue(orphanedUserID, htpasswdValidPass2))
						Expect(addedUsernames[addsSoFar:]).To(HaveLen(1))
						Expect(addedUsernames[addsSoFar:]).ToNot(ContainElement(orphanedUser))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(7))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							expectedUsernames(createdUser, "my-user10", "my-user11")))

						// Convergence: one apply both changes the password of a user that
						// is already in state and adds a brand new user. The patch lands
						// and the add is rejected, so the state has to record the patched
						// user with its NEW password. Recording the prior password instead
						// would make every retry patch that user again, and with the add
						// still failing the apply would never converge.
						usernamesOf := func(users [][2]string) string {
							names := []string{}
							for _, user := range users {
								names = append(names, user[0])
							}
							sort.Strings(names)
							return strings.Join(names, ",")
						}
						patchedUser := "my-user"
						patchedUserID := serverUsers[patchedUser]
						Expect(patchedUserID).ToNot(BeEmpty())
						rejectedUser := "my-user12"
						// The changed user is listed right before the new one: the
						// provider walks the planned users in Go map order, which starts
						// at a random point in the order the map was built, so listing it
						// there makes the patch the first of the two in most applies.
						convergeUsers := [][2]string{
							{"my-user3", htpasswdValidPass2},
							{"my-user4", htpasswdValidPass2},
							{"my-user5", htpasswdValidPass2},
							{createdUser, htpasswdValidPass},
							{"my-user10", htpasswdValidPass2},
							{"my-user11", htpasswdValidPass2},
							{patchedUser, htpasswdValidPass2},
							{rejectedUser, htpasswdValidPass2},
						}
						failAdds = true
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						Terraform.Source(htpasswdConfig(convergeUsers...))
						// An apply in which the rejected add comes first reaches the
						// server with nothing and leaves the state untouched, so it can
						// simply be repeated until the patch is the operation that lands
						// before the failure. One apply is almost always enough; the
						// bound only keeps the spec from looping forever.
						for attempt := 0; attempt < 40 && len(patchedIDs) == patchesSoFar; attempt++ {
							runOutput = Terraform.Apply()
							Expect(runOutput.ExitCode).ToNot(BeZero())
						}
						// The patch landed, the add did not, and nothing was created:
						Expect(patchedIDs[patchesSoFar:]).To(ConsistOf(patchedUserID))
						Expect(patchedPasswords).To(HaveKeyWithValue(patchedUserID, htpasswdValidPass2))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(7))
						Expect(serverUsers).ToNot(HaveKey(rejectedUser))
						// State records the patched user with the new password, and leaves
						// out the user that was never created:
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							expectedUsernames(createdUser, "my-user10", "my-user11")))
						Expect(resource).To(MatchJQ(passwordOfJQ(patchedUser), htpasswdValidPass2))

						// The retry has one operation left: the add. The patched user is
						// not touched again, so the apply converges:
						failAdds = false
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar = addsSeen
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(patchedIDs).To(HaveLen(patchesSoFar))
						Expect(addsSeen - postAttemptsSoFar).To(Equal(1))
						Expect(addedUsernames[addsSoFar:]).To(ConsistOf(rejectedUser))
						Expect(addedPasswords).To(HaveKeyWithValue(rejectedUser, htpasswdValidPass2))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(8))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							usernamesOf(convergeUsers)))
						Expect(resource).To(MatchJQ(passwordOfJQ(patchedUser), htpasswdValidPass2))
						Expect(resource).To(MatchJQ(passwordOfJQ(rejectedUser), htpasswdValidPass2))

						// And the apply after it is a no-op:
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar = addsSeen
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(addsSeen).To(Equal(postAttemptsSoFar))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(patchedIDs).To(HaveLen(patchesSoFar))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(8))

						// A user created out of band is on the server but was never in
						// state. When the update fails before patching it, its password on
						// the server is unknown, so the refresh must leave it out of state
						// rather than claim the planned password for it. Recording the plan
						// instead would make every later plan see no difference and the
						// out-of-band password would never be corrected:
						outOfBandUser := "my-user13"
						outOfBandUserID := addUser(outOfBandUser)
						failPatches = true
						addsSoFar = len(addedUsernames)
						deletesSoFar = len(deletedIDs)
						patchesSoFar = len(patchedIDs)
						postAttemptsSoFar = addsSeen
						Terraform.Source(htpasswdConfig(append(
							append([][2]string{}, convergeUsers...),
							[2]string{outOfBandUser, htpasswdValidPass})...))
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).ToNot(BeZero())
						// The out-of-band user is the only user the plan changes, so it is
						// the only patch the update attempts, and it is rejected:
						Expect(rejectedPatchIDs).To(ConsistOf(outOfBandUserID))
						Expect(patchedIDs).To(HaveLen(patchesSoFar))
						Expect(addsSeen).To(Equal(postAttemptsSoFar))
						Expect(addedUsernames).To(HaveLen(addsSoFar))
						Expect(deletedIDs).To(HaveLen(deletesSoFar))
						Expect(emptyIDRequests).To(BeEmpty())
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(
							`[.attributes.htpasswd.users[].username] | sort | join(",")`,
							usernamesOf(convergeUsers)))

						// Because it stayed out of state, the next apply still patches it to
						// the planned password instead of silently accepting the drift:
						failPatches = false
						patchesSoFar = len(patchedIDs)
						runOutput = Terraform.Apply()
						Expect(runOutput.ExitCode).To(BeZero())
						Expect(patchedIDs[patchesSoFar:]).To(ConsistOf(outOfBandUserID))
						Expect(patchedPasswords).To(HaveKeyWithValue(outOfBandUserID, htpasswdValidPass))
						Expect(emptyIDRequests).To(BeEmpty())
						Expect(serverUsers).To(HaveLen(9))
						resource = Terraform.Resource("rhcs_identity_provider", "my_idp")
						Expect(resource).To(MatchJQ(passwordOfJQ(outOfBandUser), htpasswdValidPass))

						Expect(decodeErrors).To(BeEmpty())
					})
				})

				It("Should create provider without hosted_domain when mapping_method is set to 'lookup'", func() {
					// Prepare the server:
					TestServer.AppendHandlers(
						CombineHandlers(
							VerifyRequest(
								http.MethodPost,
								"/api/clusters_mgmt/v1/clusters/123/identity_providers",
							),
							VerifyJSON(`{
    			    	      "kind": "IdentityProvider",
    			    	      "type": "GoogleIdentityProvider",
    			    	      "name": "my-ip",
                              "mapping_method": "lookup",
    			    	      "google": {
    			    	        "client_id": "test-client",
    			    	        "client_secret": "test-secret"
    			    	      }
    			    	    }`),
							RespondWithJSON(http.StatusOK, `{
    			    	      "id": "456",
    			    	      "name": "my-ip",
                              "mapping_method": "lookup",
    			    	      "google": {
    			    	        "client_id": "test-client",
    			    	        "client_secret": "test-secret"
    			    	      }
    			    	    }`),
						),
					)

					// Run the apply command:
					Terraform.Source(`
    		          resource "rhcs_identity_provider" "my_idp" {
    		            cluster = "123"
    		            name    = "my-ip"
                        mapping_method = "lookup"
    		            google = {
    		        	  client_id = "test-client"
    		        	  client_secret = "test-secret"
    		            }
    		          }
    		        `)
					runOutput := Terraform.Apply()
					Expect(runOutput.ExitCode).To(BeZero())
				})
			})
		})

		It("Can create an OpenID identity provider", func() {
			// Prepare the server:
			TestServer.AppendHandlers(
				CombineHandlers(
					VerifyRequest(
						http.MethodPost,
						"/api/clusters_mgmt/v1/clusters/123/identity_providers",
					),
					VerifyJSON(`{
    				  "kind": "IdentityProvider",
    				  "type": "OpenIDIdentityProvider",
                      "mapping_method": "claim",
    				  "name": "my-ip",
    				  "open_id": {
    					"ca": "test_ca",
    					"claims": {
    						"email": [
    							"email"
    						],
    						"groups": [
    							"admins"
    						],
    						"name": [
    							"name",
    							"email"
    						],
    						"preferred_username": [
    							"preferred_username",
    							"email"
    						]
    					},
    					"client_id": "test_client",
    					"client_secret": "test_secret",
    					"extra_authorize_parameters": {
    					  "test_key": "test_value"
    					},
    					"extra_scopes": [
    					  "email",
    					  "profile"
    					],
    					"issuer": "https://test.okta.com"
    					}
    				}`),
					RespondWithJSON(http.StatusOK, `{
    					"kind": "IdentityProvider",
    					"type": "OpenIDIdentityProvider",
    					"href": "/api/clusters_mgmt/v1/clusters/123/identity_providers/456",
    					"id": "456",
    					"name": "my-ip",
                        "mapping_method": "claim",
    					"open_id": {
    						"claims": {
    							"email": [
    								"email"
    							],
    							"groups": [
    								"admins"
    							],
    							"name": [
    								"name",
    								"email"
    							],
    							"preferred_username": [
    								"preferred_username",
    								"email"
    							]
    						},
    						"client_id": "test_client",
    						"extra_authorize_parameters": {
    							"test_key": "test_value"
    						},
    						"extra_scopes": [
    							"email",
    							"profile"
    						],
    						"issuer": "https://test.okta.com"
    					}
    				}`),
				),
			)

			// Run the apply command:
			Terraform.Source(`
    		  resource "rhcs_identity_provider" "my_idp" {
    		    cluster    				= "123"
    		    name       				= "my-ip"
    		    openid = {
    				ca            						= "test_ca"
    				issuer								= "https://test.okta.com"
    				client_id 							= "test_client"
    				client_secret						= "test_secret"
    				extra_scopes 						= ["email","profile"]
    				extra_authorize_parameters 			= {
    					test_key              = "test_value"
    		      	}
    				claims = {
    					email              = ["email"]
    					groups			   = ["admins"]
    					name               = ["name","email"]
    					preferred_username = ["preferred_username","email"]
    		      	}
    		    }
    		  }
    		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).To(BeZero())
			resource := Terraform.Resource("rhcs_identity_provider", "my_idp")
			Expect(resource).To(MatchJQ(`.attributes.openid.extra_authorize_parameters.test_key`, "test_value"))
		})

		It("Should fail with invalid mapping_method", func() {
			// Run the apply command:
			Terraform.Source(`
    		  resource "rhcs_identity_provider" "my_idp" {
    		    cluster = "123"
    		    name    = "my-ip"
                mapping_method = "invalid"
    		    htpasswd = {
                  users = [{
                    username = "my-user"
                    password = "` + htpasswdValidPass + `"
                  }]
    		    }
    		  }
    		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring(`Attribute mapping_method value must be one of:`)
		})
		It("Should fail with invalid htpasswd password", func() {
			// Run the apply command:
			Terraform.Source(`
    		  resource "rhcs_identity_provider" "my_idp" {
    		    cluster = "123"
    		    name    = "my-ip"
                mapping_method = "claim"
    		    htpasswd = {
                  users = [{
                    username = "my-user"
                    password = "` + htpasswdInValidPass + `"
                  }]
    		    }
    		  }
    		`)
			runOutput := Terraform.Apply()
			Expect(runOutput.ExitCode).ToNot(BeZero())
			runOutput.VerifyErrorContainsSubstring("Attribute htpasswd.users[0].password password must contain uppercase")
			runOutput.VerifyErrorContainsSubstring("Attribute htpasswd.users[0].password string length must be at least 14")
		})
	})
})

// Verifies that non-HTPasswd IDP changes trigger destroy+create (RequiresReplace),
// and that HTPasswd user changes remain in-place updates.
var _ = Describe("Identity provider replacement", func() {

	// clusterReadyHandlers returns two mock handlers that satisfy the
	// cluster-existence check and cluster-ready poll that Create performs.
	clusterReadyHandlers := func() []http.HandlerFunc {
		h := CombineHandlers(
			VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
			RespondWithJSON(http.StatusOK, `{
				"id": "123",
				"name": "my-cluster",
				"state": "ready"
			}`),
		)
		return []http.HandlerFunc{h, h}
	}

	// --- GitLab ---

	It("Forces replacement when GitLab configuration changes", func() {
		gitlabIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"gitlab": {
				"ca": "test-ca",
				"url": "https://test.gitlab.com",
				"client_id": "test-client",
				"client_secret": "test-secret"
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, gitlabIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, gitlabIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster       = "123"
		    name          = "my-ip"
		    gitlab = {
		      ca            = "test-ca"
		      url           = "https://test.gitlab.com"
		      client_id     = "test-client"
		      client_secret = "test-secret"
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster       = "123"
		    name          = "my-ip"
		    gitlab = {
		      ca            = "test-ca"
		      url           = "https://test.gitlab.com"
		      client_id     = "changed-client"
		      client_secret = "test-secret"
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	// --- OpenID ---

	It("Forces replacement when OpenID configuration changes", func() {
		openidIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"open_id": {
				"ca": "test_ca",
				"claims": {
					"email": ["email"],
					"name": ["name"],
					"preferred_username": ["preferred_username"]
				},
				"client_id": "test_client",
				"issuer": "https://test.okta.com"
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, openidIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, openidIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    openid = {
		      ca            = "test_ca"
		      issuer        = "https://test.okta.com"
		      client_id     = "test_client"
		      client_secret = "test_secret"
		      claims = {
		        email              = ["email"]
		        name               = ["name"]
		        preferred_username = ["preferred_username"]
		      }
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    openid = {
		      ca            = "test_ca"
		      issuer        = "https://changed.okta.com"
		      client_id     = "test_client"
		      client_secret = "test_secret"
		      claims = {
		        email              = ["email"]
		        name               = ["name"]
		        preferred_username = ["preferred_username"]
		      }
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	It("Executes delete then create when OpenID configuration changes", func() {
		openidIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"open_id": {
				"ca": "test_ca",
				"claims": {
					"email": ["email"],
					"name": ["name"],
					"preferred_username": ["preferred_username"]
				},
				"client_id": "test_client",
				"issuer": "https://test.okta.com"
			}
		}`
		newOpenidIDPResponse := `{
			"id": "789",
			"name": "my-ip",
			"mapping_method": "claim",
			"open_id": {
				"ca": "test_ca",
				"claims": {
					"email": ["email"],
					"name": ["name"],
					"preferred_username": ["preferred_username"]
				},
				"client_id": "test_client",
				"issuer": "https://changed.okta.com"
			}
		}`

		TestServer.AppendHandlers(
			// Create
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, openidIDPResponse),
			),
			// Refresh read before replacement
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, openidIDPResponse),
			),
			// Destroy
			CombineHandlers(
				VerifyRequest(http.MethodDelete, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusNoContent, "{}"),
			),
			// Re-create
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, newOpenidIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    openid = {
		      ca            = "test_ca"
		      issuer        = "https://test.okta.com"
		      client_id     = "test_client"
		      client_secret = "test_secret"
		      claims = {
		        email              = ["email"]
		        name               = ["name"]
		        preferred_username = ["preferred_username"]
		      }
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    openid = {
		      ca            = "test_ca"
		      issuer        = "https://changed.okta.com"
		      client_id     = "test_client"
		      client_secret = "test_secret"
		      claims = {
		        email              = ["email"]
		        name               = ["name"]
		        preferred_username = ["preferred_username"]
		      }
		    }
		  }
		`)
		runOutput = Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())
	})

	// --- GitHub ---

	It("Forces replacement when GitHub configuration changes", func() {
		githubIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"github": {
				"ca": "test-ca",
				"client_id": "test-client",
				"client_secret": "test-secret",
				"organizations": ["my-org"]
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, githubIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, githubIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    github = {
		      ca            = "test-ca"
		      client_id     = "test-client"
		      client_secret = "test-secret"
		      organizations = ["my-org"]
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    github = {
		      ca            = "test-ca"
		      client_id     = "changed-client"
		      client_secret = "test-secret"
		      organizations = ["my-org"]
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	// --- Google ---

	It("Forces replacement when Google configuration changes", func() {
		googleIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"google": {
				"client_id": "test-client",
				"client_secret": "test-secret",
				"hosted_domain": "example.com"
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, googleIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, googleIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    google = {
		      client_id     = "test-client"
		      client_secret = "test-secret"
		      hosted_domain = "example.com"
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    google = {
		      client_id     = "changed-client"
		      client_secret = "test-secret"
		      hosted_domain = "example.com"
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	// --- LDAP ---

	It("Forces replacement when LDAP configuration changes", func() {
		ldapIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"ldap": {
				"ca": "my-ca",
				"insecure": false,
				"url": "ldap://my-server.com",
				"attributes": {
					"id": ["dn"],
					"email": ["mail"],
					"name": ["cn"],
					"preferred_username": ["uid"]
				}
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, ldapIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, ldapIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    ldap = {
		      insecure = false
		      ca       = "my-ca"
		      url      = "ldap://my-server.com"
		      attributes = {
		        id                 = ["dn"]
		        email              = ["mail"]
		        name               = ["cn"]
		        preferred_username = ["uid"]
		      }
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    ldap = {
		      insecure = false
		      ca       = "my-ca"
		      url      = "ldap://changed-server.com"
		      attributes = {
		        id                 = ["dn"]
		        email              = ["mail"]
		        name               = ["cn"]
		        preferred_username = ["uid"]
		      }
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	// --- Name and mapping_method ---

	It("Forces replacement when name changes", func() {
		gitlabIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"gitlab": {
				"ca": "test-ca",
				"url": "https://test.gitlab.com",
				"client_id": "test-client",
				"client_secret": "test-secret"
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, gitlabIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, gitlabIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster       = "123"
		    name          = "my-ip"
		    gitlab = {
		      ca            = "test-ca"
		      url           = "https://test.gitlab.com"
		      client_id     = "test-client"
		      client_secret = "test-secret"
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster       = "123"
		    name          = "my-ip-renamed"
		    gitlab = {
		      ca            = "test-ca"
		      url           = "https://test.gitlab.com"
		      client_id     = "test-client"
		      client_secret = "test-secret"
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	It("Forces replacement when mapping_method changes", func() {
		gitlabIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"gitlab": {
				"ca": "test-ca",
				"url": "https://test.gitlab.com",
				"client_id": "test-client",
				"client_secret": "test-secret"
			}
		}`

		TestServer.AppendHandlers(
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, gitlabIDPResponse),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, gitlabIDPResponse),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster        = "123"
		    name           = "my-ip"
		    mapping_method = "claim"
		    gitlab = {
		      ca            = "test-ca"
		      url           = "https://test.gitlab.com"
		      client_id     = "test-client"
		      client_secret = "test-secret"
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster        = "123"
		    name           = "my-ip"
		    mapping_method = "add"
		    gitlab = {
		      ca            = "test-ca"
		      url           = "https://test.gitlab.com"
		      client_id     = "test-client"
		      client_secret = "test-secret"
		    }
		  }
		`)
		runOutput = Terraform.Run("plan", "-detailed-exitcode")
		Expect(runOutput.ExitCode).To(Equal(2))
		runOutput.VerifyOutputContainsSubstring("forces replacement")
	})

	// --- HTPasswd (negative test) ---

	// Verifies that modifying HTPasswd users triggers an in-place update, not a
	// resource replacement. If RequiresReplace were set on htpasswd, Terraform
	// would attempt to DELETE the IDP resource itself, which would fail because
	// only user-level update handlers are registered.
	It("Does not force replacement when HTPasswd users change", func() {
		htpasswdIDPResponse := `{
			"id": "456",
			"name": "my-ip",
			"mapping_method": "claim",
			"htpasswd": {
				"users": {
					"items": [{"username": "my-user", "password": "` + htpasswdValidPass + `"}]
				}
			}
		}`

		TestServer.AppendHandlers(
			// Create
			clusterReadyHandlers()[0],
			clusterReadyHandlers()[1],
			CombineHandlers(
				VerifyRequest(http.MethodPost, "/api/clusters_mgmt/v1/clusters/123/identity_providers"),
				RespondWithJSON(http.StatusOK, htpasswdIDPResponse),
			),
			// Refresh read
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456"),
				RespondWithJSON(http.StatusOK, htpasswdIDPResponse),
			),
			// Update: list htpasswd users (called twice by htPasswdUserListToStringMaps)
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456/htpasswd_users"),
				RespondWithJSON(http.StatusOK, `{
					"kind": "HTPasswdUserList",
					"items": [{"id": "user-1", "username": "my-user"}]
				}`),
			),
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456/htpasswd_users"),
				RespondWithJSON(http.StatusOK, `{
					"kind": "HTPasswdUserList",
					"items": [{"id": "user-1", "username": "my-user"}]
				}`),
			),
			// Update: patch user password
			CombineHandlers(
				VerifyRequest(http.MethodPatch, "/api/clusters_mgmt/v1/clusters/123/identity_providers/456/htpasswd_users/user-1"),
				RespondWithJSON(http.StatusOK, `{"id": "user-1", "username": "my-user"}`),
			),
		)

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    htpasswd = {
		      users = [{
		        username = "my-user"
		        password = "` + htpasswdValidPass + `"
		      }]
		    }
		  }
		`)
		runOutput := Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())

		Terraform.Source(`
		  resource "rhcs_identity_provider" "my_idp" {
		    cluster = "123"
		    name    = "my-ip"
		    htpasswd = {
		      users = [{
		        username = "my-user"
		        password = "` + htpasswdValidPass2 + `"
		      }]
		    }
		  }
		`)
		runOutput = Terraform.Apply()
		Expect(runOutput.ExitCode).To(BeZero())
	})
})

var _ = Describe("Identity provider import", func() {
	template := `{
	  "id": "123",
	  "external_id": "123",
	  "infra_id": "my-cluster-123",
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
		  "id": "openshift-4.8.0"
	  },
      "dns" : {
          "base_domain": "mycluster-api.example.com"
      }
	}`

	It("Can import an identity provider", func() {
		// Prepare the server:
		TestServer.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
				RespondWithJSON(http.StatusOK, template),
			),
			// List IDPs to map name to ID:
			CombineHandlers(
				VerifyRequest(
					http.MethodGet,
					"/api/clusters_mgmt/v1/clusters/123/identity_providers",
				),
				RespondWithJSON(http.StatusOK, `{
					"kind": "IdentityProviderList",
					"href": "/api/clusters_mgmt/v1/clusters/24vg6o424djht8h6lpoli2urg69t7vnt/identity_providers",
					"page": 1,
					"size": 1,
					"total": 1,
					"items": [
						{
						"kind": "IdentityProvider",
						"type": "GithubIdentityProvider",
						"href": "/api/clusters_mgmt/v1/clusters/24vg6o424djht8h6lpoli2urg69t7vnt/identity_providers/24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
						"id": "24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
						"name": "my-ip",
						"mapping_method": "claim",
						"github": {
							"client_id": "99999",
							"organizations": [
								"myorg"
							]
						}
						}
					]
				}`),
			),
			// Read the IDP to load the current state:
			CombineHandlers(
				VerifyRequest(
					http.MethodGet,
					"/api/clusters_mgmt/v1/clusters/123/identity_providers/24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
				),
				RespondWithJSON(http.StatusOK, `{
					"kind": "IdentityProvider",
					"type": "GithubIdentityProvider",
					"href": "/api/clusters_mgmt/v1/clusters/24vg6o424djht8h6lpoli2urg69t7vnt/identity_providers/24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
					"id": "24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
					"name": "my-ip",
					"mapping_method": "claim",
					"github": {
						"client_id": "99999",
						"organizations": [
							"myorg"
						]
					}
				}`),
			),
		)

		Terraform.Source(`
			resource "rhcs_identity_provider" "my-ip" {
				# (resource arguments)
			}
		`)
		runOutput := Terraform.Import("rhcs_identity_provider.my-ip", "123,my-ip")
		Expect(runOutput.ExitCode).To(BeZero())
		resource := Terraform.Resource("rhcs_identity_provider", "my-ip")
		Expect(resource).To(MatchJQ(".attributes.name", "my-ip"))
		Expect(resource).To(MatchJQ(".attributes.github.client_id", "99999"))
	})

	It("Is an error if the identity provider isn't found", func() {
		// Prepare the server:
		TestServer.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
				RespondWithJSON(http.StatusOK, template),
			),
			// List IDPs to map name to ID:
			CombineHandlers(
				VerifyRequest(
					http.MethodGet,
					"/api/clusters_mgmt/v1/clusters/123/identity_providers",
				),
				RespondWithJSON(http.StatusOK, `{
					"kind": "IdentityProviderList",
					"href": "/api/clusters_mgmt/v1/clusters/24vg6o424djht8h6lpoli2urg69t7vnt/identity_providers",
					"page": 1,
					"size": 1,
					"total": 1,
					"items": [
						{
						"kind": "IdentityProvider",
						"type": "GithubIdentityProvider",
						"href": "/api/clusters_mgmt/v1/clusters/24vg6o424djht8h6lpoli2urg69t7vnt/identity_providers/24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
						"id": "24vgs9hgnl5bukujvkcmgkvfgc01ss0r",
						"name": "my-ip",
						"mapping_method": "claim",
						"github": {
							"client_id": "99999",
							"organizations": [
								"myorg"
							]
						}
						}
					]
				}`),
			),
		)

		Terraform.Source(`
			resource "rhcs_identity_provider" "my-ip" {
				# (resource arguments)
			}
		`)
		runOutput := Terraform.Import("rhcs_identity_provider.my-ip", "123,notfound")
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("identity provider 'notfound' not found")
	})

	It("import for non exist cluster - should fail", func() {
		// Prepare the server:
		TestServer.AppendHandlers(
			CombineHandlers(
				VerifyRequest(http.MethodGet, "/api/clusters_mgmt/v1/clusters/123"),
				RespondWithJSON(http.StatusNotFound, template),
			),
		)

		Terraform.Source(`
			resource "rhcs_identity_provider" "my-ip" {
				# (resource arguments)
			}
		`)
		runOutput := Terraform.Import("rhcs_identity_provider.my-ip", "123,notfound")
		Expect(runOutput.ExitCode).NotTo(BeZero())
		runOutput.VerifyErrorContainsSubstring("Cluster 123 not found, error: status is 404 and identifier is '123'")
	})
})

var _ = Describe("Identity provider sensitive attributes", func() {
	const openidSource = `
		resource "rhcs_identity_provider" "my_ip" {
			cluster = "123"
			name    = "my-ip"
			openid = {
				ca            = "test-ca"
				client_id     = "test_client"
				client_secret = "test_secret"
				issuer        = "https://test.okta.com"
				claims = {
					email = ["email"]
				}
			}
		}
	`

	It("redacts the openid ca in the plan", func() {
		Terraform.Source(openidSource)
		runOutput := Terraform.Run("plan")
		Expect(runOutput.ExitCode).To(BeZero())
		runOutput.VerifyOutputContainsSubstring("ca            = (sensitive value)")
	})

	It("fails when an output exposes the openid ca without sensitive = true", func() {
		Terraform.Source(openidSource + `
		output "ca" {
			value = rhcs_identity_provider.my_ip.openid.ca
		}
		`)
		runOutput := Terraform.Run("plan")
		Expect(runOutput.ExitCode).ToNot(BeZero())
		runOutput.VerifyErrorContainsSubstring("Output refers to sensitive values")
	})
})
