// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package attrvalidators

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Zero egress validator", func() {
	mapRequest := func(elements map[string]attr.Value) validator.MapRequest {
		return validator.MapRequest{
			Path:           path.Root("properties"),
			PathExpression: path.MatchRoot("properties"),
			ConfigValue:    types.MapValueMust(types.StringType, elements),
		}
	}

	validate := func(request validator.MapRequest) *validator.MapResponse {
		response := &validator.MapResponse{}
		ZeroEgressMapValidator().ValidateMap(context.Background(), request, response)
		return response
	}

	DescribeTable("should validate correctly",
		func(request validator.MapRequest, expectedErr bool) {
			Expect(validate(request).Diagnostics.HasError()).To(Equal(expectedErr))
		},
		Entry("absent zero_egress -> ok",
			mapRequest(map[string]attr.Value{"team": types.StringValue("core")}),
			false,
		),
		Entry("canonical true -> ok",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("true")}),
			false,
		),
		Entry("canonical false -> ok",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("false")}),
			false,
		),
		Entry("uppercase TRUE -> error",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("TRUE")}),
			true,
		),
		Entry("numeric 1 -> error",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("1")}),
			true,
		),
		Entry("banana -> error",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("banana")}),
			true,
		),
		Entry("empty string -> error",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("")}),
			true,
		),
		Entry("unknown element -> ok",
			mapRequest(map[string]attr.Value{"zero_egress": types.StringUnknown()}),
			false,
		),
		Entry("unknown map -> ok",
			validator.MapRequest{
				Path:           path.Root("properties"),
				PathExpression: path.MatchRoot("properties"),
				ConfigValue:    types.MapUnknown(types.StringType),
			},
			false,
		),
		Entry("null map -> ok",
			validator.MapRequest{
				Path:           path.Root("properties"),
				PathExpression: path.MatchRoot("properties"),
				ConfigValue:    types.MapNull(types.StringType),
			},
			false,
		),
	)

	It("reports the offending value in the diagnostic", func() {
		response := validate(mapRequest(map[string]attr.Value{"zero_egress": types.StringValue("TRUE")}))
		Expect(response.Diagnostics.HasError()).To(BeTrue())
		Expect(response.Diagnostics[0].Detail()).To(ContainSubstring(`"TRUE"`))
	})
})
