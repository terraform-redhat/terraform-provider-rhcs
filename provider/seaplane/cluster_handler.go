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

package seaplane

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	v1alpha1 "github.com/openshift-online/rosa-seaplane-api/api/v1alpha1/public"
	seaplane "github.com/openshift-online/rosa-seaplane-api/clientset"
	hypershiftv1beta1 "github.com/openshift/hypershift/api/hypershift/v1beta1"
	"github.com/openshift/hypershift/api/util/ipnet"
)

// awsReservedTagPrefix marks tag keys AWS reserves for its own use.
const awsReservedTagPrefix = "aws:"

// Character classes the ROSA CLI enforces on --tags, so a tag accepted by one
// path is accepted by the other.
var (
	clusterTagKeyRE   = regexp.MustCompile(`^[\pL\pZ\pN_.:/=+\-@]{1,128}$`)
	clusterTagValueRE = regexp.MustCompile(`^[\pL\pZ\pN_.:/=+\-@]{0,256}$`)
)

// ClusterHandlerImpl is the concrete implementation of ClusterHandler
type ClusterHandlerImpl struct {
	accountID string
	callerARN string
}

// NewClusterHandler creates a new ClusterHandler
func NewClusterHandler(accountID, callerARN string) ClusterHandler {
	return &ClusterHandlerImpl{
		accountID: accountID,
		callerARN: callerARN,
	}
}

// PreExpand validates inputs and derives cloud_region from availability zone
func (h *ClusterHandlerImpl) PreExpand(ctx context.Context, input *ClusterState) diag.Diagnostics {
	var diags diag.Diagnostics

	networkType := clusterNetworkType(input.Network)
	if networkType != "" && networkType != string(hypershiftv1beta1.OVNKubernetes) {
		diags.AddAttributeError(
			path.Root("network").AtName("network_type"),
			"Invalid network configuration",
			"network.network_type must be OVNKubernetes",
		)
		return diags
	}

	if input.No_cni.ValueBool() {
		if networkType != "" {
			diags.AddAttributeError(
				path.Root("no_cni"),
				"Conflicting network configuration",
				"no_cni cannot be used together with network.network_type",
			)
			return diags
		}
	}

	// Validate required consumer-only fields
	if input.Operator_roles_prefix.IsNull() || input.Operator_roles_prefix.ValueString() == "" {
		diags.AddError("operator_roles_prefix is required", "")
		return diags
	}

	// Extract and validate availability_zones
	var azs []string
	var azDiags diag.Diagnostics
	azs, azDiags = awsBundleStringList(ctx, input.Aws, "availability_zones")
	diags.Append(azDiags...)
	if diags.HasError() || len(azs) == 0 {
		diags.AddError("availability_zones must not be empty", "")
		return diags
	}
	if awsBundleStringValue(input.Aws, "aws_partition") == "" {
		var bundleDiags diag.Diagnostics
		input.Aws, bundleDiags = awsBundleWithString(input.Aws, "aws_partition", "aws")
		diags.Append(bundleDiags...)
		if diags.HasError() {
			return diags
		}
	}

	// Derive cloud_region from first AZ if not set
	if input.Cloud_region.IsNull() || input.Cloud_region.ValueString() == "" {
		input.Cloud_region = types.StringValue(regionFromAZ(azs[0]))
	}

	diags.Append(validateClusterTags(ctx, input.Tags)...)
	diags.Append(validateClusterCapabilities(input.Enabled_capabilities, input.Disabled_capabilities)...)
	diags.Append(validateClusterNetwork(input)...)

	return diags
}

// validateClusterTags checks customer AWS tag key and value formats before the
// API request. The Platform API remains authoritative for the shared tag budget
// after reserving capacity for system tags.
func validateClusterTags(ctx context.Context, tags types.Map) diag.Diagnostics {
	var diags diag.Diagnostics

	if tags.IsNull() || tags.IsUnknown() {
		return diags
	}

	var values map[string]string
	diags.Append(tags.ElementsAs(ctx, &values, false)...)
	if diags.HasError() {
		return diags
	}

	addError := func(format string, args ...any) {
		diags.AddAttributeError(path.Root("tags"), "Invalid cluster AWS tags", fmt.Sprintf(format, args...))
	}

	// Sorted so repeated plans report the same tag first.
	for _, key := range slices.Sorted(maps.Keys(values)) {
		value := values[key]
		switch {
		case key == "" || value == "":
			addError("invalid tag format, tag key or tag value can not be empty")
		case strings.HasPrefix(strings.ToLower(key), awsReservedTagPrefix):
			addError("invalid tag key '%s': keys starting with '%s' are reserved for AWS use",
				key, awsReservedTagPrefix)
		case !clusterTagKeyRE.MatchString(key):
			addError("expected a valid user tag key '%s' matching %s", key, clusterTagKeyRE.String())
		case !clusterTagValueRE.MatchString(value):
			addError("expected a valid user tag value for key '%s' matching %s", key, clusterTagValueRE.String())
		}
	}

	return diags
}

