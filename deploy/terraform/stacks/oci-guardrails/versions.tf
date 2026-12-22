terraform {
  required_version = ">= 1.12"
  required_providers {
    oci = { source = "oracle/oci", version = "~> 9.16" }
  }
  # Same bucket as the host, another key (Makefile, `init`).
  backend "oci" {}
}
