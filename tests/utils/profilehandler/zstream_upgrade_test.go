// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package profilehandler

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"
	sdk "github.com/openshift-online/ocm-sdk-go"
	sdktesting "github.com/openshift-online/ocm-sdk-go/testing"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/cms"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/config"
)

// mixedMajorVersionsResponse holds 4.x and 5.x versions, one of them reporting an upgrade
// across the major version boundary, as OCM would during a major version transition.
const mixedMajorVersionsResponse = `{
  "kind": "VersionList",
  "page": 1,
  "size": 3,
  "total": 3,
  "items": [
    {
      "kind": "Version",
      "id": "openshift-v4.19.5",
      "raw_id": "4.19.5",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["4.19.6", "4.20.0"]
    },
    {
      "kind": "Version",
      "id": "openshift-v4.20.1",
      "raw_id": "4.20.1",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["4.20.2", "5.20.0"]
    },
    {
      "kind": "Version",
      "id": "openshift-v5.20.0",
      "raw_id": "5.20.0",
      "enabled": true,
      "rosa_enabled": true,
      "channel_group": "stable",
      "available_upgrades": ["5.20.1"]
    }
  ]
}`

// useTemporaryOutputDir points the harness output directory, which carries the recorded
// Z-stream upgrade edge between CI steps, at a directory of this test.
func useTemporaryOutputDir(t *testing.T) {
	t.Helper()
	t.Setenv(config.EnvTestOutput, t.TempDir())
}

// stubbedOCM serves the given version list and returns a connection to it.
func stubbedOCM(t *testing.T, versionList string) *sdk.Connection {
	t.Helper()
	gomega.RegisterTestingT(t)

	server, ca := sdktesting.MakeTCPTLSServer()
	server.RouteToHandler(http.MethodGet, "/api/clusters_mgmt/v1/versions",
		ghttp.RespondWith(http.StatusOK, versionList,
			http.Header{"Content-Type": []string{"application/json"}}))

	connection, err := sdk.NewConnectionBuilder().
		URL(server.URL()).
		TrustedCAFile(ca).
		Tokens(sdktesting.MakeTokenString("Bearer", 10*time.Minute)).
		BuildContext(context.Background())
	if err != nil {
		t.Fatalf("sdk.NewConnectionBuilder() returned %v, want no error", err)
	}
	t.Cleanup(func() {
		connection.Close()
		server.Close()
	})
	return connection
}

func recordedEdgeExists(t *testing.T) bool {
	t.Helper()
	_, err := os.Stat(config.GetZStreamUpgradePairFilename())
	return err == nil
}

func TestPrepareZStreamVersionWithoutConstraint(t *testing.T) {
	useTemporaryOutputDir(t)
	ctx := &profileContext{profile: &Profile{}}

	version, err := ctx.prepareZStreamVersion(stubbedOCM(t, mixedMajorVersionsResponse), "stable")
	if err != nil {
		t.Fatalf("prepareZStreamVersion() returned %v, want no error", err)
	}

	// Unchanged behavior: the newest version offering a Z-stream upgrade, and no edge kept.
	if version != "5.20.0" {
		t.Fatalf("prepareZStreamVersion() = %q, want %q", version, "5.20.0")
	}
	if ctx.zStreamUpgradePair != nil {
		t.Fatalf("zStreamUpgradePair = %v, want no edge", ctx.zStreamUpgradePair)
	}
}

func TestPrepareZStreamVersionWithConstraint(t *testing.T) {
	useTemporaryOutputDir(t)
	ctx := &profileContext{profile: &Profile{MajorVersion: "4"}}

	version, err := ctx.prepareZStreamVersion(stubbedOCM(t, mixedMajorVersionsResponse), "stable")
	if err != nil {
		t.Fatalf("prepareZStreamVersion() returned %v, want no error", err)
	}

	if version != "4.20.1" {
		t.Fatalf("prepareZStreamVersion() = %q, want %q", version, "4.20.1")
	}
	want := cms.ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}
	if ctx.zStreamUpgradePair == nil || *ctx.zStreamUpgradePair != want {
		t.Fatalf("zStreamUpgradePair = %v, want %v", ctx.zStreamUpgradePair, want)
	}
	// The edge reaches the file only when the cluster it belongs to is created.
	if recordedEdgeExists(t) {
		t.Fatal("an edge was recorded before the cluster was created, want none")
	}
}

func TestPrepareZStreamVersionWithoutEligibleEdge(t *testing.T) {
	useTemporaryOutputDir(t)
	ctx := &profileContext{profile: &Profile{MajorVersion: "6"}}

	_, err := ctx.prepareZStreamVersion(stubbedOCM(t, mixedMajorVersionsResponse), "stable")
	if err == nil {
		t.Fatal("prepareZStreamVersion() returned no error, want an unresolvable edge error")
	}
}

