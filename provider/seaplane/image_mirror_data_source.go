// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/providerdata"
)

var _ datasource.DataSource = (*ImageMirrorSeaplaneDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*ImageMirrorSeaplaneDataSource)(nil)

// ImageMirrorSeaplaneDataSource lists the Day 2 image mirrors configured on a
// Seaplane cluster.
type ImageMirrorSeaplaneDataSource struct {
	client *SeaplaneImageMirrorClient
}

// NewImageMirrors returns the rhcs_image_mirrors_seaplane data source.
func NewImageMirrors() datasource.DataSource {
	return &ImageMirrorSeaplaneDataSource{}
}

func (d *ImageMirrorSeaplaneDataSource) Metadata(
	_ context.Context,
	req datasource.MetadataRequest,
	resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_image_mirrors_seaplane"
}

func (d *ImageMirrorSeaplaneDataSource) Schema(
	_ context.Context,
	_ datasource.SchemaRequest,
	resp *datasource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the Day 2 image mirrors (ImageDigestMirrorSet entries) configured on a Seaplane cluster.",
		Attributes: map[string]schema.Attribute{
			imageMirrorAttrClusterName: schema.StringAttribute{
				MarkdownDescription: "Name of the Seaplane cluster whose image mirrors are listed.",
				Required:            true,
			},
			"image_mirrors": schema.ListNestedAttribute{
				MarkdownDescription: "Image mirrors configured on the cluster, sorted by id by the Platform API.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						imageMirrorAttrID: schema.StringAttribute{
							MarkdownDescription: "Customer-provided mirror identifier.",
							Computed:            true,
						},
						imageMirrorAttrType: schema.StringAttribute{
							MarkdownDescription: "Mirror type (`digest`).",
							Computed:            true,
						},
						imageMirrorAttrSource: schema.StringAttribute{
							MarkdownDescription: "Registry repository that is mirrored.",
							Computed:            true,
						},
						imageMirrorAttrMirrors: schema.ListAttribute{
							MarkdownDescription: "Registry repositories that serve the source.",
							ElementType:         types.StringType,
							Computed:            true,
						},
						imageMirrorAttrCreationTimestamp: schema.StringAttribute{
							MarkdownDescription: "RFC3339 timestamp recorded when the mirror was created.",
							Computed:            true,
						},
						imageMirrorAttrLastUpdateTimestamp: schema.StringAttribute{
							MarkdownDescription: "RFC3339 timestamp recorded when the mirror was last updated.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *ImageMirrorSeaplaneDataSource) Configure(
	_ context.Context,
	req datasource.ConfigureRequest,
	resp *datasource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		return
	}

	shared, ok := req.ProviderData.(*providerdata.ProviderSharedData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected data source configure type",
			fmt.Sprintf("Expected *providerdata.ProviderSharedData, got: %T", req.ProviderData),
		)
		return
	}
	if shared.SeaplaneHTTPClient == nil || shared.SeaplaneURL == "" {
		resp.Diagnostics.AddError(
			"Seaplane not configured",
			"The seaplane_url provider attribute is required to read image mirrors. "+
				"Set it explicitly in the provider configuration or via the RHCS_SEAPLANE_URL environment variable.",
		)
		return
	}

	d.client = NewSeaplaneImageMirrorClient(shared.SeaplaneURL, shared.SeaplaneHTTPClient)
}

func (d *ImageMirrorSeaplaneDataSource) Read(
	ctx context.Context,
	req datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	var data ImageMirrorSeaplaneDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mirrors, err := d.client.List(ctx, data.ClusterName.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to list image mirrors for cluster %q", data.ClusterName.ValueString()),
			err.Error(),
		)
		return
	}

	items := make([]ImageMirrorSeaplaneModel, 0, len(mirrors))
	for i := range mirrors {
		mirror := &mirrors[i]
		listValue, listDiags := types.ListValueFrom(ctx, types.StringType, mirror.Mirrors)
		resp.Diagnostics.Append(listDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, ImageMirrorSeaplaneModel{
			ID:                  types.StringValue(mirror.ID),
			Type:                types.StringValue(mirror.Type),
			Source:              types.StringValue(mirror.Source),
			Mirrors:             listValue,
			CreationTimestamp:   types.StringValue(mirror.CreationTimestamp),
			LastUpdateTimestamp: types.StringValue(mirror.LastUpdateTimestamp),
		})
	}

	imageMirrors, listDiags := types.ListValueFrom(ctx, types.ObjectType{
		AttrTypes: imageMirrorSeaplaneModelAttrTypes(ctx),
	}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ImageMirrors = imageMirrors
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
