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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2" // nolint
	. "github.com/onsi/gomega"    // nolint
	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"
)

const clusterId = "123"

func scaleDownValue(enabled attr.Value, unneededTime, utilizationThreshold, delayAfterAdd, delayAfterDelete,
	delayAfterFailure attr.Value) types.Object {
	return types.ObjectValueMust(scaleDownAttributeTypes, map[string]attr.Value{
		scaleDownEnabledAttribute:              enabled,
		scaleDownUnneededTimeAttribute:         unneededTime,
		scaleDownUtilizationThresholdAttribute: utilizationThreshold,
		scaleDownDelayAfterAddAttribute:        delayAfterAdd,
		scaleDownDelayAfterDeleteAttribute:     delayAfterDelete,
		scaleDownDelayAfterFailureAttribute:    delayAfterFailure,
	})
}

func scaleDownNull() types.Object {
	return types.ObjectNull(scaleDownAttributeTypes)
}

var _ = Describe("Cluster Autoscaler", func() {
	Context("conversion to terraform state", func() {
		It("successfully populates all fields", func() {
			autoscalerSpec, err := cmv1.NewClusterAutoscaler().
				MaxPodGracePeriod(10).
				PodPriorityThreshold(-10).
				MaxNodeProvisionTime("1h").
				BalancingIgnoredLabels("foo", "bar").
				Expanders("Priority", "LeastWaste").
				MaxFreeDifferenceRatio("0.1").
				KubeClientQPS(-1).
				KubeClientBurst(500).
				ResourceLimits(cmv1.NewAutoscalerResourceLimits().MaxNodesTotal(10)).
				ScaleDown(cmv1.NewAutoscalerScaleDownConfig().
					Enabled(true).
					UnneededTime("10m").
					UtilizationThreshold("0.5").
					DelayAfterAdd("1m").
					DelayAfterDelete("2m").
					DelayAfterFailure("3m")).
				Build()
			Expect(err).ToNot(HaveOccurred())

			var state ClusterAutoscalerState
			Expect(populateAutoscalerState(autoscalerSpec, clusterId, &state)).To(Succeed())
			Expect(state).To(Equal(ClusterAutoscalerState{
				Cluster:              types.StringValue(clusterId),
				MaxPodGracePeriod:    types.Int64Value(10),
				PodPriorityThreshold: types.Int64Value(-10),
				MaxNodeProvisionTime: types.StringValue("1h"),
				BalancingIgnoredLabels: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("foo"), types.StringValue("bar"),
				}),
				Expanders: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("Priority"), types.StringValue("LeastWaste"),
				}),
				MaxFreeDifferenceRatio: types.StringValue("0.1"),
				KubeClientQPS:          types.Int64Value(-1),
				KubeClientBurst:        types.Int64Value(500),
				ResourceLimits: types.ObjectValueMust(resourceLimitsAttributeTypes, map[string]attr.Value{
					maxNodesTotalAttribute: types.Int64Value(10),
				}),
				ScaleDown: scaleDownValue(
					types.BoolValue(true), types.StringValue("10m"), types.StringValue("0.5"),
					types.StringValue("1m"), types.StringValue("2m"), types.StringValue("3m"),
				),
				ResetOnDestroy: types.BoolValue(false),
			}))
		})

		It("clears fields omitted by the API on refresh", func() {
			autoscaler, err := cmv1.NewClusterAutoscaler().Build()
			Expect(err).ToNot(HaveOccurred())
			state := ClusterAutoscalerState{
				BalancingIgnoredLabels: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("foo"),
				}),
				ResourceLimits: types.ObjectValueMust(resourceLimitsAttributeTypes, map[string]attr.Value{
					maxNodesTotalAttribute: types.Int64Value(10),
				}),
				ScaleDown: scaleDownValue(
					types.BoolValue(false), types.StringValue("10m"), types.StringValue("0.5"),
					types.StringValue("1m"), types.StringValue("2m"), types.StringValue("3m"),
				),
			}
			Expect(populateAutoscalerState(autoscaler, clusterId, &state)).To(Succeed())
			Expect(state).To(Equal(ClusterAutoscalerState{
				Cluster:                types.StringValue(clusterId),
				MaxPodGracePeriod:      types.Int64Null(),
				PodPriorityThreshold:   types.Int64Null(),
				MaxNodeProvisionTime:   types.StringNull(),
				BalancingIgnoredLabels: types.ListNull(types.StringType),
				Expanders:              types.ListNull(types.StringType),
				MaxFreeDifferenceRatio: types.StringNull(),
				KubeClientQPS:          types.Int64Null(),
				KubeClientBurst:        types.Int64Null(),
				ResourceLimits:         types.ObjectNull(resourceLimitsAttributeTypes),
				ScaleDown:              scaleDownNull(),
				ResetOnDestroy:         types.BoolValue(false),
			}))
		})

		It("keeps reset_on_destroy through a refresh", func() {
			autoscaler, err := cmv1.NewClusterAutoscaler().Build()
			Expect(err).ToNot(HaveOccurred())
			state := ClusterAutoscalerState{ResetOnDestroy: types.BoolValue(true)}
			Expect(populateAutoscalerState(autoscaler, clusterId, &state)).To(Succeed())
			Expect(state.ResetOnDestroy).To(Equal(types.BoolValue(true)))
		})
	})

	Context("conversion to an OCM API object", func() {
		It("successfully converts all fields from a terraform state", func() {
			state := ClusterAutoscalerState{
				Cluster:              types.StringValue(clusterId),
				MaxPodGracePeriod:    types.Int64Value(10),
				PodPriorityThreshold: types.Int64Value(-10),
				MaxNodeProvisionTime: types.StringValue("1h"),
				BalancingIgnoredLabels: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("foo"), types.StringValue("bar"),
				}),
				Expanders: types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("Priority"), types.StringValue("LeastWaste"),
				}),
				MaxFreeDifferenceRatio: types.StringValue("0.1"),
				KubeClientQPS:          types.Int64Value(-1),
				KubeClientBurst:        types.Int64Value(500),
				ResourceLimits: types.ObjectValueMust(resourceLimitsAttributeTypes, map[string]attr.Value{
					maxNodesTotalAttribute: types.Int64Value(10),
				}),
				ScaleDown: scaleDownValue(
					types.BoolValue(true), types.StringValue("10m"), types.StringValue("0.5"),
					types.StringValue("1m"), types.StringValue("2m"), types.StringValue("3m"),
				),
			}
			autoscaler, err := clusterAutoscalerStateToObject(&state)
			Expect(err).ToNot(HaveOccurred())
			expected, err := cmv1.NewClusterAutoscaler().
				MaxPodGracePeriod(10).
				PodPriorityThreshold(-10).
				MaxNodeProvisionTime("1h").
				BalancingIgnoredLabels("foo", "bar").
				Expanders("Priority", "LeastWaste").
				MaxFreeDifferenceRatio("0.1").
				KubeClientQPS(-1).
				KubeClientBurst(500).
				ResourceLimits(cmv1.NewAutoscalerResourceLimits().MaxNodesTotal(10)).
				ScaleDown(cmv1.NewAutoscalerScaleDownConfig().
					Enabled(true).
					UnneededTime("10m").
					UtilizationThreshold("0.5").
					DelayAfterAdd("1m").
					DelayAfterDelete("2m").
					DelayAfterFailure("3m")).
				Build()
			Expect(err).ToNot(HaveOccurred())
			Expect(autoscaler).To(Equal(expected))
		})

		DescribeTable("omits unset fields instead of sending zero values", func(state ClusterAutoscalerState) {
			autoscaler, err := clusterAutoscalerStateToObject(&state)
			Expect(err).ToNot(HaveOccurred())
			expected, err := cmv1.NewClusterAutoscaler().Build()
			Expect(err).ToNot(HaveOccurred())
			Expect(autoscaler).To(Equal(expected))
		},
			Entry("null values", ClusterAutoscalerState{
				MaxPodGracePeriod:      types.Int64Null(),
				PodPriorityThreshold:   types.Int64Null(),
				MaxNodeProvisionTime:   types.StringNull(),
				BalancingIgnoredLabels: types.ListNull(types.StringType),
				Expanders:              types.ListNull(types.StringType),
				MaxFreeDifferenceRatio: types.StringNull(),
				KubeClientQPS:          types.Int64Null(),
				KubeClientBurst:        types.Int64Null(),
				ResourceLimits:         types.ObjectNull(resourceLimitsAttributeTypes),
				ScaleDown:              scaleDownNull(),
			}),
			Entry("unknown values", ClusterAutoscalerState{
				MaxPodGracePeriod:      types.Int64Unknown(),
				PodPriorityThreshold:   types.Int64Unknown(),
				MaxNodeProvisionTime:   types.StringUnknown(),
				BalancingIgnoredLabels: types.ListUnknown(types.StringType),
				Expanders:              types.ListUnknown(types.StringType),
				MaxFreeDifferenceRatio: types.StringUnknown(),
				KubeClientQPS:          types.Int64Unknown(),
				KubeClientBurst:        types.Int64Unknown(),
				ResourceLimits:         types.ObjectUnknown(resourceLimitsAttributeTypes),
				ScaleDown:              types.ObjectUnknown(scaleDownAttributeTypes),
			}),
		)

		It("emits only the enabled flag when scale down is disabled", func() {
			autoscaler, err := clusterAutoscalerStateToObject(&ClusterAutoscalerState{
				ScaleDown: scaleDownValue(
					types.BoolValue(false), types.StringNull(), types.StringNull(),
					types.StringNull(), types.StringNull(), types.StringNull(),
				),
			})
			Expect(err).ToNot(HaveOccurred())
			expected, err := cmv1.NewClusterAutoscaler().
				ScaleDown(cmv1.NewAutoscalerScaleDownConfig().Enabled(false)).
				Build()
			Expect(err).ToNot(HaveOccurred())
			Expect(autoscaler).To(Equal(expected))
		})

		DescribeTable("rejects other scale down settings when scale down is disabled",
			func(unneededTime, utilizationThreshold, delayAfterAdd, delayAfterDelete, delayAfterFailure attr.Value, name string) {
				_, err := clusterAutoscalerStateToObject(&ClusterAutoscalerState{
					ScaleDown: scaleDownValue(
						types.BoolValue(false), unneededTime, utilizationThreshold,
						delayAfterAdd, delayAfterDelete, delayAfterFailure,
					),
				})
				Expect(err).To(MatchError(
					"scale down cannot be disabled while " + name + " is set: " +
						"remove scale_down." + name + " from configuration",
				))
			},
			Entry("unneeded_time", types.StringValue("10m"), types.StringNull(),
				types.StringNull(), types.StringNull(), types.StringNull(), "unneeded_time"),
			Entry("utilization_threshold", types.StringNull(), types.StringValue("0.5"),
				types.StringNull(), types.StringNull(), types.StringNull(), "utilization_threshold"),
			Entry("delay_after_add", types.StringNull(), types.StringNull(),
				types.StringValue("1m"), types.StringNull(), types.StringNull(), "delay_after_add"),
			Entry("delay_after_delete", types.StringNull(), types.StringNull(),
				types.StringNull(), types.StringValue("2m"), types.StringNull(), "delay_after_delete"),
			Entry("delay_after_failure", types.StringNull(), types.StringNull(),
				types.StringNull(), types.StringNull(), types.StringValue("3m"), "delay_after_failure"),
		)

		It("ignores unknown scale down settings when scale down is disabled", func() {
			autoscaler, err := clusterAutoscalerStateToObject(&ClusterAutoscalerState{
				ScaleDown: scaleDownValue(
					types.BoolValue(false), types.StringUnknown(), types.StringUnknown(),
					types.StringUnknown(), types.StringUnknown(), types.StringUnknown(),
				),
			})
			Expect(err).ToNot(HaveOccurred())
			expected, err := cmv1.NewClusterAutoscaler().
				ScaleDown(cmv1.NewAutoscalerScaleDownConfig().Enabled(false)).
				Build()
			Expect(err).ToNot(HaveOccurred())
			Expect(autoscaler).To(Equal(expected))
		})

		It("sends only the known scale down settings when enabled", func() {
			autoscaler, err := clusterAutoscalerStateToObject(&ClusterAutoscalerState{
				ScaleDown: scaleDownValue(
					types.BoolValue(true), types.StringValue("10m"), types.StringNull(),
					types.StringNull(), types.StringNull(), types.StringNull(),
				),
			})
			Expect(err).ToNot(HaveOccurred())
			expected, err := cmv1.NewClusterAutoscaler().
				ScaleDown(cmv1.NewAutoscalerScaleDownConfig().
					Enabled(true).
					UnneededTime("10m")).
				Build()
			Expect(err).ToNot(HaveOccurred())
			Expect(autoscaler).To(Equal(expected))
		})

		It("inherits a disabled scale down from state when configuration omits it", func() {
			plan := ClusterAutoscalerState{
				ScaleDown: scaleDownValue(
					types.BoolNull(), types.StringValue("10m"), types.StringNull(),
					types.StringNull(), types.StringNull(), types.StringNull(),
				),
			}
			state := ClusterAutoscalerState{
				ScaleDown: scaleDownValue(
					types.BoolValue(false), types.StringValue("10m"), types.StringNull(),
					types.StringNull(), types.StringNull(), types.StringNull(),
				),
			}

			resolveScaleDownEnabled(&plan, &state)

			enabled := plan.ScaleDown.Attributes()[scaleDownEnabledAttribute].(types.Bool)
			Expect(enabled).To(Equal(types.BoolValue(false)))
			_, err := clusterAutoscalerStateToObject(&plan)
			Expect(err).To(MatchError(
				"scale down cannot be disabled while unneeded_time is set: " +
					"remove scale_down.unneeded_time from configuration",
			))
		})

		It("preserves explicitly configured zero values", func() {
			autoscaler, err := clusterAutoscalerStateToObject(&ClusterAutoscalerState{
				MaxPodGracePeriod:      types.Int64Value(0),
				PodPriorityThreshold:   types.Int64Value(0),
				MaxNodeProvisionTime:   types.StringNull(),
				BalancingIgnoredLabels: types.ListValueMust(types.StringType, []attr.Value{}),
				ResourceLimits: types.ObjectValueMust(resourceLimitsAttributeTypes, map[string]attr.Value{
					maxNodesTotalAttribute: types.Int64Value(0),
				}),
				ScaleDown: scaleDownValue(
					types.BoolValue(false), types.StringNull(), types.StringNull(),
					types.StringNull(), types.StringNull(), types.StringNull(),
				),
			})
			Expect(err).ToNot(HaveOccurred())
			maxPodGracePeriod, exists := autoscaler.GetMaxPodGracePeriod()
			Expect(exists).To(BeTrue())
			Expect(maxPodGracePeriod).To(BeZero())
			podPriorityThreshold, exists := autoscaler.GetPodPriorityThreshold()
			Expect(exists).To(BeTrue())
			Expect(podPriorityThreshold).To(BeZero())
			maxNodesTotal, exists := autoscaler.ResourceLimits().GetMaxNodesTotal()
			Expect(exists).To(BeTrue())
			Expect(maxNodesTotal).To(BeZero())
			expectLabels, exists := autoscaler.GetBalancingIgnoredLabels()
			Expect(exists).To(BeTrue())
			Expect(expectLabels).To(BeEmpty())
			enabled, exists := autoscaler.ScaleDown().GetEnabled()
			Expect(exists).To(BeTrue())
			Expect(enabled).To(BeFalse())
			_, exists = autoscaler.ScaleDown().GetUnneededTime()
			Expect(exists).To(BeFalse())
		})
	})
})
