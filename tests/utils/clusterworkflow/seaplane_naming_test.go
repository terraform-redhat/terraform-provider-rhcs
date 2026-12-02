// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func seaplaneDerivedNamePattern(limit int) *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`^[a-z0-9-]{1,%d}-[0-9a-f]{5}$`, limit-seaplaneClusterHashDigits-1))
}

func TestDeriveSeaplaneClusterName(t *testing.T) {
	tests := []struct {
		name              string
		workspace         string
		base              string
		hasDNSReservation bool
		want              string
		wantDeriv         bool
	}{
		{name: "primary", workspace: "sp-basic", base: "sp-basic", want: "sp-basic"},
		{name: "primary seaplane workspace", workspace: "sp-basic-seaplane", base: "sp-basic", want: "sp-basic"},
		{name: "short secondary", workspace: "sp-optional-conf", base: "sp-optional-conf", want: "sp-optional-conf"},
		{name: "18 chars unchanged", workspace: "sp-optional-conf-s", base: "sp-optional-conf", want: "sp-optional-conf-s"},
		{name: "suffix -vpc stripped", workspace: "sp-optional-conf-s-vpc", base: "sp-optional-conf", want: "sp-optional-conf-s"},
		{name: "suffix -oidc stripped", workspace: "sp-optional-conf-s-oidc", base: "sp-optional-conf", want: "sp-optional-conf-s"},
		{name: "suffix -iam stripped", workspace: "sp-optional-conf-s-iam", base: "sp-optional-conf", want: "sp-optional-conf-s"},
		{name: "suffix -proxy stripped", workspace: "sp-optional-conf-s-proxy", base: "sp-optional-conf", want: "sp-optional-conf-s"},
		{
			name:      "19 chars hashed",
			workspace: "sp-optional-conf-sx",
			base:      "sp-optional-conf",
			want:      "sp-optional-89f1b",
			wantDeriv: true,
		},
		{
			name:      "long secondary hashed",
			workspace: "sp-optional-conf-very-long-workspace",
			base:      "sp-optional-conf",
			want:      "sp-optional-e76ef",
			wantDeriv: true,
		},
		// A supplied DNS reservation lets the internal HostedCluster name be
		// UID-derived, so the customer-facing name only has to be a DNS-1123
		// label; the 18-character no-reservation budget must not truncate it.
		{
			name:              "reservation keeps 19 chars",
			workspace:         "sp-optional-conf-sx",
			base:              "sp-optional-conf",
			hasDNSReservation: true,
			want:              "sp-optional-conf-sx",
		},
		{
			name:              "reservation keeps 63 chars",
			workspace:         strings.Repeat("a", 63),
			base:              "sp-optional-conf",
			hasDNSReservation: true,
			want:              strings.Repeat("a", 63),
		},
		{
			name:              "reservation hashes 64 chars",
			workspace:         strings.Repeat("b", 64),
			base:              "sp-optional-conf",
			hasDNSReservation: true,
			wantDeriv:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, derived := deriveSeaplaneClusterName(tt.workspace, tt.base, tt.hasDNSReservation)
			if derived != tt.wantDeriv {
				t.Fatalf("derived = %t, want %t (name %q)", derived, tt.wantDeriv, got)
			}
			if tt.want != "" && got != tt.want {
				t.Fatalf("name = %q, want %q", got, tt.want)
			}
			limit := seaplaneClusterNameLimit(tt.hasDNSReservation)
			if len(got) > limit {
				t.Fatalf("name %q is %d chars, max %d", got, len(got), limit)
			}
			if tt.wantDeriv && !seaplaneDerivedNamePattern(limit).MatchString(got) {
				t.Fatalf("derived name %q does not match %s", got, seaplaneDerivedNamePattern(limit))
			}
		})
	}
}

func TestDeriveSeaplaneClusterNameIsDeterministicAndWide(t *testing.T) {
	workspace := "sp-optional-conf-very-long-workspace"
	first, _ := deriveSeaplaneClusterName(workspace, "sp-optional-conf", false)
	second, _ := deriveSeaplaneClusterName(workspace, "sp-optional-conf", false)
	if first != second {
		t.Fatalf("derivation is not deterministic: %q != %q", first, second)
	}

	suffix := first[len(first)-seaplaneClusterHashDigits:]
	if len(suffix) != 5 {
		t.Fatalf("hash suffix %q is not 5 hex digits", suffix)
	}
	for _, c := range suffix {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			t.Fatalf("hash suffix %q is not hexadecimal", suffix)
		}
	}
}

func TestDeriveSeaplaneClusterNameSeparatesDifferentWorkspaces(t *testing.T) {
	first, _ := deriveSeaplaneClusterName("sp-optional-conf-very-long-workspace-a", "sp-optional-conf", false)
	second, _ := deriveSeaplaneClusterName("sp-optional-conf-very-long-workspace-b", "sp-optional-conf", false)
	if first == second {
		t.Fatalf("different workspaces produced the same cluster name %q", first)
	}
}

// The destroyer and creator both call deriveSeaplaneClusterName. Keep this
// explicit so a future change to one path cannot silently diverge from the
// other and break create/destroy name parity.
func TestDeriveSeaplaneClusterNameCreateDestroyParity(t *testing.T) {
	for _, hasDNSReservation := range []bool{false, true} {
		for _, workspace := range []string{
			"sp-optional-conf-s",
			"sp-optional-conf-s-vpc",
			"sp-optional-conf-very-long-workspace",
		} {
			creatorName, _ := deriveSeaplaneClusterName(workspace, "sp-optional-conf", hasDNSReservation)
			destroyerName, _ := deriveSeaplaneClusterName(workspace, "sp-optional-conf", hasDNSReservation)
			if creatorName != destroyerName {
				t.Fatalf("creator name %q != destroyer name %q for workspace %q (reservation %t)",
					creatorName, destroyerName, workspace, hasDNSReservation)
			}
		}
	}
}
