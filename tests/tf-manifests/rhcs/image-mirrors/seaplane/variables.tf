# Copyright Red Hat
# SPDX-License-Identifier: Apache-2.0

variable "seaplane_url" {
  type        = string
  description = "Seaplane Platform API URL (https://<id>.execute-api.<region>.amazonaws.com/prod)"
}

variable "aws_region" {
  type        = string
  description = "AWS region of the Seaplane environment"
}

variable "cluster_name" {
  type        = string
  description = "Name of the Ready Seaplane cluster that owns the image mirror"
}

variable "id" {
  type        = string
  description = "Customer-provided identifier for the image mirror (lowercase alphanumeric or '-', max 63 characters)"
}

variable "type" {
  type        = string
  description = "Image mirror type (only 'digest' is supported)"
  default     = "digest"
}

variable "source_registry" {
  type        = string
  description = "Canonical registry repository that is mirrored"
}

variable "mirrors" {
  type        = list(string)
  description = "Registry repositories that serve the source"
}
