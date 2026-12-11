// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package planmodifiers

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/common"
)

var _ = Describe("ZeroEgress Modifier", func() {
	testSchema := schema.Schema{
		Attributes: map[string]schema.Attribute{
			"testattr": schema.MapAttribute{
				ElementType: types.StringType,
			},
		},
	}

	nullPlan := tfsdk.Plan{
		Schema: testSchema,
		Raw: tftypes.NewValue(
			testSchema.Type().TerraformType(context.Background()),
			nil,
		),
	}

	nullState := tfsdk.State{
		Schema: testSchema,
		Raw: tftypes.NewValue(
			testSchema.Type().TerraformType(context.Background()),
			nil,
		),
	}

	testPlan := func(value types.Map) tfsdk.Plan {
		tfValue, err := value.ToTerraformValue(context.Background())
		if err != nil {
			panic("ToTerraformValue error: " + err.Error())
		}

		return tfsdk.Plan{
			Schema: testSchema,
			Raw: tftypes.NewValue(
				testSchema.Type().TerraformType(context.Background()),
				map[string]tftypes.Value{
					"testattr": tfValue,
				},
			),
		}
	}

	testState := func(value types.Map) tfsdk.State {
		tfValue, err := value.ToTerraformValue(context.Background())
		if err != nil {
			panic("ToTerraformValue error: " + err.Error())
		}

		return tfsdk.State{
			Schema: testSchema,
			Raw: tftypes.NewValue(
				testSchema.Type().TerraformType(context.Background()),
				map[string]tftypes.Value{
					"testattr": tfValue,
				},
			),
		}
	}

	mapValue := func(elements map[string]attr.Value) types.Map {
		return types.MapValueMust(types.StringType, elements)
	}

	runModifier := func(request planmodifier.MapRequest) *planmodifier.MapResponse {
		resp := &planmodifier.MapResponse{
			PlanValue: request.PlanValue,
		}
		ZeroEgress().PlanModifyMap(context.Background(), request, resp)
		return resp
	}

	Context("resource creation", func() {
		It("does not enforce immutability when there is no prior state", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(planmodifier.MapRequest{
				ConfigValue: plan,
				Plan:        testPlan(plan),
				PlanValue:   plan,
				State:       nullState,
				StateValue:  types.MapNull(types.StringType),
			})
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
			Expect(resp.PlanValue).To(Equal(plan))
		})
	})

	Context("resource destroy", func() {
		It("does not enforce immutability for a null plan", func() {
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(planmodifier.MapRequest{
				ConfigValue: types.MapNull(types.StringType),
				Plan:        nullPlan,
				PlanValue:   types.MapNull(types.StringType),
				State:       testState(state),
				StateValue:  state,
			})
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
			Expect(resp.PlanValue).To(Equal(types.MapNull(types.StringType)))
		})
	})

	Context("resource update", func() {
		updateRequest := func(planValue types.Map, stateValue types.Map) planmodifier.MapRequest {
			return planmodifier.MapRequest{
				Path:        path.Root("testattr"),
				ConfigValue: planValue,
				Plan:        testPlan(planValue),
				PlanValue:   planValue,
				State:       testState(stateValue),
				StateValue:  stateValue,
			}
		}

		It("allows an unchanged zero_egress value", func() {
			value := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(value, value))
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
			Expect(resp.PlanValue).To(Equal(value))
		})

		It("allows changing other, mutable properties", func() {
			plan := mapValue(map[string]attr.Value{"team": types.StringValue("platform"), "zero_egress": types.StringValue("true")})
			state := mapValue(map[string]attr.Value{"team": types.StringValue("core"), "zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
		})

		It("rejects flipping zero_egress from false to true", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("false")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeTrue())
			Expect(resp.Diagnostics[0].Summary()).To(Equal(common.AssertionErrorSummaryMessage))
			Expect(resp.Diagnostics[0].Detail()).To(ContainSubstring("testattr.zero_egress"))
		})

		It("rejects flipping zero_egress from true to false", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("false")})
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeTrue())
			Expect(resp.Diagnostics[0].Summary()).To(Equal(common.AssertionErrorSummaryMessage))
		})

		It("rejects adding zero_egress to a non-zero-egress cluster", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			state := mapValue(map[string]attr.Value{"team": types.StringValue("core")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeTrue())
		})

		It("rejects removing zero_egress from a zero-egress cluster", func() {
			plan := mapValue(map[string]attr.Value{"team": types.StringValue("core")})
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeTrue())
		})

		It("treats differently cased spellings as equivalent effective values", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("TRUE")})
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
		})

		It("defers unparseable values to the validator", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("banana")})
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
		})

		It("ignores an unknown zero_egress element", func() {
			plan := mapValue(map[string]attr.Value{"zero_egress": types.StringUnknown()})
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(updateRequest(plan, state))
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
		})

		It("ignores an unknown map", func() {
			plan := types.MapUnknown(types.StringType)
			state := mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})
			resp := runModifier(planmodifier.MapRequest{
				ConfigValue: plan,
				Plan:        testPlan(mapValue(map[string]attr.Value{"zero_egress": types.StringValue("true")})),
				PlanValue:   plan,
				State:       testState(state),
				StateValue:  state,
			})
			Expect(resp.Diagnostics.HasError()).To(BeFalse())
		})
	})
})
