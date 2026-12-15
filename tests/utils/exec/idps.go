// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec/manifests"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
)

type IDPArgs struct {
	ClusterID      *string           `hcl:"cluster_id"`
	Name           *string           `hcl:"name"`
	ID             *string           `hcl:"id"`
	CA             *string           `hcl:"ca"`
	LDAPAttributes *LDAPAttributes   `hcl:"attributes"`
	ClientID       *string           `hcl:"client_id"`
	ClientSecret   *string           `hcl:"client_secret"`
	Organizations  *[]string         `hcl:"organizations"`
	HostedDomain   *string           `hcl:"hosted_domain"`
	Insecure       *bool             `hcl:"insecure"`
	MappingMethod  *string           `hcl:"mapping_method"`
	HtpasswdUsers  *[]HTPasswordUser `hcl:"htpasswd_users"`
	URL            *string           `hcl:"idp_url"`
}

type HTPasswordUser struct {
	Username *string `cty:"username"`
	Password *string `cty:"password"`
}

type LDAPAttributes struct {
	Emails             *[]string `cty:"email"`
	IDs                *[]string `cty:"id"`
	Names              *[]string `cty:"name"`
	PreferredUsernames *[]string `cty:"preferred_username"`
}

// for now holds only ID, additional vars might be needed in the future
type IDPOutput struct {
	ID       string `json:"idp_id,omitempty"`
	GoogleID string `json:"idp_google_id,omitempty"`
	LDAPID   string `json:"idp_ldap_id,omitempty"`
}

type IDPService interface {
	Init() error
	Plan(args *IDPArgs) (string, error)
	Apply(args *IDPArgs) (string, error)
	Output() (*IDPOutput, error)
	Destroy() (string, error)

	GetStateResource(resourceType string, resoureName string) (any, error)

	ReadTFVars() (*IDPArgs, error)
	DeleteTFVars() error
}

type idpService struct {
	tfExecutor TerraformExecutor
}

func NewIDPService(tfWorkspace string, clusterType constants.ClusterType, idpType constants.IDPType) (IDPService, error) {
	svc := &idpService{
		tfExecutor: NewTerraformExecutor(tfWorkspace, manifests.GetIDPManifestsDir(clusterType, idpType)),
	}
	err := svc.Init()
	return svc, err
}

func (svc *idpService) Init() (err error) {
	_, err = svc.tfExecutor.RunTerraformInit()
	return
}

func (svc *idpService) Plan(args *IDPArgs) (string, error) {
	return svc.tfExecutor.RunTerraformPlan(args)
}

// Apply creates or updates the IDP. Classic clusters reject an IDP mutation with a
// CLUSTERS-MGMT-409 while a previous IDP update is still being applied, so the apply
// is retried until that update has settled. Every other apply failure, including the
// schema and validator diagnostics the negative cases assert on, is returned on the
// first attempt.
func (svc *idpService) Apply(args *IDPArgs) (string, error) {
	return helper.RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
		return svc.tfExecutor.RunTerraformApply(args)
	})
}

func (svc *idpService) Output() (*IDPOutput, error) {
	var output IDPOutput
	err := svc.tfExecutor.RunTerraformOutputIntoObject(&output)
	if err != nil {
		return nil, err
	}
	return &output, nil
}

// Destroy removes the IDP. It is retried on the same lease conflict as Apply because
// the specs destroy right after their last apply, and a conflict here would leave the
// IDP behind on the shared cluster. The specs reuse fixed IDP names, so a leaked IDP
// turns into a permanent "already exists" conflict on the next run.
func (svc *idpService) Destroy() (string, error) {
	return helper.RetryOnIDPConflict("terraform destroy (idp)", func() (string, error) {
		return svc.tfExecutor.RunTerraformDestroy()
	})
}

func (svc *idpService) GetStateResource(resourceType string, resoureName string) (any, error) {
	return svc.tfExecutor.GetStateResource(resourceType, resoureName)
}

func (svc *idpService) ReadTFVars() (*IDPArgs, error) {
	args := &IDPArgs{}
	err := svc.tfExecutor.ReadTerraformVars(args)
	return args, err
}

func (svc *idpService) DeleteTFVars() error {
	return svc.tfExecutor.DeleteTerraformVars()
}
