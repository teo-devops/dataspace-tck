# One-time stack: the Object Storage bucket that holds the state of the other
# stacks. Its own state is local (terraform.tfstate here, gitignored): it holds
# nothing secret and the bucket can be imported again if it is lost:
#   terraform import oci_objectstorage_bucket.state <namespace>/<bucket>
terraform {
  required_version = ">= 1.12"
  required_providers {
    oci = { source = "oracle/oci", version = "~> 9.16" }
  }
}

variable "region" { type = string }
variable "compartment_ocid" { type = string }
variable "config_file_profile" {
  type    = string
  default = "DEFAULT"
}
variable "auth" {
  type    = string
  default = "ApiKey" # SecurityToken for a profile made by `oci session authenticate`
}
variable "bucket" {
  type    = string
  default = "tck-tfstate"
}

provider "oci" {
  region              = var.region
  config_file_profile = var.config_file_profile
  auth                = var.auth
}

data "oci_objectstorage_namespace" "this" {
  compartment_id = var.compartment_ocid
}

resource "oci_objectstorage_bucket" "state" {
  compartment_id = var.compartment_ocid
  namespace      = data.oci_objectstorage_namespace.this.namespace
  name           = var.bucket
  access_type    = "NoPublicAccess"
  # Every state write is a new version: a bad apply can be rolled back.
  versioning    = "Enabled"
  freeform_tags = { "managed-by" = "terraform", "app" = "dataspace-tck" }

  lifecycle {
    prevent_destroy = true
  }
}

output "backend_config" {
  description = "Paste into stacks/oci-free/backend.hcl."
  value       = <<-EOT
    bucket    = "${oci_objectstorage_bucket.state.name}"
    namespace = "${data.oci_objectstorage_namespace.this.namespace}"
    region    = "${var.region}"
    key       = "dataspace-tck/oci-free.tfstate"
  EOT
}
