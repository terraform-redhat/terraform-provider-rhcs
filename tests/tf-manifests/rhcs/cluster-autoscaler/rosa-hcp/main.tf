# Copyright Red Hat
# SPDX-License-Identifier: Apache-2.0

terraform {
  required_providers {
    rhcs = {
      version = ">= 1.1.0"
      source  = "terraform.local/local/rhcs"
    }
  }
}

provider "rhcs" {
}

resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
  cluster                   = var.cluster_id
  max_pod_grace_period      = var.max_pod_grace_period
  pod_priority_threshold    = var.pod_priority_threshold
  max_node_provision_time   = var.max_node_provision_time
  resource_limits           = var.resource_limits
  balancing_ignored_labels  = var.balancing_ignored_labels
  expanders                 = var.expanders
  max_free_difference_ratio = var.max_free_difference_ratio
  kube_client_qps           = var.kube_client_qps
  kube_client_burst         = var.kube_client_burst
  scale_down                = var.scale_down
  reset_on_destroy          = var.reset_on_destroy
}