// validateClusterCapabilities checks the JSON-encoded enabled_capabilities
// and disabled_capabilities attributes so a bad value fails during apply
// instead of on the API round trip. Capability names are NOT validated here:
// the optional capability set evolves server side (HyperShift /
// spec.hostedCluster.capabilities), so the Platform API is authoritative and
// rejects unknown or unsupported values. Capabilities can only be set at
// cluster creation and a capability cannot appear in both lists (HyperShift
// rejects the overlap with "Capabilities can not be both enabled and disabled
// at once"); the overlap check is kept client-local because it is a logical
// contradiction in the user's own configuration and can never reject a
// configuration the server would accept.
func validateClusterCapabilities(enabled, disabled types.String) diag.Diagnostics {
	var diags diag.Diagnostics

	read := func(value types.String, attribute string) map[string]struct{} {
		if value.IsNull() || value.IsUnknown() || value.ValueString() == "" {
			return nil
		}
		var capabilities []string
		if err := json.Unmarshal([]byte(value.ValueString()), &capabilities); err != nil {
			diags.AddAttributeError(
				path.Root(attribute),
				"Invalid cluster capabilities",
				fmt.Sprintf("expected a JSON-encoded list of capabilities: %v", err),
			)
			return nil
		}
		set := make(map[string]struct{}, len(capabilities))
		for _, capability := range capabilities {
			set[strings.TrimSpace(capability)] = struct{}{}
		}
		return set
	}

	enabledSet := read(enabled, "enabled_capabilities")
	disabledSet := read(disabled, "disabled_capabilities")
	if diags.HasError() {
		return diags
	}

	for capability := range enabledSet {
		if _, ok := disabledSet[capability]; ok {
			diags.AddError(
				"Conflicting cluster capabilities",
				fmt.Sprintf(
					"capability %q cannot be both enabled and disabled at once",
					capability,
				),
			)
		}
	}

	return diags
}

const (
	machineCIDRAttribute = "machine_cidr"
	podCIDRAttribute     = "pod_cidr"
	serviceCIDRAttribute = "service_cidr"
)

// cidrLabels maps the friendly networking attributes to the wording used in
// the V1 provider overlap errors.
var cidrLabels = map[string]string{
	machineCIDRAttribute: "Machine",
	podCIDRAttribute:     "pod",
	serviceCIDRAttribute: "service",
}

