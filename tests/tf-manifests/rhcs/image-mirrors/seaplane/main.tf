# Copyright Red Hat
# SPDX-License-Identifier: Apache-2.0

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 4.20.0"
    }
    rhcs = {
      version = ">= 1.7.0"
      source  = "terraform.local/local/rhcs"
    }
  }
}

provider "aws" {
  region = var.aws_region
}

data "aws_caller_identity" "current" {}

provider "rhcs" {
  seaplane_url   = var.seaplane_url
  aws_account_id = data.aws_caller_identity.current.account_id
  aws_caller_arn = data.aws_caller_identity.current.arn
  aws_region     = var.aws_region
}

resource "rhcs_image_mirror_seaplane" "image_mirror" {
  cluster_name = var.cluster_name
  id           = var.id
  type         = var.type
  source       = var.source_registry
  mirrors      = var.mirrors
}
