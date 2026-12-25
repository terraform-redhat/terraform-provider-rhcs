// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package classic

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2/dsl/core" // nolint
	. "github.com/onsi/gomega"             // nolint
	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"
)

var _ = Describe("Rosa Classic fips", func() {
	ctx := context.Background()

	Context("schema", func() {
		It("is an optional and computed resource attribute that keeps its stored value", func() {
			resp := &resource.SchemaResponse{}
			New().Schema(ctx, resource.SchemaRequest{}, resp)
			Expect(resp.Diagnostics.HasError()).To(BeFalse())

			attribute, ok := resp.Schema.Attributes["fips"].(schema.BoolAttribute)
			Expect(ok).To(BeTrue())
			Expect(attribute.Optional).To(BeTrue())
			Expect(attribute.Required).To(BeFalse())
			// Computed lets the provider record the value OCM reports when the
			// configuration omits fips.
			Expect(attribute.Computed).To(BeTrue())
			Expect(attribute.Default).To(BeNil())
			// UseStateForUnknown carries the stored value, including a null stored by
			// earlier provider versions, through updates so the immutability check passes.
			Expect(attribute.PlanModifiers).To(Equal([]planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}))
		})

		It("is a computed-only data source attribute", func() {
			resp := &datasource.SchemaResponse{}
			NewDataSource().Schema(ctx, datasource.SchemaRequest{}, resp)
			Expect(resp.Diagnostics.HasError()).To(BeFalse())

			attribute, ok := resp.Schema.Attributes["fips"].(dsschema.BoolAttribute)
			Expect(ok).To(BeTrue())
			Expect(attribute.Computed).To(BeTrue())
			Expect(attribute.Optional).To(BeFalse())
			Expect(attribute.Required).To(BeFalse())
		})
	})

	Context("populateRosaClassicClusterState", func() {
		// populateFips maps a cluster whose fips field is apiFips (absent when nil) onto a
		// state whose fips value is current, and returns the resulting fips value.
		populateFips := func(current types.Bool, apiFips *bool) types.Bool {
			GinkgoHelper()
			clusterJson := generateBasicRosaClassicClusterJson()
			if apiFips != nil {
				clusterJson["fips"] = *apiFips
			}
			clusterJsonString, err := json.Marshal(clusterJson)
			Expect(err).ToNot(HaveOccurred())
			clusterObject, err := cmv1.UnmarshalCluster(clusterJsonString)
			Expect(err).ToNot(HaveOccurred())

			state := &ClusterRosaClassicState{FIPS: current}
			Expect(populateRosaClassicClusterState(ctx, clusterObject, state, mockHttpClient)).To(Succeed())
			return state.FIPS
		}
		enabled := true
		disabled := false

		// An unknown value only reaches populate from a create plan that omits fips.
		It("resolves an omitted fips to true when OCM reports FIPS", func() {
			Expect(populateFips(types.BoolUnknown(), &enabled)).To(Equal(types.BoolValue(true)))
		})

		It("resolves an omitted fips to false when OCM reports FIPS disabled", func() {
			Expect(populateFips(types.BoolUnknown(), &disabled)).To(Equal(types.BoolValue(false)))
		})

		It("resolves an omitted fips to false when OCM doesn't report FIPS", func() {
			Expect(populateFips(types.BoolUnknown(), nil)).To(Equal(types.BoolValue(false)))
		})

		// A null value comes from state stored by earlier provider versions, from import,
		// or from the data source configuration.
		It("keeps a null fips when OCM doesn't report FIPS", func() {
			Expect(populateFips(types.BoolNull(), nil)).To(Equal(types.BoolNull()))
			Expect(populateFips(types.BoolNull(), &disabled)).To(Equal(types.BoolNull()))
		})

		It("records FIPS reported by OCM over a null fips", func() {
			Expect(populateFips(types.BoolNull(), &enabled)).To(Equal(types.BoolValue(true)))
		})

		It("keeps a configured fips that matches OCM", func() {
			Expect(populateFips(types.BoolValue(true), &enabled)).To(Equal(types.BoolValue(true)))
			Expect(populateFips(types.BoolValue(false), &disabled)).To(Equal(types.BoolValue(false)))
		})

		It("doesn't downgrade a stored true when OCM omits the field", func() {
			Expect(populateFips(types.BoolValue(true), nil)).To(Equal(types.BoolValue(true)))
		})

		It("records FIPS reported by OCM even when false was configured", func() {
			// The provider never hides an enabled FIPS mode from state.
			Expect(populateFips(types.BoolValue(false), &enabled)).To(Equal(types.BoolValue(true)))
		})
	})
})