func TestPrepareZStreamVersionWithInvalidConstraint(t *testing.T) {
	useTemporaryOutputDir(t)
	ctx := &profileContext{profile: &Profile{MajorVersion: "four"}}

	_, err := ctx.prepareZStreamVersion(stubbedOCM(t, mixedMajorVersionsResponse), "stable")
	if err == nil {
		t.Fatal("prepareZStreamVersion() returned no error, want an invalid constraint error")
	}
}

func TestZStreamUpgradeTargetFollowsTheRecordedEdge(t *testing.T) {
	useTemporaryOutputDir(t)
	ctx := &profileContext{profile: &Profile{MajorVersion: "4"}}
	recorded := cms.ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}
	if err := recordZStreamUpgradePair(&recorded); err != nil {
		t.Fatalf("recordZStreamUpgradePair() returned %v, want no error", err)
	}

	// 4.20.3 comes first, so an unconstrained resolution would pick it over the recorded target.
	target, err := ctx.ZStreamUpgradeTarget("4.20.1", []string{"4.20.3", "4.20.2", "4.21.0"})
	if err != nil {
		t.Fatalf("ZStreamUpgradeTarget() returned %v, want no error", err)
	}
	if target != "4.20.2" {
		t.Fatalf("ZStreamUpgradeTarget() = %q, want %q", target, "4.20.2")
	}
}

func TestZStreamUpgradeTargetFollowsTheRecordedEdgeWithoutTheConstraint(t *testing.T) {
	useTemporaryOutputDir(t)
	// The upgrade runs in its own CI step, which may not carry the version constraint.
	ctx := &profileContext{profile: &Profile{}}
	recorded := cms.ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}
	if err := recordZStreamUpgradePair(&recorded); err != nil {
		t.Fatalf("recordZStreamUpgradePair() returned %v, want no error", err)
	}

	// 4.20.3 comes first, so an unconstrained resolution would pick it over the recorded target.
	target, err := ctx.ZStreamUpgradeTarget("4.20.1", []string{"4.20.3", "4.20.2"})
	if err != nil {
		t.Fatalf("ZStreamUpgradeTarget() returned %v, want no error", err)
	}
	if target != "4.20.2" {
		t.Fatalf("ZStreamUpgradeTarget() = %q, want %q", target, "4.20.2")
	}
}

func TestZStreamUpgradeTargetWithoutRecordedEdge(t *testing.T) {
	useTemporaryOutputDir(t)
	ctx := &profileContext{profile: &Profile{}}

	// Unchanged behavior: the target comes from the upgrades the cluster offers.
	target, err := ctx.ZStreamUpgradeTarget("4.20.1", []string{"4.21.0", "4.20.3"})
	if err != nil {
		t.Fatalf("ZStreamUpgradeTarget() returned %v, want no error", err)
	}
	if target != "4.20.3" {
		t.Fatalf("ZStreamUpgradeTarget() = %q, want %q", target, "4.20.3")
	}
}

func TestZStreamUpgradeTargetFailures(t *testing.T) {
	tests := []struct {
		name              string
		constraint        string
		recorded          string
		currentVersion    string
		availableUpgrades []string
	}{
		{
			name:              "constraint without a recorded edge",
			constraint:        "4",
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.20.2"},
		},
		{
			name:              "recorded edge is not json",
			constraint:        "4",
			recorded:          "4.20.1 -> 4.20.2",
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.20.2"},
		},
		{
			name:              "recorded edge has no source",
			constraint:        "4",
			recorded:          `{"target":"4.20.2"}`,
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.20.2"},
		},
		{
			name:              "recorded edge has no target",
			constraint:        "4",
			recorded:          `{"source":"4.20.1"}`,
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.20.2"},
		},
		{
			name:              "recorded edge is not a Z-stream upgrade",
			constraint:        "4",
			recorded:          `{"source":"4.20.1","target":"4.21.0"}`,
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.21.0"},
		},
		{
			name:              "recorded edge is on another major version",
			constraint:        "5",
			recorded:          `{"source":"4.20.1","target":"4.20.2"}`,
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.20.2"},
		},
		{
			name:              "cluster is not on the recorded source version",
			constraint:        "4",
			recorded:          `{"source":"4.20.1","target":"4.20.2"}`,
			currentVersion:    "4.20.0",
			availableUpgrades: []string{"4.20.2"},
		},
		{
			name:              "recorded target is no longer available",
			constraint:        "4",
			recorded:          `{"source":"4.20.1","target":"4.20.2"}`,
			currentVersion:    "4.20.1",
			availableUpgrades: []string{"4.20.3"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			useTemporaryOutputDir(t)
			if tc.recorded != "" {
				filename := config.GetZStreamUpgradePairFilename()
				if err := os.WriteFile(filename, []byte(tc.recorded), 0644); err != nil {
					t.Fatalf("os.WriteFile() returned %v, want no error", err)
				}
			}
			ctx := &profileContext{profile: &Profile{MajorVersion: tc.constraint}}

			if _, err := ctx.ZStreamUpgradeTarget(tc.currentVersion, tc.availableUpgrades); err == nil {
				t.Fatal("ZStreamUpgradeTarget() returned no error, want one")
			}
		})
	}
}

