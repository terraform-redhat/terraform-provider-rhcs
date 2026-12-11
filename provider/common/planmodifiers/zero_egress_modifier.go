// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package planmodifiers

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/common"
)

// ZeroEgress returns a map plan modifier that enforces the immutable
// semantics of the well-known `zero_egress` key in the cluster `properties`
// map, mirroring the Seaplane Platform API: the effective value cannot change
// after cluster creation. An absent key reads as false, so adding, removing,
// or flipping the key is rejected at plan time.
//
// Boolean spelling is enforced separately by the canonical-value validator in
// provider/common/attrvalidators; this modifier only compares the effective
// boolean values of state and plan.
func ZeroEgress() planmodifier.Map {
	return zeroEgressModifier{
		"Prevents changing the zero_egress property after cluster creation.",
		"Prevents changing the zero_egress property after cluster creation.",
	}
}

type zeroEgressModifier struct {
	description         string
	markdownDescription string
}

func (m zeroEgressModifier) Description(_ context.Context) string {
	return m.description
}

func (m zeroEgressModifier) MarkdownDescription(_ context.Context) string {
	return m.markdownDescription
}

func effectiveZeroEgress(elements map[string]attr.Value) (bool, bool) {
	raw, present := elements[common.ZeroEgressPropertyKey]
	if !present {
		return false, true
	}
	value, ok := raw.(types.String)
	if !ok || value.IsNull() || value.IsUnknown() {
		return false, false
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value.ValueString()))
	if err != nil {
		return false, false
	}
	return parsed, true
}

func mapElements(value types.Map) map[string]attr.Value {
	elements := map[string]attr.Value{}
	for key, element := range value.Elements() {
		elements[key] = element
	}
	return elements
}

func (m zeroEgressModifier) PlanModifyMap(
	_ context.Context,
	req planmodifier.MapRequest,
	resp *planmodifier.MapResponse,
) {
	// Do not enforce immutability on resource destroy.
	if req.Plan.Raw.IsNull() {
		return
	}

	// An unknown map (e.g. values derived from unknown inputs) cannot be
	// inspected; the API enforces its gates at apply time in that case.
	if req.PlanValue.IsUnknown() {
		return
	}

	planElements := map[string]attr.Value{}
	if !req.PlanValue.IsNull() {
		planElements = mapElements(req.PlanValue)
	}

	// Do not enforce immutability on resource creation.
	if req.State.Raw.IsNull() {
		return
	}

	stateElements := map[string]attr.Value{}
	if !req.StateValue.IsNull() && !req.StateValue.IsUnknown() {
		stateElements = mapElements(req.StateValue)
	}

	planEffective, planOK := effectiveZeroEgress(planElements)
	stateEffective, stateOK := effectiveZeroEgress(stateElements)
	if !planOK || !stateOK {
		// An invalid value is reported by the validator; the API remains the
		// source of truth for unparseable values.
		return
	}

	if planEffective != stateEffective {
		resp.Diagnostics.AddError(
			common.AssertionErrorSummaryMessage,
			fmt.Sprintf(
				"Attribute %s.%s, cannot be changed from %t to %t. "+
					"The zero_egress property is immutable after cluster creation.",
				req.Path.String(), common.ZeroEgressPropertyKey, stateEffective, planEffective),
		)
	}
}
