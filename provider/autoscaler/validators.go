/*
Copyright (c) 2023 Red Hat, Inc.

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

package autoscaler

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/common/attrvalidators"
)

func StringFloatRangeValidator(desc string, min float64, max float64) validator.String {
	return attrvalidators.NewStringValidator(desc, func(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
		attribute := &types.String{}
		diag := req.Config.GetAttribute(ctx, req.Path, attribute)

		if diag.HasError() {
			// No attribute to validate
			return
		}

		if attribute.IsNull() || attribute.IsUnknown() {
			// No need to validate
			return
		}

		number, err := strconv.ParseFloat(attribute.ValueString(), 64)
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Value cannot be parsed to a float value",
				fmt.Sprintf("Value '%s' cannot be parsed to a float value", attribute.ValueString()),
			)
			return
		}

		// ParseFloat accepts "NaN" and "Inf"; both comparisons are false for NaN, so they
		// must be rejected explicitly or the value reaches the API as an invalid number.
		if math.IsNaN(number) || math.IsInf(number, 0) || number < min || number > max {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Value out of range",
				fmt.Sprintf("Value '%f' is out of range %f - %f", number, min, max),
			)
		}
	})
}

func RangeValidator(desc string) validator.Object {
	return attrvalidators.NewObjectValidator("min and max must be not negative values and max must be greater or equal to min",
		func(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
			resourceRange := &ResourceRange{}
			diag := req.Config.GetAttribute(ctx, req.Path, resourceRange)
			if diag.HasError() {
				// No attribute to validate
				return
			}

			steps := []string{}
			for _, step := range req.Path.Steps() {
				steps = append(steps, fmt.Sprintf("%s", step))
			}
			if resourceRange.Min.ValueInt64() < 0 {
				resp.Diagnostics.AddAttributeError(
					req.Path,
					"Invalid resource range",
					fmt.Sprintf("Attribute '%s.min' value must be at least 0, got: %d",
						strings.Join(steps, "."), resourceRange.Min.ValueInt64()),
				)
			}
			if resourceRange.Min.ValueInt64() > resourceRange.Max.ValueInt64() {
				resp.Diagnostics.AddAttributeError(
					req.Path,
					"Invalid resource range",
					fmt.Sprintf("In '%s' attribute, max value must be greater or equal to min value", strings.Join(steps, ".")),
				)
			}
		})
}

// ExpandersOrderValidator rejects a list where Random is not the last strategy. Random
// resolves all remaining ties, so the API requires it last when it is combined with others.
func ExpandersOrderValidator(desc string) validator.List {
	return attrvalidators.NewListValidator(desc, func(
		ctx context.Context, req validator.ListRequest, resp *validator.ListResponse,
	) {
		if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
			return
		}

		var values []types.String
		resp.Diagnostics.Append(req.ConfigValue.ElementsAs(ctx, &values, false)...)
		if resp.Diagnostics.HasError() {
			return
		}

		for index, value := range values {
			if value.ValueString() == "Random" && index != len(values)-1 {
				resp.Diagnostics.AddAttributeError(
					req.Path,
					"Invalid expander order",
					"Expander 'Random' resolves all remaining ties and must be the last entry",
				)
			}
		}
	})
}

// StringMaxDecimalPlacesValidator rejects a value with more decimal places than the API accepts.
// The check is on the parsed value, so "0.500" carries the same precision as "0.5".
func StringMaxDecimalPlacesValidator(desc string, places int) validator.String {
	return attrvalidators.NewStringValidator(desc, func(
		ctx context.Context, req validator.StringRequest, resp *validator.StringResponse,
	) {
		attribute := &types.String{}
		diag := req.Config.GetAttribute(ctx, req.Path, attribute)

		if diag.HasError() || attribute.IsNull() || attribute.IsUnknown() {
			// No value to validate, or the range validator already reported it.
			return
		}

		// Exact decimal arithmetic: a float tolerance accepts "0.150000000001" for two
		// places, and the provider sends the string as configured.
		number, ok := new(big.Rat).SetString(attribute.ValueString())
		if !ok {
			return
		}

		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
		if !new(big.Rat).Mul(number, new(big.Rat).SetInt(scale)).IsInt() {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Too many decimal places",
				fmt.Sprintf("Value '%s' must have at most %d decimal places", attribute.ValueString(), places),
			)
		}
	})
}

func PositiveDurationStringValidator(desc string) validator.String {
	return attrvalidators.NewStringValidator(desc, func(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
		attribute := &types.String{}
		diag := req.Config.GetAttribute(ctx, req.Path, attribute)

		if diag.HasError() {
			// No attribute to validate
			return
		}

		if attribute.IsNull() || attribute.IsUnknown() {
			// No need to validate
			return
		}

		duration, err := time.ParseDuration(attribute.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Value cannot be parsed to a duration string",
				fmt.Sprintf("Value '%s' cannot be parsed to a duration string. A duration "+
					"string is a sequence of decimal numbers and a time unit suffix such as \"300m\", "+
					"\"1.5h\" or \"2h45m\"",
					attribute.ValueString()),
			)
			return
		}

		if duration < 0 {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Invalid positive duration",
				fmt.Sprintf("Only positive durations are allowed, got '%v'",
					attribute.ValueString()),
			)
			return
		}
	})
}
