// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package profilehandler

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/cms"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/config"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/constants"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/log"
)

// recordZStreamUpgradePair stores the Z-stream upgrade edge resolved before provisioning, so
// that the upgrade case follows the same edge instead of resolving one of its own. A nil pair
// means the cluster is provisioned without a version constraint, and removes an edge left
// behind by an earlier run so that the recorded edge always describes the current cluster.
func recordZStreamUpgradePair(pair *cms.ZStreamUpgradePair) error {
	filename := config.GetZStreamUpgradePairFilename()
	if pair == nil {
		// A surviving edge of an earlier run passes both guards of the upgrade case whenever
		// the new cluster happens to run its source version and to still offer its target, so
		// stop before provisioning rather than upgrade along it. Having no edge to remove is
		// the normal case.
		if err := helper.DeleteFile(filename); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf(
				"cannot remove the Z-stream upgrade edge recorded in %s by an earlier run: %w",
				filename, err)
		}
		return nil
	}

	if _, err := helper.CreateFileWithContent(filename, *pair); err != nil {
		return fmt.Errorf("cannot record the Z-stream upgrade edge %s in %s: %w", pair, filename, err)
	}
	log.Logger.Infof("Recorded the Z-stream upgrade edge %s in %s", pair, filename)
	return nil
}

// recordedZStreamUpgradePair returns the Z-stream upgrade edge recorded before provisioning.
// The recorded edge, not the version constraint, drives the upgrade, because the constraint
// reaches the upgrade case only when its own CI step is configured with it. A constraint
// without a recorded edge that satisfies it is an error, so that a constrained upgrade never
// falls back to a target resolved without the constraint.
func recordedZStreamUpgradePair(constraint string) (*cms.ZStreamUpgradePair, error) {
	filename := config.GetZStreamUpgradePairFilename()
	content, err := helper.ReadFile(filename)
	if os.IsNotExist(err) {
		if constraint == "" {
			return nil, nil
		}
		return nil, fmt.Errorf(
			"version constraint %s is configured, but no Z-stream upgrade edge was recorded in %s",
			constraint, filename)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the Z-stream upgrade edge recorded in %s: %w", filename, err)
	}

	var pair cms.ZStreamUpgradePair
	if err = json.Unmarshal([]byte(content), &pair); err != nil {
		return nil, fmt.Errorf("cannot read the Z-stream upgrade edge recorded in %s: %w", filename, err)
	}
	if err = pair.Validate(); err != nil {
		return nil, fmt.Errorf("the Z-stream upgrade edge recorded in %s is unusable: %w", filename, err)
	}

	matches, err := cms.MatchesVersionConstraint(pair.Source, constraint)
	if err != nil {
		return nil, fmt.Errorf("cannot check the Z-stream upgrade edge recorded in %s: %w", filename, err)
	}
	if !matches {
		return nil, fmt.Errorf(
			"the Z-stream upgrade edge %s recorded in %s does not satisfy the configured version constraint %s",
			pair, filename, constraint)
	}
	return &pair, nil
}

// ZStreamUpgradeTarget returns the version the Z-stream upgrade case has to target. It
// follows the edge resolved before the cluster was provisioned, so the cluster has to still
// run its source version and to still offer its target. Without a recorded edge, and only
// then, the target is resolved from the upgrades the cluster offers.
func (ctx *profileContext) ZStreamUpgradeTarget(
	currentVersion string,
	availableUpgrades []string,
) (string, error) {
	recorded, err := recordedZStreamUpgradePair(ctx.GetMajorVersion())
	if err != nil {
		return "", err
	}
	if recorded == nil {
		return cms.GetVersionUpgradeTarget(currentVersion, constants.Z, availableUpgrades)
	}

	log.Logger.Infof("Upgrading along the recorded Z-stream upgrade edge %s", recorded)
	if currentVersion != recorded.Source {
		return "", fmt.Errorf(
			"cluster runs version %s, but the Z-stream upgrade edge recorded before provisioning is %s",
			currentVersion, recorded)
	}
	if !slices.Contains(availableUpgrades, recorded.Target) {
		return "", fmt.Errorf(
			"version %s of the recorded Z-stream upgrade edge %s is not among the upgrades available for"+
				" cluster version %s: %v",
			recorded.Target, recorded, currentVersion, availableUpgrades)
	}
	return recorded.Target, nil
}
