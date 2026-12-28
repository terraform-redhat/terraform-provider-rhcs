// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package cms

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Masterminds/semver"
	client "github.com/openshift-online/ocm-sdk-go"
)

// ZStreamUpgradePair is a Z-stream upgrade edge: source and target share a major and a minor
// version, and the target carries a strictly newer patch version.
type ZStreamUpgradePair struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

func (pair ZStreamUpgradePair) String() string {
	return fmt.Sprintf("%s -> %s", pair.Source, pair.Target)
}

// Validate reports whether the pair really is a Z-stream upgrade edge, for a pair that was
// not built by SelectZStreamUpgradePair.
func (pair ZStreamUpgradePair) Validate() error {
	source, err := semver.NewVersion(pair.Source)
	if err != nil {
		return fmt.Errorf("%q is not a valid version: %w", pair.Source, err)
	}
	target, err := semver.NewVersion(pair.Target)
	if err != nil {
		return fmt.Errorf("%q is not a valid version: %w", pair.Target, err)
	}
	if !isZStreamUpgrade(source, target) {
		return fmt.Errorf("%s is not a Z-stream upgrade edge", pair)
	}
	return nil
}

// isZStreamUpgrade reports whether target is a Z-stream upgrade of source: two released
// versions that share a major and a minor version, the target carrying a newer patch
// version. A pre-release is excluded, because a Z-stream upgrade case asserts on patch
// version numbers.
func isZStreamUpgrade(source *semver.Version, target *semver.Version) bool {
	return source.Prerelease() == "" &&
		target.Prerelease() == "" &&
		source.Major() == target.Major() &&
		source.Minor() == target.Minor() &&
		source.Patch() < target.Patch()
}

// VersionUpgrades is a version together with the upgrade targets OCM reports for it.
type VersionUpgrades struct {
	Version           string
	AvailableUpgrades []string
}

// versionConstraint restricts versions to a major, and optionally also to a minor, version.
type versionConstraint struct {
	major    int64
	minor    int64
	minorSet bool
}

func (constraint *versionConstraint) String() string {
	if constraint == nil {
		return "unconstrained"
	}
	if constraint.minorSet {
		return fmt.Sprintf("version %d.%d", constraint.major, constraint.minor)
	}
	return fmt.Sprintf("major version %d", constraint.major)
}

// matches reports whether the version satisfies the constraint. A nil constraint matches
// every version.
func (constraint *versionConstraint) matches(version *semver.Version) bool {
	if constraint == nil {
		return true
	}
	if version.Major() != constraint.major {
		return false
	}
	return !constraint.minorSet || version.Minor() == constraint.minor
}

// parseVersionConstraint reads a "major" or "major.minor" version constraint, such as "4" or
// "4.19", the two forms the profile's major version accepts. An empty constraint is
// unconstrained and parses to nil.
func parseVersionConstraint(constraint string) (*versionConstraint, error) {
	if constraint == "" {
		return nil, nil
	}

	invalid := func(err error) error {
		return fmt.Errorf(
			"invalid version constraint %q: expected a major or major.minor version,"+
				" such as `4` or `4.19`: %w", constraint, err)
	}

	parts := strings.Split(constraint, ".")
	if len(parts) > 2 {
		return nil, invalid(fmt.Errorf("%d version numbers given, at most 2 are allowed", len(parts)))
	}

	major, err := parseVersionNumber(parts[0])
	if err != nil {
		return nil, invalid(err)
	}
	parsed := &versionConstraint{major: major}
	if len(parts) == 2 {
		if parsed.minor, err = parseVersionNumber(parts[1]); err != nil {
			return nil, invalid(err)
		}
		parsed.minorSet = true
	}
	return parsed, nil
}

// parseVersionNumber reads one version number, rejecting the signs and the empty string that
// strconv itself would accept or report less clearly.
func parseVersionNumber(number string) (int64, error) {
	if number == "" {
		return 0, fmt.Errorf("a version number is missing")
	}
	if strings.ContainsAny(number, "+-") {
		return 0, fmt.Errorf("%q is not a version number", number)
	}
	return strconv.ParseInt(number, 10, 64)
}

