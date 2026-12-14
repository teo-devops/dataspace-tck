output "public_ip" {
  value = module.host.public_ip
}

output "dns_record" {
  description = "The record to create at your DNS provider."
  value       = "${var.domain}. A ${module.host.public_ip}"
}

# Read by `make inventory` (deploy/Makefile) into ansible/inventory/hosts.yml.
output "ansible_inventory" {
  value = yamlencode({
    all = {
      hosts = {
        tck = {
          ansible_host  = module.host.public_ip
          ansible_user  = module.host.ssh_user
          host_provider = module.host.provider
          tck_domain    = var.domain
        }
      }
    }
  })
}
