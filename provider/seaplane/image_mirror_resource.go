// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/providerdata"
)

// imageMirrorIDRE mirrors the Platform API id convention: lowercase
// alphanumeric and hyphens, up to 63 characters, starting and ending with an
// alphanumeric character.
var imageMirrorIDRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

var imageMirrorIDMessage = "must be lowercase alphanumeric characters or '-', " +
	"start and end with an alphanumeric character, and be at most 63 characters"

var (
	_ resource.Resource                = (*ImageMirrorSeaplaneResource)(nil)
	_ resource.ResourceWithConfigure   = (*ImageMirrorSeaplaneResource)(nil)
	_ resource.ResourceWithImportState = (*ImageMirrorSeaplaneResource)(nil)
)

// ImageMirrorSeaplaneResource manages one Day 2 image mirror (IDMS entry) on a
// Ready Seaplane cluster.
type ImageMirrorSeaplaneResource struct {
	client *SeaplaneImageMirrorClient
}

// NewImageMirror returns the rhcs_image_mirror_seaplane resource.
func NewImageMirror() resource.Resource {
	return &ImageMirrorSeaplaneResource{}
}

func (r *ImageMirrorSeaplaneResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_image_mirror_seaplane"
}

func (r *ImageMirrorSeaplaneResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Day 2 image mirror (ImageDigestMirrorSet entry) on a Ready Seaplane cluster. " +
			"`cluster_name`, `id`, `type`, and `source` are immutable; changing any of them replaces the mirror. " +
			"`mirrors` is updated in place. Import format: `cluster_name/mirror_id`.",
		Attributes: map[string]schema.Attribute{
			imageMirrorAttrClusterName: schema.StringAttribute{
				MarkdownDescription: "Name of the parent Seaplane cluster. The cluster must be `Ready`, " +
					"because image mirrors are Day 2 configuration.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			imageMirrorAttrID: schema.StringAttribute{
				MarkdownDescription: "Customer-provided identifier for this mirror entry. " +
					"Lowercase alphanumeric characters or `-`, up to 63 characters. " +
					"Changing this value replaces the mirror.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(imageMirrorIDRE, imageMirrorIDMessage),
				},
			},
			imageMirrorAttrType: schema.StringAttribute{
				MarkdownDescription: "Mirror type. Only `digest` (ImageDigestMirrorSet) is supported. " +
					"Changing this value replaces the mirror.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(imageMirrorTypeDigest),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(imageMirrorTypeDigest),
				},
			},
			imageMirrorAttrSource: schema.StringAttribute{
				MarkdownDescription: "Canonical registry repository being mirrored, for example `registry.example.com/team/app`. " +
					"Tags, digests, URLs, uppercase characters, and service-owned namespaces are rejected by the Platform API. " +
					"Changing this value replaces the mirror.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			imageMirrorAttrMirrors: schema.ListAttribute{
				MarkdownDescription: "Registry repositories that serve `source`. Replacing this list updates the mirror in place.",
				Required:            true,
				ElementType:         types.StringType,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			imageMirrorAttrCreationTimestamp: schema.StringAttribute{
				MarkdownDescription: "RFC3339 timestamp recorded by the Platform API when the mirror was created.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			imageMirrorAttrLastUpdateTimestamp: schema.StringAttribute{
				MarkdownDescription: "RFC3339 timestamp recorded by the Platform API when the mirror was last updated.",
				Computed:            true,
			},
		},
	}
}

func (r *ImageMirrorSeaplaneResource) Configure(
	_ context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		return
	}

	shared, ok := req.ProviderData.(*providerdata.ProviderSharedData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected resource configure type",
			fmt.Sprintf("Expected *providerdata.ProviderSharedData, got: %T", req.ProviderData),
		)
		return
	}
	if shared.SeaplaneHTTPClient == nil || shared.SeaplaneURL == "" {
		resp.Diagnostics.AddError(
			"Seaplane not configured",
			"The seaplane_url provider attribute is required to manage image mirror resources. "+
				"Set it explicitly in the provider configuration or via the RHCS_SEAPLANE_URL environment variable.",
		)
		return
	}

	r.client = NewSeaplaneImageMirrorClient(shared.SeaplaneURL, shared.SeaplaneHTTPClient)
}

func (r *ImageMirrorSeaplaneResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	plan := &ImageMirrorSeaplaneState{}
	resp.Diagnostics.Append(req.Plan.Get(ctx, plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	mirrors := imageMirrorListStrings(ctx, plan.Mirrors, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.Create(ctx, plan.ClusterName.ValueString(), ImageMirrorSeaplane{
		ID:      plan.ID.ValueString(),
		Type:    plan.Type.ValueString(),
		Source:  plan.Source.ValueString(),
		Mirrors: mirrors,
	})
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to create image mirror %q on cluster %q", plan.ID.ValueString(), plan.ClusterName.ValueString()),
			err.Error(),
		)
		return
	}

	populateImageMirrorSeaplaneState(ctx, created, plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *ImageMirrorSeaplaneResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	state := &ImageMirrorSeaplaneState{}
	resp.Diagnostics.Append(req.State.Get(ctx, state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mirror, err := r.client.Get(ctx, state.ClusterName.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to read image mirror %q on cluster %q", state.ID.ValueString(), state.ClusterName.ValueString()),
			err.Error(),
		)
		return
	}
	if mirror == nil {
		tflog.Warn(ctx, "Image mirror not found, removing from state", map[string]any{
			"cluster_name": state.ClusterName.ValueString(),
			"id":           state.ID.ValueString(),
		})
		resp.State.RemoveResource(ctx)
		return
	}

	populateImageMirrorSeaplaneState(ctx, mirror, state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *ImageMirrorSeaplaneResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	plan := &ImageMirrorSeaplaneState{}
	resp.Diagnostics.Append(req.Plan.Get(ctx, plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	mirrors := imageMirrorListStrings(ctx, plan.Mirrors, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	updated, err := r.client.Update(
		ctx,
		plan.ClusterName.ValueString(),
		plan.ID.ValueString(),
		mirrors,
	)
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to update image mirror %q on cluster %q", plan.ID.ValueString(), plan.ClusterName.ValueString()),
			err.Error(),
		)
		return
	}

	populateImageMirrorSeaplaneState(ctx, updated, plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *ImageMirrorSeaplaneResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	state := &ImageMirrorSeaplaneState{}
	resp.Diagnostics.Append(req.State.Get(ctx, state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Delete(ctx, state.ClusterName.ValueString(), state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to delete image mirror %q on cluster %q",
				state.ID.ValueString(), state.ClusterName.ValueString()),
			err.Error(),
		)
		return
	}

	resp.State.RemoveResource(ctx)
}

func (r *ImageMirrorSeaplaneResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	clusterName, mirrorID, ok := strings.Cut(req.ID, "/")
	if !ok || clusterName == "" || mirrorID == "" {
		resp.Diagnostics.AddError(
			"Invalid image mirror import ID",
			fmt.Sprintf("Expected cluster_name/mirror_id, got %q.", req.ID),
		)
		return
	}

	mirror, err := r.client.Get(ctx, clusterName, mirrorID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to import image mirror", err.Error())
		return
	}
	if mirror == nil {
		resp.Diagnostics.AddError(
			"Image mirror not found",
			fmt.Sprintf("No image mirror %q was found on cluster %q.", mirrorID, clusterName),
		)
		return
	}

	state := &ImageMirrorSeaplaneState{ClusterName: types.StringValue(clusterName)}
	populateImageMirrorSeaplaneState(ctx, mirror, state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func populateImageMirrorSeaplaneState(
	ctx context.Context,
	mirror *ImageMirrorSeaplane,
	state *ImageMirrorSeaplaneState,
	diags *diag.Diagnostics,
) {
	mirrors, listDiags := types.ListValueFrom(ctx, types.StringType, mirror.Mirrors)
	diags.Append(listDiags...)
	if diags.HasError() {
		return
	}

	state.ID = types.StringValue(mirror.ID)
	state.Type = types.StringValue(mirror.Type)
	state.Source = types.StringValue(mirror.Source)
	state.Mirrors = mirrors
	state.CreationTimestamp = types.StringValue(mirror.CreationTimestamp)
	state.LastUpdateTimestamp = types.StringValue(mirror.LastUpdateTimestamp)
}

func imageMirrorListStrings(ctx context.Context, list types.List, diags *diag.Diagnostics) []string {
	var mirrors []string
	diags.Append(list.ElementsAs(ctx, &mirrors, false)...)
	return mirrors
}
