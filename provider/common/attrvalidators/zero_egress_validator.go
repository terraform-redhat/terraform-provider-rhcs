// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package attrvalidators

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/common"
)

// ZeroEgressMapValidator requires the well-known zero_egress property in the
// cluster properties map to use the canonical lowercase spelling the Seaplane
// Platform API persists ("true" or "false"). Other spellings of these boolean
// values (for example "TRUE" or "1") would be canonicalized by the API on
// write and would otherwise reappear as a perpetual diff.
func ZeroEgressMapValidator() validator.Map {
	return NewMapValidator(
		"Requires the zero_egress property to be the canonical \"true\" or \"false\".",
		validateZeroEgressMap,
	)
}

func validateZeroEgressMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	raw, present := req.ConfigValue.Elements()[common.ZeroEgressPropertyKey]
	if !present {
		return
	}

	value, ok := raw.(types.String)
	if !ok || value.IsNull() || value.IsUnknown() {
		return
	}

	switch spelling := value.ValueString(); spelling {
	case "true", "false":
	default:
		resp.Diagnostics.AddError(
			"Invalid zero_egress property",
			fmt.Sprintf(
				"%s.%s must be the canonical \"true\" or \"false\", got %q. "+
					"The Seaplane API rejects non-boolean values and canonicalizes boolean values to \"true\" or \"false\".",
				req.Path.String(), common.ZeroEgressPropertyKey, spelling),
		)
	}
}
