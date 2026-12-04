// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec/manifests"
)

// SeaplaneImageMirrorArgs drives the rhcs_image_mirror_seaplane Terraform
// manifest used by the Seaplane image mirror e2e spec.
type SeaplaneImageMirrorArgs struct {
	SeaplaneURL *string   `hcl:"seaplane_url"`
	AWSRegion   *string   `hcl:"aws_region"`
	ClusterName *string   `hcl:"cluster_name"`
	ID          *string   `hcl:"id"`
	Type        *string   `hcl:"type"`
	Source      *string   `hcl:"source_registry"`
	Mirrors     *[]string `hcl:"mirrors"`
}

// SeaplaneImageMirrorOutput mirrors the manifest outputs.
type SeaplaneImageMirrorOutput struct {
	ID                  string   `json:"id,omitempty"`
	ClusterName         string   `json:"cluster_name,omitempty"`
	Type                string   `json:"type,omitempty"`
	Source              string   `json:"source,omitempty"`
	Mirrors             []string `json:"mirrors,omitempty"`
	CreationTimestamp   string   `json:"creation_timestamp,omitempty"`
	LastUpdateTimestamp string   `json:"last_update_timestamp,omitempty"`
}

// SeaplaneImageMirrorService manages one Day 2 image mirror through Terraform.
type SeaplaneImageMirrorService interface {
	Init() error
	Plan(args *SeaplaneImageMirrorArgs) (string, error)
	Apply(args *SeaplaneImageMirrorArgs) (string, error)
	Output() (*SeaplaneImageMirrorOutput, error)
	Destroy() (string, error)

	ReadTFVars() (*SeaplaneImageMirrorArgs, error)
	DeleteTFVars() error
}

type seaplaneImageMirrorService struct {
	tfExecutor TerraformExecutor
}

// NewSeaplaneImageMirrorService creates the service in its own workspace.
func NewSeaplaneImageMirrorService(tfWorkspace string) (SeaplaneImageMirrorService, error) {
	svc := &seaplaneImageMirrorService{
		tfExecutor: NewTerraformExecutor(
			tfWorkspace,
			manifests.GetImageMirrorManifestsDir(constants.SEAPLANE),
		),
	}
	err := svc.Init()
	return svc, err
}

func (svc *seaplaneImageMirrorService) Init() error {
	_, err := svc.tfExecutor.RunTerraformInit()
	return err
}

func (svc *seaplaneImageMirrorService) Plan(args *SeaplaneImageMirrorArgs) (string, error) {
	return svc.tfExecutor.RunTerraformPlan(args)
}

func (svc *seaplaneImageMirrorService) Apply(args *SeaplaneImageMirrorArgs) (string, error) {
	return svc.tfExecutor.RunTerraformApply(args)
}

func (svc *seaplaneImageMirrorService) Output() (*SeaplaneImageMirrorOutput, error) {
	var output SeaplaneImageMirrorOutput
	if err := svc.tfExecutor.RunTerraformOutputIntoObject(&output); err != nil {
		return nil, err
	}
	return &output, nil
}

func (svc *seaplaneImageMirrorService) Destroy() (string, error) {
	return svc.tfExecutor.RunTerraformDestroy()
}

func (svc *seaplaneImageMirrorService) ReadTFVars() (*SeaplaneImageMirrorArgs, error) {
	args := &SeaplaneImageMirrorArgs{}
	if err := svc.tfExecutor.ReadTerraformVars(args); err != nil {
		return nil, err
	}
	return args, nil
}

func (svc *seaplaneImageMirrorService) DeleteTFVars() error {
	return svc.tfExecutor.DeleteTerraformVars()
}

// NewSeaplaneImageMirrorArgs builds args for a digest mirror entry.
func NewSeaplaneImageMirrorArgs(
	seaplaneURL, awsRegion, clusterName, id, source string,
	mirrors []string,
) *SeaplaneImageMirrorArgs {
	return &SeaplaneImageMirrorArgs{
		SeaplaneURL: new(seaplaneURL),
		AWSRegion:   new(awsRegion),
		ClusterName: new(clusterName),
		ID:          new(id),
		Type:        new("digest"),
		Source:      new(source),
		Mirrors:     &mirrors,
	}
}
