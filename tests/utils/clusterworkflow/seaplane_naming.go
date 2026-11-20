// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package clusterworkflow

import (
	"fmt"
	"hash/crc32"
	"strings"

	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/exec"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/helper"
	"github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/log"
)

const (
	seaplaneClusterNameMaxLength = 18
	seaplaneClusterHashDigits    = 5
)

var seaplaneWorkspaceSuffixes = []string{"-vpc", "-oidc", "-iam", "-proxy"}

// deriveSeaplaneClusterName maps a secondary Terraform workspace to the
// account-scoped Seaplane cluster name. The suffix is five hex digits (20
// bits) instead of the old three decimal digits (10 bits): the old space had
// only 1,000 values, so collisions were plausible. The prefix is shortened so
// the result still fits the existing 18-character cluster-name convention.
func deriveSeaplaneClusterName(workspace, clusterName string) (string, bool) {
	if workspace == "" || workspace == clusterName || workspace == clusterName+"-seaplane" {
		return clusterName, false
	}
	effectiveName := workspace
	for _, suffix := range seaplaneWorkspaceSuffixes {
		if strings.HasSuffix(effectiveName, suffix) {
			effectiveName = strings.TrimSuffix(effectiveName, suffix)
			break
		}
	}
	if len(effectiveName) <= seaplaneClusterNameMaxLength {
		return effectiveName, false
	}

	prefixLength := seaplaneClusterNameMaxLength - seaplaneClusterHashDigits - 1
	prefix := helper.TruncateString(effectiveName, prefixLength)
	hashSuffix := fmt.Sprintf("%05x", crc32.ChecksumIEEE([]byte(effectiveName))&0xfffff)
	return prefix + "-" + hashSuffix, true
}

// resolveSeaplaneClusterNameFromState preserves names already recorded in
// Terraform state. This keeps create and destroy paths aligned when a
// workspace was provisioned with an older naming scheme.
func resolveSeaplaneClusterNameFromState(
	workspace, clusterName, operatorRolesPrefix string,
) (string, string) {
	tmpOidcService, err := exec.NewSeaplaneOidcConfigService(workspace + "-oidc")
	if err == nil {
		if existingOidcOut, outErr := tmpOidcService.Output(); outErr == nil &&
			existingOidcOut != nil && existingOidcOut.Name != "" {
			if trimmed := strings.TrimSuffix(existingOidcOut.Name, ".oidc"); trimmed != "" && trimmed != clusterName {
				log.Logger.Infof(
					"Workspace %q has existing OIDC %q in TF state, reusing cluster name %q instead of computed %q",
					workspace,
					existingOidcOut.Name,
					trimmed,
					clusterName,
				)
				clusterName = trimmed
				operatorRolesPrefix = trimmed
			}
		}
	}

	tmpClusterService, err := exec.NewSeaplaneClusterService(workspace)
	if err == nil {
		if existingClusterOut, outErr := tmpClusterService.Output(); outErr == nil &&
			existingClusterOut != nil && existingClusterOut.ClusterName != "" {
			if existingClusterOut.ClusterName != clusterName {
				log.Logger.Infof(
					"Workspace %q has existing cluster %q in TF state, reusing instead of computed %q",
					workspace,
					existingClusterOut.ClusterName,
					clusterName,
				)
				clusterName = existingClusterOut.ClusterName
				operatorRolesPrefix = existingClusterOut.ClusterName
			}
		}
	}
	return clusterName, operatorRolesPrefix
}
