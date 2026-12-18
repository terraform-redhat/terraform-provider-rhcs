# Copyright Red Hat
# SPDX-License-Identifier: Apache-2.0

variable "allowed_registries" {
  type        = list(string)
  description = "Registries permitted for image pulls"
  default     = null
}

variable "blocked_registries" {
  type        = list(string)
  description = "Registries blocked for image pulls"
  default     = null
}

variable "insecure_registries" {
  type        = list(string)
  description = "Registries accessed over HTTP or with unverified TLS certificates"
  default     = null
}

variable "allowed_registries_for_import" {
  type        = string
  description = "JSON-encoded array of registry import locations with domainName and optional insecure"
  default     = null
}

variable "registry_additional_trusted_ca" {
  type        = map(string)
  description = "Registry hostname to PEM-encoded CA certificate map"
  default     = null
}

variable "seaplane_url" {
  type        = string
  description = "Seaplane Platform API base URL"
}

variable "aws_region" {
  type        = string
  description = "AWS region"
}

variable "cluster_name" {
  type        = string
  description = "Human-readable cluster name"
}

variable "release_image" {
  type        = string
  description = "HostedCluster release image pullspec (not an OpenShift version label)"
}

variable "operator_roles_prefix" {
  type        = string
  description = "Prefix for the seven operator IAM roles"
}

variable "dns_reservation_id" {
  type        = string
  description = "UID of the DNS reservation that provides the cluster base domain"
  default     = null
}

variable "base_domain_prefix" {
  type        = string
  description = "Optional subdomain prefix; an explicitly empty string omits the prefix"
  default     = null
}

variable "subnet_id" {
  type        = string
  description = "Worker-node subnet ID"
}

variable "vpc_id" {
  type        = string
  description = "VPC ID containing the worker subnet"
}

variable "availability_zone" {
  type        = string
  description = "Availability zone of the worker subnet"
}

variable "expiration_timestamp" {
  type        = string
  description = "Optional RFC3339 expiration timestamp for automatic cluster deletion"
  default     = null
}

variable "tags" {
  type        = map(string)
  description = "Optional customer AWS tags applied to the AWS resources created for the cluster"
  default     = null
}

variable "enabled_capabilities" {
  type        = string
  description = "JSON-encoded list of cluster capabilities explicitly enabled at install time (e.g. jsonencode([\"ImageRegistry\"])). Immutable after creation"
  default     = null
}

variable "disabled_capabilities" {
  type        = string
  description = "JSON-encoded list of cluster capabilities explicitly disabled at install time (e.g. jsonencode([\"ImageRegistry\"])). Immutable after creation"
  default     = null
}

variable "oidc_config_id" {
  type        = string
  description = "Optional OIDC config ID (e.g., from OidcConfig resource)"
  default     = ""
}

variable "scheduler_profile" {
  type        = string
  description = "Optional scheduler profile for the hosted cluster"
  default     = null
}

variable "http_proxy" {
  type        = string
  description = "Optional HTTP proxy URL"
  default     = null
}

variable "https_proxy" {
  type        = string
  description = "Optional HTTPS proxy URL"
  default     = null
}

variable "no_proxy" {
  type        = string
  description = "Optional comma-separated list of hosts excluded from proxying"
  default     = null
}

variable "autoscaler_max_node_provision_time" {
  type    = string
  default = null
}

variable "autoscaler_max_nodes_total" {
  type    = number
  default = null
}

variable "autoscaler_max_pod_grace_period" {
  type    = number
  default = null
}

variable "autoscaler_pod_priority_threshold" {
  type    = number
  default = null
}

variable "component_routes" {
  type    = string
  default = null
}

variable "machine_cidr" {
  type        = string
  description = "IP address pool for machines (e.g. 10.0.0.0/16). Must contain the VPC CIDR when using byovpc"
  default     = null
}

variable "pod_cidr" {
  type        = string
  description = "IP address pool for pods (e.g. 10.128.0.0/14)"
  default     = null
}

variable "service_cidr" {
  type        = string
  description = "IP address pool for services (e.g. 172.31.0.0/16)"
  default     = null
}

variable "host_prefix" {
  type        = number
  description = "Prefix size allocated to each node from the pod CIDR. If unset the platform default (23) applies. Requires pod_cidr"
  default     = null
}

variable "api_allowed_cidr_blocks" {
  type        = string
  description = "JSON-encoded allow list of CIDR blocks that can access the API server (e.g. jsonencode([\"0.0.0.0/0\"]))"
  default     = null
}

variable "additional_allowed_principals" {
  type        = list(string)
  description = "Optional principal ARNs allowed to connect to the hosted control plane VPC Endpoint Service"
  default     = null
}

variable "properties" {
  type        = map(string)
  description = "Optional customer metadata passed to the Platform API as spec.properties. The well-known zero_egress = \"true\" entry opts the cluster into a zero-egress VPC (requires platform-configured image mirrors in the region) and is immutable after creation"
  default     = null
}
