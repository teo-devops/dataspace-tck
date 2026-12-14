terraform {
  required_version = ">= 1.12"
  required_providers {
    oci = { source = "oracle/oci", version = "~> 9.16" }
  }
  # State in OCI Object Storage, with locking. The values live in backend.hcl
  # (gitignored; written by stacks/oci-state): terraform init -backend-config=backend.hcl
  backend "oci" {}
}
