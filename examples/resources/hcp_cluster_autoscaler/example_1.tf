resource "rhcs_hcp_cluster_autoscaler" "cluster_autoscaler" {
  cluster                 = "cluster-id-123"
  max_pod_grace_period    = 600
  pod_priority_threshold  = -10
  max_node_provision_time = "15m"

  balancing_ignored_labels  = ["topology.ebs.csi.aws.com/zone"]
  expanders                 = ["Priority", "LeastWaste"]
  max_free_difference_ratio = "0.1"
  kube_client_qps           = 50
  kube_client_burst         = 100

  resource_limits = {
    max_nodes_total = 5
  }

  scale_down = {
    enabled               = true
    unneeded_time         = "10m"
    utilization_threshold = "0.5"
    delay_after_add       = "10m"
    delay_after_delete    = "5m"
    delay_after_failure   = "10m"
  }
}
