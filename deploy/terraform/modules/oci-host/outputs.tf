# Host contract outputs (see variables.tf).
output "public_ip" {
  description = "Public IPv4 address: the DNS A record points here."
  value       = var.reserve_public_ip ? oci_core_public_ip.reserved[0].ip_address : oci_core_instance.this.public_ip
}

output "ssh_user" {
  description = "The image's default user, for the first Ansible run."
  value       = "ubuntu"
}

output "instance_id" {
  description = "Provider ID of the instance."
  value       = oci_core_instance.this.id
}

output "provider" {
  description = "Which module built the host; Ansible uses it for cloud-specific quirks."
  value       = "oci"
}