// terraformStringValue returns the string value of a String attribute,
// treating null and unknown as empty. Shared by the networking validation
// and encode paths so they cannot drift apart.
func terraformStringValue(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

// validateClusterNetwork checks the friendly networking attributes
// (machine_cidr, pod_cidr, service_cidr, host_prefix) so a bad value fails
// during apply instead of on the API round trip, and enforces mutual
// exclusion with the raw network bundle passthrough. The attributes are
// consumer-only: applyClusterNetworking encodes them onto the SDK object in
// PostExpand.
func validateClusterNetwork(input *ClusterState) diag.Diagnostics {
	var diags diag.Diagnostics

	machineCIDR := terraformStringValue(input.Machine_cidr)
	podCIDR := terraformStringValue(input.Pod_cidr)
	serviceCIDR := terraformStringValue(input.Service_cidr)
	hasHostPrefix := !input.Host_prefix.IsNull() && !input.Host_prefix.IsUnknown()

	if machineCIDR == "" && podCIDR == "" && serviceCIDR == "" && !hasHostPrefix {
		return diags
	}

	// The friendly attributes and the raw network bundle describe the same SDK
	// fields; setting both is ambiguous.
	for _, attribute := range []string{machineCIDRAttribute, podCIDRAttribute, serviceCIDRAttribute} {
		if awsBundleStringValue(input.Network, attribute) != "" {
			diags.AddError(
				"Conflicting attributes",
				fmt.Sprintf(
					"%s and network.%s are mutually exclusive: use the top-level CIDR attribute "+
						"or the raw network bundle passthrough, not both",
					attribute, attribute,
				),
			)
		}
	}
	if diags.HasError() {
		return diags
	}

	if hasHostPrefix && podCIDR == "" {
		diags.AddError(
			"Invalid cluster networking",
			"host_prefix requires pod_cidr: the prefix is carved out of the pod network",
		)
		return diags
	}

	parsed := make(map[string]*net.IPNet)
	for _, cidr := range []struct {
		attribute string
		value     string
	}{
		{machineCIDRAttribute, machineCIDR},
		{podCIDRAttribute, podCIDR},
		{serviceCIDRAttribute, serviceCIDR},
	} {
		if cidr.value == "" {
			continue
		}
		_, network, err := net.ParseCIDR(cidr.value)
		if err != nil {
			diags.AddAttributeError(
				path.Root(cidr.attribute),
				"Invalid cluster network CIDR",
				fmt.Sprintf("invalid CIDR address: %s", cidr.value),
			)
			continue
		}
		parsed[cidr.attribute] = network
	}
	if diags.HasError() {
		return diags
	}

	// Overlap checks mirror the V1 provider so the same misconfiguration fails
	// with the same wording on either platform.
	checkOverlap := func(first, second string) {
		a, b := parsed[first], parsed[second]
		if a == nil || b == nil {
			return
		}
		if a.Contains(b.IP) || b.Contains(a.IP) {
			diags.AddError(
				"Invalid cluster network CIDR",
				fmt.Sprintf(
					"%s CIDR '%s' and %s CIDR '%s' overlap",
					cidrLabels[first], a.String(), cidrLabels[second], b.String(),
				),
			)
		}
	}
	checkOverlap(machineCIDRAttribute, serviceCIDRAttribute)
	checkOverlap(machineCIDRAttribute, podCIDRAttribute)
	checkOverlap(serviceCIDRAttribute, podCIDRAttribute)

	// The per-node pod subnet must be strictly smaller than the pod network.
	if pod := parsed[podCIDRAttribute]; pod != nil && hasHostPrefix {
		hostPrefix := input.Host_prefix.ValueInt64()
		podPrefix, _ := pod.Mask.Size()
		if hostPrefix <= int64(podPrefix) {
			diags.AddAttributeError(
				path.Root("host_prefix"),
				"Invalid cluster network host prefix",
				fmt.Sprintf("host_prefix %d must be greater than the pod CIDR prefix %d", hostPrefix, podPrefix),
			)
		}
	}

	return diags
}

// applyClusterNetworking encodes the friendly networking attributes onto the
// HostedCluster spec as single-entry network arrays, mirroring the rosa CLI
// bridge (--machine-cidr/--pod-cidr/--service-cidr/--host-prefix). Immutable
// plan modifiers guarantee the values never change after creation, so the
// arrays are only set when present in the plan; an unset host_prefix is left
// for the platform to default. Unparseable CIDRs are rejected by
// validateClusterNetwork in PreExpand; if one still reaches here the error is
// reported as a diagnostic instead of crashing the provider process.
func applyClusterNetworking(input *ClusterState, obj *v1alpha1.Cluster) diag.Diagnostics {
	var diags diag.Diagnostics

	machineCIDR := terraformStringValue(input.Machine_cidr)
	podCIDR := terraformStringValue(input.Pod_cidr)
	serviceCIDR := terraformStringValue(input.Service_cidr)
	if machineCIDR == "" && podCIDR == "" && serviceCIDR == "" {
		return diags
	}

	parse := func(value string) (ipnet.IPNet, bool) {
		_, network, err := net.ParseCIDR(value)
		if err != nil || network == nil {
			// Should never happen: validateClusterNetwork rejects unparseable
			// CIDRs in PreExpand, which always runs before PostExpand. Report it
			// as an internal error rather than panicking so a broken ordering
			// cannot take down the provider process.
			diags.AddError(
				"Internal error",
				fmt.Sprintf("BUG: unparseable cluster network CIDR %q passed validation", value),
			)
			return ipnet.IPNet{}, false
		}
		return ipnet.IPNet(*network), true
	}

	if machineCIDR != "" {
		if cidr, ok := parse(machineCIDR); ok {
			obj.Spec.HostedCluster.Networking.MachineNetwork = []hypershiftv1beta1.MachineNetworkEntry{
				{CIDR: cidr},
			}
		}
	}
	if podCIDR != "" {
		entry := hypershiftv1beta1.ClusterNetworkEntry{}
		if cidr, ok := parse(podCIDR); ok {
			entry.CIDR = cidr
		}
		if !input.Host_prefix.IsNull() && !input.Host_prefix.IsUnknown() {
			entry.HostPrefix = int32(input.Host_prefix.ValueInt64())
		}
		if entry.CIDR.IP != nil {
			obj.Spec.HostedCluster.Networking.ClusterNetwork = []hypershiftv1beta1.ClusterNetworkEntry{entry}
		}
	}
	if serviceCIDR != "" {
		if cidr, ok := parse(serviceCIDR); ok {
			obj.Spec.HostedCluster.Networking.ServiceNetwork = []hypershiftv1beta1.ServiceNetworkEntry{
				{CIDR: cidr},
			}
		}
	}
	return diags
}

// PostExpand synchronizes proxy settings and builds the Platform spec with
// RolesRef and AWS configuration.
func (h *ClusterHandlerImpl) PostExpand(
	ctx context.Context,
	input *ClusterState,
	obj *v1alpha1.Cluster,
) diag.Diagnostics {
	var diags diag.Diagnostics

	proxy := &v1alpha1.ProxyConfiguration{}
	hasProxyInput := false
	if !input.HttpProxy.IsNull() && !input.HttpProxy.IsUnknown() {
		proxy.HTTPProxy = input.HttpProxy.ValueString()
		hasProxyInput = true
	}
	if !input.HttpsProxy.IsNull() && !input.HttpsProxy.IsUnknown() {
		proxy.HTTPSProxy = input.HttpsProxy.ValueString()
		hasProxyInput = true
	}
	if !input.NoProxy.IsNull() && !input.NoProxy.IsUnknown() {
		proxy.NoProxy = input.NoProxy.ValueString()
		hasProxyInput = true
	}
	if hasProxyInput && obj.Spec.HostedCluster.Configuration == nil {
		obj.Spec.HostedCluster.Configuration = &v1alpha1.ClusterConfiguration{}
	}
	// pathbind skips zero values, so it cannot clear proxy fields on update.
	// Reconcile the full proxy block from the plan, including when all fields
	// have been removed from the Terraform configuration.
	if obj.Spec.HostedCluster.Configuration != nil {
		if hasProxyInput {
			obj.Spec.HostedCluster.Configuration.Proxy = proxy
		} else {
			obj.Spec.HostedCluster.Configuration.Proxy = nil
		}
	}
	// pathbind skips empty strings, but an explicit empty base_domain_prefix is
	// meaningful: it disables the hosted-cluster name prefix.
	if !input.BaseDomainPrefix.IsNull() && !input.BaseDomainPrefix.IsUnknown() {
		dnsPrefix := input.BaseDomainPrefix.ValueString()
		obj.Spec.HostedCluster.DNS.BaseDomainPrefix = &dnsPrefix
	}

	// Networking CIDRs are consumer-only friendly attributes; the raw network
	// bundle passthrough stays available for advanced use.
	diags.Append(applyClusterNetworking(input, obj)...)

	prefix := input.Operator_roles_prefix.ValueString()
	partition := awsBundleStringValue(input.Aws, "aws_partition")
	if partition == "" {
		partition = "aws"
	}

	var azs []string
	var azDiags diag.Diagnostics
	azs, azDiags = awsBundleStringList(ctx, input.Aws, "availability_zones")
	diags.Append(azDiags...)
	if diags.HasError() || len(azs) == 0 {
		return diags
	}

	var subnetIDs []string
	var subnetDiags diag.Diagnostics
	subnetIDs, subnetDiags = awsBundleStringList(ctx, input.Aws, "aws_subnet_ids")
	diags.Append(subnetDiags...)
	if diags.HasError() || len(subnetIDs) == 0 {
		return diags
	}

	var allowedPrincipals []string
	var allowedPrincipalsDiags diag.Diagnostics
	allowedPrincipals, allowedPrincipalsDiags = awsBundleStringList(
		ctx, input.Aws, "additional_allowed_principals",
	)
	diags.Append(allowedPrincipalsDiags...)
	if diags.HasError() {
		return diags
	}

	az := azs[0]
	subnetID := subnetIDs[0]
	vpcID := awsBundleStringValue(input.Aws, "vpc_id")
	region := input.Cloud_region.ValueString()

	// Compute RolesRef
	rolesRef := computeRolesRef(prefix, h.accountID, partition)
	// Build Platform spec with AWS configuration
	awsSpec := &v1alpha1.AWSPlatformSpec{
		Region:                      region,
		RolesRef:                    rolesRef,
		AdditionalAllowedPrincipals: allowedPrincipals,
		CloudProviderConfig: &hypershiftv1beta1.AWSCloudProviderConfig{
			VPC:  vpcID,
			Zone: az,
			Subnet: &hypershiftv1beta1.AWSResourceReference{
				ID: &subnetID,
			},
		},
	}

	// Set the complete Platform spec
	obj.Spec.HostedCluster.Platform = v1alpha1.PlatformSpec{
		Type: hypershiftv1beta1.AWSPlatform,
		AWS:  awsSpec,
	}

	if input.No_cni.ValueBool() {
		obj.Spec.HostedCluster.Networking.NetworkType = hypershiftv1beta1.Other
	}

	return diags
}

func clusterNetworkType(network types.Object) string {
	if network.IsNull() || network.IsUnknown() {
		return ""
	}
	value, ok := network.Attributes()["network_type"].(types.String)
	if !ok || value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

func awsBundleStringValue(bundle types.Object, name string) string {
	if bundle.IsNull() || bundle.IsUnknown() {
		return ""
	}
	value, ok := bundle.Attributes()[name].(types.String)
	if !ok || value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

func awsBundleStringList(ctx context.Context, bundle types.Object, name string) ([]string, diag.Diagnostics) {
	if bundle.IsNull() || bundle.IsUnknown() {
		return nil, nil
	}
	value, ok := bundle.Attributes()[name].(types.List)
	if !ok || value.IsNull() || value.IsUnknown() {
		return nil, nil
	}
	var result []string
	return result, value.ElementsAs(ctx, &result, false)
}

func awsBundleWithString(bundle types.Object, name, value string) (types.Object, diag.Diagnostics) {
	if bundle.IsNull() || bundle.IsUnknown() {
		return bundle, diag.Diagnostics{diag.NewErrorDiagnostic("Invalid AWS bundle", "AWS bundle is null or unknown")}
	}
	attributes := bundle.Attributes()
	attributes[name] = types.StringValue(value)
	typesByName := make(map[string]attr.Type, len(attributes))
	for attributeName, attributeValue := range attributes {
		typesByName[attributeName] = attributeValue.Type(context.Background())
	}
	return types.ObjectValue(typesByName, attributes)
}

func awsBundleWithStringList(bundle types.Object, name string, values []string) types.Object {
	if bundle.IsNull() || bundle.IsUnknown() {
		return bundle
	}

	attributes := bundle.Attributes()
	if len(values) == 0 {
		// Optional+Computed list attributes plan as an empty list when the
		// practitioner explicitly clears them. Returning null here would make
		// Terraform fail with "Provider produced inconsistent result after
		// apply" (planned empty list, state null). Preserve the empty list when
		// the plan/state already carries one; keep null for unset attributes.
		if existing, ok := attributes[name].(types.List); ok && !existing.IsNull() && !existing.IsUnknown() {
			attributes[name], _ = types.ListValue(types.StringType, nil)
		} else {
			attributes[name] = types.ListNull(types.StringType)
		}
	} else {
		elements := make([]attr.Value, len(values))
		for index, value := range values {
			elements[index] = types.StringValue(value)
		}
		attributes[name], _ = types.ListValue(types.StringType, elements)
	}

	typesByName := make(map[string]attr.Type, len(attributes))
	for attributeName, attributeValue := range attributes {
		typesByName[attributeName] = attributeValue.Type(context.Background())
	}
	merged, _ := types.ObjectValue(typesByName, attributes)
	return merged
}

// PostResponse is called after API operations
func (h *ClusterHandlerImpl) PostResponse(ctx context.Context, resp *v1alpha1.Cluster) diag.Diagnostics {
	return diag.Diagnostics{}
}

// PostFlatten populates computed fields in the state from the API response
func (h *ClusterHandlerImpl) PostFlatten(ctx context.Context, state *ClusterState, resp *v1alpha1.Cluster) {
	if resp == nil {
		return
	}
	// The attribute is immutable and create-only, so an API response that
	// omits the prefix leaves the managed state value untouched; nulling it
	// here would fail apply with an inconsistent result when an explicitly
	// empty base_domain_prefix was requested but the API does not echo it.
	if resp.Spec.HostedCluster.DNS.BaseDomainPrefix != nil {
		state.BaseDomainPrefix = types.StringValue(*resp.Spec.HostedCluster.DNS.BaseDomainPrefix)
	}
	// Populate Phase from status (consumer-only field, not mapped via pathbind)
	// Default to "WaitingForPlacement" if not yet set by the controller
	if resp.Status.Phase != "" {
		state.Phase = types.StringValue(string(resp.Status.Phase))
	} else {
		state.Phase = types.StringValue(string(v1alpha1.ClusterPhaseWaitingForPlacement))
	}
	// Populate API URL from control plane endpoint host
	// Default to empty string if not yet computed by the controller
	if resp.Status.ControlPlaneEndpoint.Host != "" {
		state.Api_url = types.StringValue(resp.Status.ControlPlaneEndpoint.Host)
	} else {
		state.Api_url = types.StringValue("")
	}
	state.No_cni = types.BoolValue(resp.Spec.HostedCluster.Networking.NetworkType == hypershiftv1beta1.Other)
	if state.No_cni.ValueBool() && !state.Network.IsNull() && !state.Network.IsUnknown() {
		attributes := state.Network.Attributes()
		attributes["network_type"] = types.StringNull()
		state.Network, _ = types.ObjectValue(state.Network.AttributeTypes(ctx), attributes)
	}

	var principals []string
	if resp.Spec.HostedCluster.Platform.AWS != nil {
		principals = resp.Spec.HostedCluster.Platform.AWS.AdditionalAllowedPrincipals
	}
	state.Aws = awsBundleWithStringList(state.Aws, "additional_allowed_principals", principals)

	// Refresh the friendly networking attributes from the API response. Each
	// attribute is only refreshed when managed (non-null in state) so the
	// platform defaults (e.g. the default pod network) never leak into an
	// unmanaged attribute and report phantom drift on the next plan.
	networking := resp.Spec.HostedCluster.Networking
	if !state.Machine_cidr.IsNull() {
		if len(networking.MachineNetwork) > 0 {
			state.Machine_cidr = types.StringValue(networking.MachineNetwork[0].CIDR.String())
		} else {
			state.Machine_cidr = types.StringNull()
		}
	}
	if !state.Pod_cidr.IsNull() {
		if len(networking.ClusterNetwork) > 0 {
			state.Pod_cidr = types.StringValue(networking.ClusterNetwork[0].CIDR.String())
		} else {
			state.Pod_cidr = types.StringNull()
		}
	}
	if !state.Service_cidr.IsNull() {
		if len(networking.ServiceNetwork) > 0 {
			state.Service_cidr = types.StringValue(networking.ServiceNetwork[0].CIDR.String())
		} else {
			state.Service_cidr = types.StringNull()
		}
	}
	if !state.Host_prefix.IsNull() {
		if len(networking.ClusterNetwork) > 0 {
			state.Host_prefix = types.Int64Value(int64(networking.ClusterNetwork[0].HostPrefix))
		} else {
			state.Host_prefix = types.Int64Null()
		}
	}
}

// computeRolesRef builds the RolesRef from operator prefix and account ID
func computeRolesRef(prefix, accountID, partition string) hypershiftv1beta1.AWSRolesRef {
	arn := func(suffix string) string {
		return fmt.Sprintf("arn:%s:iam::%s:role/%s%s", partition, accountID, prefix, suffix)
	}
	return hypershiftv1beta1.AWSRolesRef{
		IngressARN:              arn("-ingress"),
		KubeCloudControllerARN:  arn("-cloud-controller-manager"),
		StorageARN:              arn("-ebs-csi"),
		ImageRegistryARN:        arn("-image-registry"),
		NetworkARN:              arn("-network-config"),
		ControlPlaneOperatorARN: arn("-control-plane-operator"),
		NodePoolManagementARN:   arn("-node-pool-management"),
	}
}

// NewClusterHandlerImpl creates a new ClusterHandlerImpl instance.
func NewClusterHandlerImpl(client seaplane.Interface, accountID string, callerARN string) ClusterHandler {
	return &ClusterHandlerImpl{
		accountID: accountID,
		callerARN: callerARN,
	}
}
