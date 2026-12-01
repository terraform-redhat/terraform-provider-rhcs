/*
Copyright (c) 2024 Red Hat, Inc.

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

package hcp

import (
	"context"
	"fmt"
	"net/http"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	sdk "github.com/openshift-online/ocm-sdk-go"
	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/autoscaler"
	"github.com/terraform-redhat/terraform-provider-rhcs/provider/common"
)

type ClusterAutoscalerResourceType struct {
}

type ClusterAutoscalerResource struct {
	collection  *cmv1.ClustersClient
	clusterWait common.ClusterWait
}

func New() resource.Resource {
	return &ClusterAutoscalerResource{}
}

var _ resource.Resource = &ClusterAutoscalerResource{}
var _ resource.ResourceWithImportState = &ClusterAutoscalerResource{}
var _ resource.ResourceWithConfigure = &ClusterAutoscalerResource{}

func (r *ClusterAutoscalerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_hcp_cluster_autoscaler"
}

func (r *ClusterAutoscalerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Cluster-wide autoscaling configuration. The cluster autoscaler is created with the ROSA HCP cluster; " +
			"creating this resource updates the existing autoscaler, and deleting the resource removes it " +
			"from the Terraform state only, unless reset_on_destroy is set to true.",
		Attributes: map[string]schema.Attribute{
			"reset_on_destroy": schema.BoolAttribute{
				Description: "When true, destroying this resource calls the API to reset the " +
					"autoscaler to its defaults before removing it from state. Must be applied " +
					"before destroying. Defaults to false, which only removes the resource from " +
					"Terraform state and leaves the cluster's autoscaler unchanged. Requires the " +
					"Clusters Service autoscaler reset API; until it is available the reset fails and " +
					"the resource stays in state.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"cluster": schema.StringAttribute{
				Description: "Identifier of the cluster." + common.ValueCannotBeChangedStringDescription,
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`.*\S.*`), "cluster ID may not be empty/blank string"),
				},
			},
			"max_pod_grace_period": schema.Int64Attribute{
				Description: "Gives pods graceful termination time before scaling down.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{int64validator.AtLeast(0)},
			},
			"pod_priority_threshold": schema.Int64Attribute{
				Description: "To allow users to schedule 'best-effort' pods, which shouldn't trigger " +
					"Cluster Autoscaler actions, but only run when there are spare resources available.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"max_node_provision_time": schema.StringAttribute{
				Description: "Maximum time cluster-autoscaler waits for node to be provisioned.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{autoscaler.PositiveDurationStringValidator("max node provision time validation")},
			},
			"balancing_ignored_labels": schema.ListAttribute{
				Description: "This option specifies labels that cluster autoscaler should ignore when " +
					"considering node group similarity. For example, if you have nodes with " +
					"'topology.ebs.csi.aws.com/zone' label, you can add name of this label here " +
					"to prevent cluster autoscaler from splitting nodes into different node groups " +
					"based on its value.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
			"expanders": schema.ListAttribute{
				Description: "Ordered list of expander strategies. Order is significant; cluster-autoscaler applies " +
					"them in the order given. One to three entries, no duplicates. Allowed values are " +
					"`Priority`, `LeastWaste` and `Random`; `Random` resolves all remaining ties and must be " +
					"the last entry when combined. An empty list is rejected, so a configured list cannot be " +
					"removed; removing the attribute retains the current value.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Validators: []validator.List{
					listvalidator.SizeBetween(1, 3),
					listvalidator.UniqueValues(),
					autoscaler.ExpandersOrderValidator("expanders order validation"),
					listvalidator.ValueStringsAre(
						stringvalidator.OneOf("Priority", "LeastWaste", "Random"),
					),
				},
			},
			"kube_client_qps": schema.Int64Attribute{
				Description: "Maximum QPS for the cluster-autoscaler's Kubernetes client. " +
					"-1 disables client-side rate limiting; 0 passes the flag and client-go uses " +
					"its default QPS of 5. Accepted range is -1 to 1000. When never set, HyperShift's " +
					"default applies.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(-1, 1000),
				},
			},
			"kube_client_burst": schema.Int64Attribute{
				Description: "Maximum burst for the cluster-autoscaler's Kubernetes client. " +
					"Accepted range is 1 to 2000. When never set, HyperShift's default applies.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(1, 2000),
				},
			},
			"max_free_difference_ratio": schema.StringAttribute{
				Description: "Maximum difference between the total free resources of a node and the " +
					"average free resources across all nodes, as a ratio between 0.0 and 1.0 " +
					"(for example \"0.1\" is 10%), with at most 2 decimal places. Clusters Service " +
					"converts the ratio to the HyperShift percent value.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					autoscaler.StringFloatRangeValidator("max free difference ratio validation", 0.0, 1.0),
					autoscaler.StringMaxDecimalPlacesValidator("max free difference ratio precision", 2),
				},
			},
			"resource_limits": schema.SingleNestedAttribute{
				Description: "Constraints of autoscaling resources.",
				Optional:    true,
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					maxNodesTotalAttribute: schema.Int64Attribute{
						Description: "Maximum number of nodes in all node groups. Cluster autoscaler will " +
							"not grow the cluster beyond this number.",
						Optional: true,
						Computed: true,
						// Applied to the child rather than the whole object: copying prior resource_limits
						// could freeze a null child that the API defaults on update.
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseNonNullStateForUnknown(),
						},
						Validators: []validator.Int64{int64validator.AtLeast(0)},
					},
				},
			},
			"scale_down": schema.SingleNestedAttribute{
				Description: "Configuration of scale down operation. When `enabled` is false the " +
					"other scale down settings cannot be applied; Clusters Service rejects them " +
					"alongside a disabled autoscaler, so they must be removed from configuration.",
				Optional: true,
				Computed: true,
				Attributes: map[string]schema.Attribute{
					scaleDownEnabledAttribute: schema.BoolAttribute{
						Description: "Should cluster-autoscaler scale down the cluster.",
						Optional:    true,
						Computed:    true,
					},
					scaleDownUnneededTimeAttribute: schema.StringAttribute{
						Description: "How long a node should be unneeded before it is eligible for scale down.",
						Optional:    true,
						Computed:    true,
						Validators:  []validator.String{autoscaler.PositiveDurationStringValidator("unneeded time to scale down")},
					},
					scaleDownUtilizationThresholdAttribute: schema.StringAttribute{
						Description: "Node utilization level, defined as sum of requested resources divided " +
							"by capacity, below which a node can be considered for scale down.",
						Optional: true,
						Computed: true,
						Validators: []validator.String{
							autoscaler.StringFloatRangeValidator("utilization threshold validation", 0.0, 1.0),
						},
					},
					scaleDownDelayAfterAddAttribute: schema.StringAttribute{
						Description: "How long after scale up that scale down evaluation resumes.",
						Optional:    true,
						Computed:    true,
						Validators:  []validator.String{autoscaler.PositiveDurationStringValidator("delay after add validation")},
					},
					scaleDownDelayAfterDeleteAttribute: schema.StringAttribute{
						Description: "How long after node deletion that scale down evaluation resumes.",
						Optional:    true,
						Computed:    true,
						Validators:  []validator.String{autoscaler.PositiveDurationStringValidator("delay after delete validation")},
					},
					scaleDownDelayAfterFailureAttribute: schema.StringAttribute{
						Description: "How long after scale down failure that scale down evaluation resumes.",
						Optional:    true,
						Computed:    true,
						Validators:  []validator.String{autoscaler.PositiveDurationStringValidator("delay after failure validation")},
					},
				},
			},
		},
	}
	return
}
func (r *ClusterAutoscalerResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	connection, ok := req.ProviderData.(*sdk.Connection)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *sdk.Connaction, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.collection = connection.ClustersMgmt().V1().Clusters()
	r.clusterWait = common.NewClusterWait(r.collection, connection)
}

func (r *ClusterAutoscalerResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	plan := &ClusterAutoscalerState{}
	diags := request.Plan.Get(ctx, plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	// Build before waiting: the builder is where the scale down contradiction is
	// detected, and a configuration error must not cost the cluster readiness wait.
	autoscaler, err := clusterAutoscalerStateToObject(plan)
	if err != nil {
		response.Diagnostics.AddError(
			"Failed building cluster autoscaler",
			fmt.Sprintf(
				"Failed building autoscaler for cluster '%s': %v",
				plan.Cluster.ValueString(), err,
			),
		)
		return
	}

	// Wait till the cluster is ready:
	_, err = r.clusterWait.WaitForClusterToBeReady(ctx, plan.Cluster.ValueString(), 60)
	if err != nil {
		response.Diagnostics.AddError(
			"Cannot poll cluster state",
			fmt.Sprintf(
				"Cannot poll state of cluster with identifier '%s': %v",
				plan.Cluster.ValueString(), err,
			),
		)
		return
	}

	update, err := r.collection.Cluster(plan.Cluster.ValueString()).
		Autoscaler().Update().Body(autoscaler).SendContext(ctx)
	if err != nil {
		response.Diagnostics.AddError(
			"Failed creating cluster autoscaler",
			fmt.Sprintf(
				"Failed creating autoscaler for cluster '%s': %v",
				plan.Cluster.ValueString(), err,
			),
		)
		return
	}

	object := update.Body()
	state := &ClusterAutoscalerState{}
	if err := populateAutoscalerState(object, plan.Cluster.ValueString(), state); err != nil {
		response.Diagnostics.AddError(
			"Failed building cluster autoscaler state",
			fmt.Sprintf("Failed mapping autoscaler for cluster '%s' to state: %v",
				plan.Cluster.ValueString(), err),
		)
		return
	}
	state.ResetOnDestroy = plan.ResetOnDestroy

	diags = response.State.Set(ctx, state)
	response.Diagnostics.Append(diags...)
}

func (r *ClusterAutoscalerResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	state := &ClusterAutoscalerState{}
	diags := request.State.Get(ctx, state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	getResponse, err := r.collection.Cluster(state.Cluster.ValueString()).Autoscaler().Get().SendContext(ctx)
	if err != nil && getResponse.Status() == http.StatusNotFound {
		tflog.Warn(ctx, fmt.Sprintf("autoscaler for cluster (%s) not found, removing from state",
			state.Cluster.ValueString(),
		))
		response.State.RemoveResource(ctx)
		return

	} else if err != nil {
		response.Diagnostics.AddError(
			"Failed getting cluster autoscaler",
			fmt.Sprintf(
				"Failed getting autoscaler for cluster '%s': %v",
				state.Cluster.ValueString(), err,
			),
		)
		return
	}

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	if err := populateAutoscalerState(getResponse.Body(), state.Cluster.ValueString(), state); err != nil {
		response.Diagnostics.AddError(
			"Failed building cluster autoscaler state",
			fmt.Sprintf("Failed mapping autoscaler for cluster '%s' to state: %v",
				state.Cluster.ValueString(), err),
		)
		return
	}
	diags = response.State.Set(ctx, state)
	response.Diagnostics.Append(diags...)
}

func (r *ClusterAutoscalerResource) Update(ctx context.Context, request resource.UpdateRequest,
	response *resource.UpdateResponse) {
	var diags diag.Diagnostics

	// Get the state:
	state := &ClusterAutoscalerState{}
	diags = request.State.Get(ctx, state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	// Get the plan:
	plan := &ClusterAutoscalerState{}
	diags = request.Plan.Get(ctx, plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	diags = validateNoImmutableAttChange(state, plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	resolveScaleDownEnabled(plan, state)

	_, err := r.collection.Cluster(plan.Cluster.ValueString()).Autoscaler().Get().SendContext(ctx)

	if err != nil {
		response.Diagnostics.AddError(
			"Failed getting cluster autoscaler",
			fmt.Sprintf(
				"Failed getting autoscaler for cluster '%s': %v",
				plan.Cluster.ValueString(), err,
			),
		)
		return
	}

	autoscaler, err := clusterAutoscalerStateToObject(plan)
	if err != nil {
		response.Diagnostics.AddError(
			"Failed updating cluster autoscaler",
			fmt.Sprintf(
				"Failed updating autoscaler for cluster '%s: %v ",
				plan.Cluster.ValueString(), err,
			),
		)
		return
	}

	update, err := r.collection.Cluster(plan.Cluster.ValueString()).
		Autoscaler().Update().Body(autoscaler).SendContext(ctx)
	if err != nil {
		response.Diagnostics.AddError(
			"Failed updating cluster autoscaler",
			fmt.Sprintf(
				"Failed updating autoscaler for cluster '%s': %v",
				plan.Cluster.ValueString(), err,
			),
		)
		return
	}

	object := update.Body()
	state = &ClusterAutoscalerState{}
	if err := populateAutoscalerState(object, plan.Cluster.ValueString(), state); err != nil {
		response.Diagnostics.AddError(
			"Failed building cluster autoscaler state",
			fmt.Sprintf("Failed mapping autoscaler for cluster '%s' to state: %v",
				plan.Cluster.ValueString(), err),
		)
		return
	}
	state.ResetOnDestroy = plan.ResetOnDestroy

	diags = response.State.Set(ctx, state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
}

func validateNoImmutableAttChange(state, plan *ClusterAutoscalerState) diag.Diagnostics {
	diags := diag.Diagnostics{}
	common.ValidateStateAndPlanEquals(state.Cluster, plan.Cluster, "cluster", &diags)
	return diags
}

func (r *ClusterAutoscalerResource) Delete(ctx context.Context, request resource.DeleteRequest,
	response *resource.DeleteResponse) {
	state := &ClusterAutoscalerState{}
	diags := request.State.Get(ctx, state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	if state.ResetOnDestroy.ValueBool() {
		deleteResponse, err := r.collection.Cluster(state.Cluster.ValueString()).
			Autoscaler().Delete().SendContext(ctx)
		// The SDK reports an error status with an empty body as a nil error, so the status
		// is part of the failure condition.
		status := deleteResponse.Status()
		gone := status == http.StatusNotFound || status == http.StatusGone
		if (err != nil || status >= http.StatusBadRequest) && !gone {
			response.Diagnostics.AddError(
				"Failed resetting cluster autoscaler",
				fmt.Sprintf(
					"Failed resetting autoscaler for cluster '%s' to defaults (HTTP %d): %v",
					state.Cluster.ValueString(), status, err,
				),
			)
			return
		}
		if gone {
			tflog.Debug(ctx, fmt.Sprintf("autoscaler for cluster (%s) already gone; nothing to reset",
				state.Cluster.ValueString(),
			))
		}

		response.State.RemoveResource(ctx)
		return
	}

	response.Diagnostics.AddWarning(
		"Cannot delete Hosted CP cluster autoscaler",
		fmt.Sprintf(
			"Cannot delete the cluster autoscaler for cluster '%s'. "+
				"ROSA HCP clusters must have a cluster autoscaler. "+
				"It is being removed from the Terraform state only. "+
				"To resume managing the cluster autoscaler, import it again. "+
				"It will be automatically deleted when the cluster is deleted. "+
				"Set reset_on_destroy = true and apply it before destroying to reset the "+
				"autoscaler to its defaults instead.",
			state.Cluster.ValueString(),
		),
	)

	response.State.RemoveResource(ctx)
}

func (r *ClusterAutoscalerResource) ImportState(ctx context.Context, request resource.ImportStateRequest,
	response *resource.ImportStateResponse) {
	tflog.Debug(ctx, "begin importstate()")

	resource.ImportStatePassthroughID(ctx, path.Root("cluster"), request, response)
}

// populateAutoscalerState copies the data from the API object to the Terraform state.
func populateAutoscalerState(object *cmv1.ClusterAutoscaler, clusterId string, state *ClusterAutoscalerState) error {
	state.Cluster = types.StringValue(clusterId)
	// Config-only attribute: default an absent value on import and keep a configured true.
	// A StaticBool default means the plan never leaves it unknown.
	state.ResetOnDestroy = types.BoolValue(state.ResetOnDestroy.ValueBool())

	if value, exists := object.GetMaxPodGracePeriod(); exists {
		state.MaxPodGracePeriod = types.Int64Value(int64(value))
	} else {
		state.MaxPodGracePeriod = types.Int64Null()
	}

	if value, exists := object.GetPodPriorityThreshold(); exists {
		state.PodPriorityThreshold = types.Int64Value(int64(value))
	} else {
		state.PodPriorityThreshold = types.Int64Null()
	}

	state.MaxNodeProvisionTime = common.EmptiableStringToStringType(object.MaxNodeProvisionTime())

	if value, exists := object.GetBalancingIgnoredLabels(); exists {
		list, err := common.StringArrayToList(value)
		if err != nil {
			return err
		}
		state.BalancingIgnoredLabels = list
	} else {
		state.BalancingIgnoredLabels = types.ListNull(types.StringType)
	}

	if value, exists := object.GetExpanders(); exists {
		list, err := common.StringArrayToList(value)
		if err != nil {
			return err
		}
		state.Expanders = list
	} else {
		state.Expanders = types.ListNull(types.StringType)
	}

	if value, exists := object.GetKubeClientQPS(); exists {
		state.KubeClientQPS = types.Int64Value(int64(value))
	} else {
		state.KubeClientQPS = types.Int64Null()
	}

	if value, exists := object.GetKubeClientBurst(); exists {
		state.KubeClientBurst = types.Int64Value(int64(value))
	} else {
		state.KubeClientBurst = types.Int64Null()
	}

	state.MaxFreeDifferenceRatio = common.EmptiableStringToStringType(object.MaxFreeDifferenceRatio())

	state.ResourceLimits = types.ObjectNull(resourceLimitsAttributeTypes)
	if object.ResourceLimits() != nil {
		maxNodesTotal := types.Int64Null()
		if value, exists := object.ResourceLimits().GetMaxNodesTotal(); exists {
			maxNodesTotal = types.Int64Value(int64(value))
		}
		state.ResourceLimits = types.ObjectValueMust(resourceLimitsAttributeTypes, map[string]attr.Value{
			maxNodesTotalAttribute: maxNodesTotal,
		})
	}

	state.ScaleDown = types.ObjectNull(scaleDownAttributeTypes)
	if object.ScaleDown() != nil {
		enabled := types.BoolNull()
		if value, exists := object.ScaleDown().GetEnabled(); exists {
			enabled = types.BoolValue(value)
		}
		utilizationThreshold := common.EmptiableStringToStringType(object.ScaleDown().UtilizationThreshold())
		state.ScaleDown = types.ObjectValueMust(scaleDownAttributeTypes, map[string]attr.Value{
			scaleDownEnabledAttribute:              enabled,
			scaleDownUnneededTimeAttribute:         common.EmptiableStringToStringType(object.ScaleDown().UnneededTime()),
			scaleDownUtilizationThresholdAttribute: utilizationThreshold,
			scaleDownDelayAfterAddAttribute:        common.EmptiableStringToStringType(object.ScaleDown().DelayAfterAdd()),
			scaleDownDelayAfterDeleteAttribute:     common.EmptiableStringToStringType(object.ScaleDown().DelayAfterDelete()),
			scaleDownDelayAfterFailureAttribute:    common.EmptiableStringToStringType(object.ScaleDown().DelayAfterFailure()),
		})
	}
	return nil
}

// clusterAutoscalerStateToObject builds a cluster-autoscaler API object from a given Terraform state.
func clusterAutoscalerStateToObject(state *ClusterAutoscalerState) (*cmv1.ClusterAutoscaler, error) {
	builder := cmv1.NewClusterAutoscaler()

	if !state.MaxPodGracePeriod.IsNull() && !state.MaxPodGracePeriod.IsUnknown() {
		builder.MaxPodGracePeriod(int(state.MaxPodGracePeriod.ValueInt64()))
	}

	if !state.PodPriorityThreshold.IsNull() && !state.PodPriorityThreshold.IsUnknown() {
		builder.PodPriorityThreshold(int(state.PodPriorityThreshold.ValueInt64()))
	}

	if !state.MaxNodeProvisionTime.IsNull() && !state.MaxNodeProvisionTime.IsUnknown() {
		builder.MaxNodeProvisionTime(state.MaxNodeProvisionTime.ValueString())
	}

	if !state.BalancingIgnoredLabels.IsNull() && !state.BalancingIgnoredLabels.IsUnknown() {
		builder.BalancingIgnoredLabels(common.OptionalList(state.BalancingIgnoredLabels)...)
	}

	if !state.Expanders.IsNull() && !state.Expanders.IsUnknown() {
		builder.Expanders(common.OptionalList(state.Expanders)...)
	}

	if !state.KubeClientQPS.IsNull() && !state.KubeClientQPS.IsUnknown() {
		builder.KubeClientQPS(int(state.KubeClientQPS.ValueInt64()))
	}

	if !state.KubeClientBurst.IsNull() && !state.KubeClientBurst.IsUnknown() {
		builder.KubeClientBurst(int(state.KubeClientBurst.ValueInt64()))
	}

	if !state.MaxFreeDifferenceRatio.IsNull() && !state.MaxFreeDifferenceRatio.IsUnknown() {
		builder.MaxFreeDifferenceRatio(state.MaxFreeDifferenceRatio.ValueString())
	}

	if !state.ResourceLimits.IsNull() && !state.ResourceLimits.IsUnknown() {
		resourceLimitsBuilder := cmv1.NewAutoscalerResourceLimits()
		maxNodesTotal := state.ResourceLimits.Attributes()[maxNodesTotalAttribute].(types.Int64)
		if !maxNodesTotal.IsNull() && !maxNodesTotal.IsUnknown() {
			resourceLimitsBuilder.MaxNodesTotal(int(maxNodesTotal.ValueInt64()))
		}

		builder.ResourceLimits(resourceLimitsBuilder)
	}

	if !state.ScaleDown.IsNull() && !state.ScaleDown.IsUnknown() {
		attributes := state.ScaleDown.Attributes()
		scaleDownBuilder := cmv1.NewAutoscalerScaleDownConfig()

		disabled := false
		if value, ok := attributes[scaleDownEnabledAttribute].(types.Bool); ok && !value.IsNull() && !value.IsUnknown() {
			scaleDownBuilder.Enabled(value.ValueBool())
			disabled = !value.ValueBool()
		}

		if disabled {
			// CS maps enabled=false to HyperShift's ScaleUpOnly, where a scaleDown block is
			// forbidden: sending another subfield returns 400. Clear it in the configuration.
			for _, name := range []string{
				scaleDownUnneededTimeAttribute,
				scaleDownUtilizationThresholdAttribute,
				scaleDownDelayAfterAddAttribute,
				scaleDownDelayAfterDeleteAttribute,
				scaleDownDelayAfterFailureAttribute,
			} {
				if _, ok := knownString(attributes, name); ok {
					return nil, fmt.Errorf("scale down cannot be disabled while %s is set: "+
						"remove scale_down.%s from configuration", name, name)
				}
			}
		} else {
			if value, ok := knownString(attributes, scaleDownUnneededTimeAttribute); ok {
				scaleDownBuilder.UnneededTime(value)
			}

			if value, ok := knownString(attributes, scaleDownUtilizationThresholdAttribute); ok {
				scaleDownBuilder.UtilizationThreshold(value)
			}

			if value, ok := knownString(attributes, scaleDownDelayAfterAddAttribute); ok {
				scaleDownBuilder.DelayAfterAdd(value)
			}

			if value, ok := knownString(attributes, scaleDownDelayAfterDeleteAttribute); ok {
				scaleDownBuilder.DelayAfterDelete(value)
			}

			if value, ok := knownString(attributes, scaleDownDelayAfterFailureAttribute); ok {
				scaleDownBuilder.DelayAfterFailure(value)
			}
		}

		builder.ScaleDown(scaleDownBuilder)
	}

	return builder.Build()
}

// resolveScaleDownEnabled copies the current enabled value into the plan when configuration
// omits it. Clusters Service rejects a scaleDown block while the autoscaler is scale-up-only,
// so sending the other subfields without the flag would fail even though the plan is unknown.
func resolveScaleDownEnabled(plan, state *ClusterAutoscalerState) {
	if plan.ScaleDown.IsNull() || plan.ScaleDown.IsUnknown() ||
		state.ScaleDown.IsNull() || state.ScaleDown.IsUnknown() {
		return
	}

	planned := plan.ScaleDown.Attributes()
	if value, ok := planned[scaleDownEnabledAttribute].(types.Bool); !ok ||
		(!value.IsNull() && !value.IsUnknown()) {
		return
	}

	stateEnabled, ok := state.ScaleDown.Attributes()[scaleDownEnabledAttribute].(types.Bool)
	if !ok || stateEnabled.IsNull() || stateEnabled.IsUnknown() {
		return
	}

	attributes := make(map[string]attr.Value, len(planned))
	for name, value := range planned {
		attributes[name] = value
	}
	attributes[scaleDownEnabledAttribute] = stateEnabled
	plan.ScaleDown = types.ObjectValueMust(scaleDownAttributeTypes, attributes)
}

// knownString returns the attribute value when it is set and known in the plan.
func knownString(attributes map[string]attr.Value, name string) (string, bool) {
	value, ok := attributes[name].(types.String)
	if !ok || value.IsNull() || value.IsUnknown() {
		return "", false
	}
	return value.ValueString(), true
}
