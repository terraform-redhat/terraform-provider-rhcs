// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package cms

import (
	"github.com/Masterminds/semver"
	client "github.com/openshift-online/ocm-sdk-go"
)

// HCPAutoscalerSettingsMinimalVersion is the first HCP version with the Phase-2 autoscaler settings.
const HCPAutoscalerSettingsMinimalVersion = "4.20.0-0.a"

// SupportsHCPAutoscalerSettings reports whether the cluster version can store balancing ignored
// labels, scale down, expanders, the free difference ratio and the kube client settings.
func SupportsHCPAutoscalerSettings(connection *client.Connection, clusterID string) (bool, error) {
	resp, err := RetrieveClusterDetail(connection, clusterID)
	if err != nil {
		return false, err
	}
	current, err := semver.NewVersion(resp.Body().Version().RawID())
	if err != nil {
		return false, err
	}
	return !current.LessThan(semver.MustParse(HCPAutoscalerSettingsMinimalVersion)), nil
}
