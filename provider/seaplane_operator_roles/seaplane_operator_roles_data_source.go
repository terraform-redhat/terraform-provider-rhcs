// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplaneoperatorroles

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	seaplane "github.com/openshift-online/rosa-seaplane-api/clientset"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/providerdata"
)

type SeaplaneOperatorRolesDataSource struct {
	seaplaneClient *seaplane.Clientset
}

var _ datasource.DataSource = &SeaplaneOperatorRolesDataSource{}
var _ datasource.DataSourceWithConfigure = &SeaplaneOperatorRolesDataSource{}

func NewDataSource() datasource.DataSource { return &SeaplaneOperatorRolesDataSource{} }

func (s *SeaplaneOperatorRolesDataSource) Metadata(
	ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_seaplane_operator_roles"
}

func (s *SeaplaneOperatorRolesDataSource) Schema(
	ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Description: "Discovers the IAM operator roles that exist in the AWS account for a " +
			"ROSA Seaplane V2 (HCP) operator-roles prefix, with their ARNs, attached " +
			"AWS-managed policies, tags, and applied definition version. Useful for " +
			"importing an existing role set (e.g. one created by the rosa CLI) into a " +
			"`rhcs_seaplane_operator_roles` resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Description: "The operator roles prefix.", Computed: true},
			"operator_roles_prefix": schema.StringAttribute{
				Description: "Prefix used to discover the operator roles (roles are named `<prefix>-<suffix>`).",
				Required:    true,
			},
			"account_id": schema.StringAttribute{
				Description: "AWS account ID hosting the operator roles.",
				Computed:    true,
			},
			"partition": schema.StringAttribute{
				Description: "AWS partition the roles live in (`aws`, `aws-cn`, or `aws-us-gov`).",
				Computed:    true,
			},
			"definition_version": schema.StringAttribute{
				Description: "Definition-version tag found on the discovered roles " +
					"(empty when the roles predate version tagging).",
				Computed: true,
			},
			"instance_profile_name": schema.StringAttribute{
				Description: "Name of the worker node EC2 instance profile " +
					"(empty when no worker role is found).",
				Computed: true,
			},
			"roles": schema.ListNestedAttribute{
				Description: "The discovered operator roles.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						attrName: schema.StringAttribute{
							Description: "Full IAM role name (`<prefix>-<suffix>`).",
							Computed:    true,
						},
						attrSuffix: schema.StringAttribute{
							Description: "Role name suffix (the part after the prefix).",
							Computed:    true,
						},
						attrARN: schema.StringAttribute{
							Description: "IAM role ARN.",
							Computed:    true,
						},
						attrIsWorkerRole: schema.BoolAttribute{
							Description: "True for the worker node instance role (EC2 trust).",
							Computed:    true,
						},
						attrServiceAccounts: schema.ListAttribute{
							Description: "OIDC trust subjects declared by the definition set for this role.",
							ElementType: types.StringType,
							Computed:    true,
						},
						attrManagedPolicyARNs: schema.ListAttribute{
							Description: "AWS-managed policy ARNs attached to the role.",
							ElementType: types.StringType,
							Computed:    true,
						},
						attrTrustPolicy: schema.StringAttribute{
							Description: "The role's assume-role (trust) policy document.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (s *SeaplaneOperatorRolesDataSource) Configure(
	ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		return
	}
	shared, ok := req.ProviderData.(*providerdata.ProviderSharedData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data",
			fmt.Sprintf("expected *providerdata.ProviderSharedData, got %T", req.ProviderData))
		return
	}
	s.seaplaneClient = shared.SeaplaneClient
}

func (s *SeaplaneOperatorRolesDataSource) Read(
	ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse,
) {
	state := &DataSourceModel{}
	resp.Diagnostics.Append(req.Config.Get(ctx, state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, diags := newClient(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	prefix := state.OperatorRolesPrefix.ValueString()
	accountID, partition, _, err := client.CallerIdentity(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to resolve AWS identity", err.Error())
		return
	}
	// Use discovery to know which role names to look for, but report observed AWS state.
	discovery, err := fetchDiscovery(ctx, s.seaplaneClient)
	if err != nil {
		resp.Diagnostics.AddError("Failed to fetch operator role discovery", err.Error())
		return
	}
	tflog.Info(ctx, fmt.Sprintf("discovered operator role definitions version %s from Platform API",
		discovery.Spec.Version))

	roles := []RoleModel{}
	definitionVersion := ""
	instanceProfileName := ""
	for _, spec := range discovery.Spec.Roles {
		name := roleName(prefix, spec.Name)
		observed, err := client.GetRole(ctx, name)
		if err != nil {
			resp.Diagnostics.AddError(fmt.Sprintf("Failed to read IAM role %q", name), err.Error())
			return
		}
		if observed == nil {
			continue
		}
		if v, ok := observed.Tags[TagDefinitionVersion]; ok && definitionVersion == "" {
			definitionVersion = v
		}
		if isWorkerRole(spec) {
			instanceProfileName = name
		}
		roles = append(roles, RoleModel{
			Name:              types.StringValue(name),
			Suffix:            types.StringValue(spec.Name),
			ARN:               types.StringValue(observed.ARN),
			IsWorkerRole:      types.BoolValue(isWorkerRole(spec)),
			ServiceAccounts:   stringList(spec.ServiceAccounts),
			ManagedPolicyARNs: stringList(observedAttachedARNs(observed)),
			TrustPolicy:       types.StringValue(observed.TrustPolicy),
		})
	}
	state.ID = types.StringValue(prefix)
	state.OperatorRolesPrefix = types.StringValue(prefix)
	state.AccountID = types.StringValue(accountID)
	state.Partition = types.StringValue(partition)
	state.DefinitionVersion = types.StringValue(definitionVersion)
	state.InstanceProfileName = types.StringValue(instanceProfileName)
	state.Roles = roles
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func observedAttachedARNs(observed *RoleSummary) []string {
	out := make([]string, len(observed.AttachedPolicies))
	for i, p := range observed.AttachedPolicies {
		out[i] = p.ARN
	}
	return out
}
