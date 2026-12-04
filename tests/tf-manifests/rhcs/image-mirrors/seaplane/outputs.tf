# Copyright Red Hat
# SPDX-License-Identifier: Apache-2.0

output "id" {
  value = rhcs_image_mirror_seaplane.image_mirror.id
}

output "cluster_name" {
  value = rhcs_image_mirror_seaplane.image_mirror.cluster_name
}

output "type" {
  value = rhcs_image_mirror_seaplane.image_mirror.type
}

output "source" {
  value = rhcs_image_mirror_seaplane.image_mirror.source
}

output "mirrors" {
  value = rhcs_image_mirror_seaplane.image_mirror.mirrors
}

output "creation_timestamp" {
  value = rhcs_image_mirror_seaplane.image_mirror.creation_timestamp
}

output "last_update_timestamp" {
  value = rhcs_image_mirror_seaplane.image_mirror.last_update_timestamp
}