// MatchesVersionConstraint reports whether the version satisfies a "major" or "major.minor"
// version constraint, such as "4" or "4.19". An empty constraint matches every version.
func MatchesVersionConstraint(version string, constraint string) (bool, error) {
	parsed, err := parseVersionConstraint(constraint)
	if err != nil {
		return false, err
	}
	semVersion, err := semver.NewVersion(version)
	if err != nil {
		return false, fmt.Errorf("%q is not a valid version: %w", version, err)
	}
	return parsed.matches(semVersion), nil
}

// newestZStreamTarget returns the newest upgrade in availableUpgrades that is a Z-stream
// upgrade of source, or an empty string when none qualifies. OCM does not promise an order
// for the upgrades it reports, so the newest one is picked rather than the first.
func newestZStreamTarget(source *semver.Version, availableUpgrades []string) string {
	newest := ""
	var newestSem *semver.Version
	for _, upgrade := range availableUpgrades {
		target, err := semver.NewVersion(upgrade)
		if err != nil || !isZStreamUpgrade(source, target) {
			continue
		}
		if newestSem == nil || target.GreaterThan(newestSem) {
			newest, newestSem = upgrade, target
		}
	}
	return newest
}

// SelectZStreamUpgradePair returns the Z-stream upgrade edge to provision from: the newest
// version that OCM reports an eligible target for. An edge is eligible when source and target
// are released versions that share a major and a minor version and the target patch version
// is strictly newer. A non-empty constraint, a "major" or "major.minor" version, restricts
// both ends of the edge to it; an empty one only requires the source and the target to agree
// on their major and minor version.
func SelectZStreamUpgradePair(versions []VersionUpgrades, constraint string) (ZStreamUpgradePair, error) {
	parsedConstraint, err := parseVersionConstraint(constraint)
	if err != nil {
		return ZStreamUpgradePair{}, err
	}

	var selected ZStreamUpgradePair
	var selectedSource *semver.Version
	for _, candidate := range versions {
		source, err := semver.NewVersion(candidate.Version)
		if err != nil {
			continue
		}
		if !parsedConstraint.matches(source) {
			continue
		}
		target := newestZStreamTarget(source, candidate.AvailableUpgrades)
		if target == "" {
			continue
		}
		if selectedSource != nil && !source.GreaterThan(selectedSource) {
			continue
		}
		selected = ZStreamUpgradePair{Source: candidate.Version, Target: target}
		selectedSource = source
	}

	if selectedSource == nil {
		return ZStreamUpgradePair{}, fmt.Errorf(
			"none of the %d candidate versions on %s has an eligible Z-stream upgrade"+
				" (released versions, same major and minor version, newer patch version)",
			len(versions), parsedConstraint)
	}
	return selected, nil
}

// GetZStreamUpgradePair resolves the Z-stream upgrade edge to provision from, out of the
// versions OCM reports for the channel group. It applies the same availability filters as
// GetVersionsWithUpgrades and restricts the edge to the given non-empty version constraint.
func GetZStreamUpgradePair(
	connection *client.Connection,
	channel string,
	constraint string,
	rosaEnabled bool,
	hcpEnableRequired bool,
) (ZStreamUpgradePair, error) {
	// Reject an unusable constraint before spending an OCM round trip on it.
	if _, err := parseVersionConstraint(constraint); err != nil {
		return ZStreamUpgradePair{}, err
	}

	resp, err := ListVersions(connection, versionsWithUpgradesSearch(channel, rosaEnabled, hcpEnableRequired))
	if err != nil {
		return ZStreamUpgradePair{}, fmt.Errorf("cannot list versions of channel group %q: %w", channel, err)
	}
	if resp.Status() != http.StatusOK {
		return ZStreamUpgradePair{}, fmt.Errorf(
			"listing versions of channel group %q returned status %d", channel, resp.Status())
	}

	versions := make([]VersionUpgrades, 0, resp.Items().Len())
	for _, version := range resp.Items().Slice() {
		versions = append(versions, VersionUpgrades{
			Version:           version.RawID(),
			AvailableUpgrades: version.AvailableUpgrades(),
		})
	}
	return SelectZStreamUpgradePair(versions, constraint)
}
