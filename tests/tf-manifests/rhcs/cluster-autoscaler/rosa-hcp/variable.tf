# Copyright Red Hat
# SPDX-License-Identifier: Apache-2.0

variable "cluster_id" {
  type = string
}

# The autoscaler settings have no defaults so the tests can omit them and
# exercise the values the API persists.
variable "max_pod_grace_period" {
  type    = number
  default = null
}

variable "pod_priority_threshold" {
  type    = number
  default = null
}

variable "max_node_provision_time" {
  type    = string
  default = null
}

variable "resource_limits" {
  type = object({
    max_nodes_total = optional(number)
  })
  default = null
}

variable "balancing_ignored_labels" {
  type    = list(string)
  default = null
}

variable "expanders" {
  type    = list(string)
  default = null
}

variable "max_free_difference_ratio" {
  type    = string
  default = null
}

variable "kube_client_qps" {
  type    = number
  default = null
}

variable "kube_client_burst" {
  type    = number
  default = null
}

variable "scale_down" {
  type = object({
    enabled               = optional(bool)
    utilization_threshold = optional(string)
    unneeded_time         = optional(string)
    delay_after_add       = optional(string)
    delay_after_delete    = optional(string)
    delay_after_failure   = optional(string)
  })
  default = null
}

variable "reset_on_destroy" {
  type    = bool
  default = null
}