// TestResolvedEdgeReachesTheUpgradeCase walks the whole handoff: resolve the edge as the
// cluster creation does, record it as CreateRHCSClusterByProfile does, then consume it as the
// upgrade case does, with the upgrade running in a step that does not carry the constraint.
func TestResolvedEdgeReachesTheUpgradeCase(t *testing.T) {
	useTemporaryOutputDir(t)
	creation := &profileContext{profile: &Profile{MajorVersion: "4"}}

	version, err := creation.prepareZStreamVersion(stubbedOCM(t, mixedMajorVersionsResponse), "stable")
	if err != nil {
		t.Fatalf("prepareZStreamVersion() returned %v, want no error", err)
	}
	if err = recordZStreamUpgradePair(creation.zStreamUpgradePair); err != nil {
		t.Fatalf("recordZStreamUpgradePair() returned %v, want no error", err)
	}

	upgrade := &profileContext{profile: &Profile{}}
	// 4.20.3 comes first, so an unconstrained resolution would pick it over the recorded target.
	target, err := upgrade.ZStreamUpgradeTarget(version, []string{"4.20.3", "4.20.2"})
	if err != nil {
		t.Fatalf("ZStreamUpgradeTarget() returned %v, want no error", err)
	}
	if version != "4.20.1" || target != "4.20.2" {
		t.Fatalf("resolved %q -> %q, want %q -> %q", version, target, "4.20.1", "4.20.2")
	}
}

func TestRecordZStreamUpgradePairRemovesAStaleEdge(t *testing.T) {
	useTemporaryOutputDir(t)
	recorded := cms.ZStreamUpgradePair{Source: "4.20.1", Target: "4.20.2"}
	if err := recordZStreamUpgradePair(&recorded); err != nil {
		t.Fatalf("recordZStreamUpgradePair() returned %v, want no error", err)
	}

	// A cluster created without a constraint must not inherit an earlier run's edge.
	if err := recordZStreamUpgradePair(nil); err != nil {
		t.Fatalf("recordZStreamUpgradePair(nil) returned %v, want no error", err)
	}
	if recordedEdgeExists(t) {
		t.Fatal("the stale edge was kept, want it removed")
	}
}

func TestRecordZStreamUpgradePairWithoutAnEdgeToRemove(t *testing.T) {
	useTemporaryOutputDir(t)

	// Nothing recorded yet is the normal case for a cluster created without a constraint.
	if err := recordZStreamUpgradePair(nil); err != nil {
		t.Fatalf("recordZStreamUpgradePair(nil) returned %v, want no error", err)
	}
	if recordedEdgeExists(t) {
		t.Fatal("an edge was created, want none")
	}
}

func TestRecordZStreamUpgradePairFailsOnUndeletableStaleEdge(t *testing.T) {
	useTemporaryOutputDir(t)
	filename := config.GetZStreamUpgradePairFilename()

	// A non-empty directory at the edge path makes the removal fail with an error other than
	// "not exist", whatever user the test runs as.
	if err := os.Mkdir(filename, 0755); err != nil {
		t.Fatalf("os.Mkdir() returned %v, want no error", err)
	}
	if err := os.WriteFile(path.Join(filename, "keeps-the-removal-failing"), []byte("x"), 0644); err != nil {
		t.Fatalf("os.WriteFile() returned %v, want no error", err)
	}

	err := recordZStreamUpgradePair(nil)
	if err == nil {
		t.Fatal("recordZStreamUpgradePair(nil) returned no error, want the removal failure")
	}
	// Provisioning has to stop on it, so the error names the edge and keeps the cause.
	if !strings.Contains(err.Error(), filename) {
		t.Errorf("error %q does not name %q", err, filename)
	}
	var removal *fs.PathError
	if !errors.As(err, &removal) || removal.Path != filename {
		t.Errorf("error %q does not wrap the removal of %q", err, filename)
	}
}
