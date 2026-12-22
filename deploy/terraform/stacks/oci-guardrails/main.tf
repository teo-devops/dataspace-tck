# What the whole tenancy is allowed to create. Separate from the host on
# purpose: destroying or moving the host must not remove the limits.
#
# Quotas refuse NEW resources; they do not stop what already runs. That is the
# job of `paid_until` (modules/oci-host/cost-guard.tf).
provider "oci" {
  region              = var.region
  config_file_profile = var.config_file_profile
  auth                = var.auth
}

resource "oci_limits_quota" "free_tier" {
  compartment_id = var.tenancy_ocid
  name           = "free-tier-guardrail"
  description    = "Only Always Free compute and storage; no load balancers, no databases"
  statements = concat(
    [
      "zero compute-core quotas in tenancy",
      "zero compute-memory quotas in tenancy",
      "set compute-core quota standard-a1-core-count to 2 in tenancy",
      "set compute-core quota standard-a1-core-regional-count to 2 in tenancy",
      "set compute-memory quota standard-a1-memory-count to 12 in tenancy",
      "set compute-memory quota standard-a1-memory-regional-count to 12 in tenancy",
      "set compute quota vm-standard-e2-1-micro-count to 2 in tenancy",
      "set compute-core quota standard-e2-micro-core-count to 2 in tenancy",
      "set block-storage quota total-storage-gb to 200 in tenancy",
      "zero load-balancer quotas in tenancy",
      "zero database quotas in tenancy",
    ],
    var.allow_paid_e5 ? [
      "set compute-core quota standard-e5-core-count to 1 in tenancy",
      "set compute-memory quota standard-e5-memory-count to 2 in tenancy",
    ] : [],
  )
}
