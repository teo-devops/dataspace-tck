# The dataspace-tck host on OCI Always Free. Another cloud = another stack that
# calls another module with the same contract; Ansible does not change.
provider "oci" {
  region              = var.region
  config_file_profile = var.config_file_profile
  auth                = var.auth
}

locals {
  compartment = var.compartment_ocid != "" ? var.compartment_ocid : var.tenancy_ocid
}

module "host" {
  source = "../../modules/oci-host"

  name                      = "tck"
  ssh_public_key            = trimspace(file(pathexpand(var.ssh_public_key_path)))
  admin_cidrs               = var.admin_cidrs
  user_data                 = file("${path.module}/../../cloud-init/host.yaml")
  tenancy_ocid              = var.tenancy_ocid
  compartment_ocid          = local.compartment
  shape                     = var.shape
  ocpus                     = 1
  memory_gb                 = var.memory_gb
  paid_until                = var.paid_until
  availability_domain_index = var.availability_domain_index
  reserve_public_ip         = var.reserve_public_ip
}
