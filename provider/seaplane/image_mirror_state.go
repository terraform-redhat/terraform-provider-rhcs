// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	imageMirrorAttrClusterName         = "cluster_name"
	imageMirrorAttrID                  = "id"
	imageMirrorAttrType                = "type"
	imageMirrorAttrSource              = "source"
	imageMirrorAttrMirrors             = "mirrors"
	imageMirrorAttrCreationTimestamp   = "creation_timestamp"
	imageMirrorAttrLastUpdateTimestamp = "last_update_timestamp"

	imageMirrorTypeDigest = "digest"
)

// ImageMirrorSeaplaneState is the Terraform state for
// rhcs_image_mirror_seaplane.
type ImageMirrorSeaplaneState struct {
	ClusterName         types.String `tfsdk:"cluster_name"`
	ID                  types.String `tfsdk:"id"`
	Type                types.String `tfsdk:"type"`
	Source              types.String `tfsdk:"source"`
	Mirrors             types.List   `tfsdk:"mirrors"`
	CreationTimestamp   types.String `tfsdk:"creation_timestamp"`
	LastUpdateTimestamp types.String `tfsdk:"last_update_timestamp"`
}

// ImageMirrorSeaplaneDataSourceModel is the configuration/state of
// rhcs_image_mirrors_seaplane.
type ImageMirrorSeaplaneDataSourceModel struct {
	ClusterName  types.String `tfsdk:"cluster_name"`
	ImageMirrors types.List   `tfsdk:"image_mirrors"`
}

// ImageMirrorSeaplaneModel is one entry of the image_mirrors list.
type ImageMirrorSeaplaneModel struct {
	ID                  types.String `tfsdk:"id"`
	Type                types.String `tfsdk:"type"`
	Source              types.String `tfsdk:"source"`
	Mirrors             types.List   `tfsdk:"mirrors"`
	CreationTimestamp   types.String `tfsdk:"creation_timestamp"`
	LastUpdateTimestamp types.String `tfsdk:"last_update_timestamp"`
}

func imageMirrorSeaplaneModelAttrTypes(_ context.Context) map[string]attr.Type {
	return map[string]attr.Type{
		imageMirrorAttrID:                  types.StringType,
		imageMirrorAttrType:                types.StringType,
		imageMirrorAttrSource:              types.StringType,
		imageMirrorAttrMirrors:             types.ListType{ElemType: types.StringType},
		imageMirrorAttrCreationTimestamp:   types.StringType,
		imageMirrorAttrLastUpdateTimestamp: types.StringType,
	}
}
