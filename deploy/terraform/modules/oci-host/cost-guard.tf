# A shape outside Always Free needs an end date. From that day on, OCI's own
# Resource Scheduler stops the instance every morning: it does not depend on
# anybody's computer, and an instance started again by mistake is stopped again.
# It goes through the API because a shutdown from inside the OS keeps billing.
locals {
  always_free = (
    var.shape == "VM.Standard.E2.1.Micro" ||
    (var.shape == "VM.Standard.A1.Flex" && var.ocpus <= 2 && var.memory_gb <= 12)
  )
  cost_guard = !local.always_free && var.paid_until != ""
}

resource "oci_resource_scheduler_schedule" "stop_paid" {
  count              = local.cost_guard ? 1 : 0
  compartment_id     = var.compartment_ocid
  display_name       = "${var.name}-stop-paid"
  description        = "Stops the paid instance every day from ${var.paid_until}"
  action             = "STOP_RESOURCE"
  recurrence_type    = "CRON"
  recurrence_details = "0 5 * * *" # UTC
  time_starts        = "${var.paid_until}T00:00:00Z"
  freeform_tags      = local.tags

  resources {
    id = oci_core_instance.this.id
  }
}

# The schedule acts as itself: without this policy it runs and is refused.
resource "oci_identity_policy" "stop_paid" {
  count          = local.cost_guard ? 1 : 0
  compartment_id = var.tenancy_ocid
  name           = "${var.name}-stop-paid"
  description    = "Lets the ${var.name}-stop-paid schedule stop instances"
  freeform_tags  = local.tags
  statements = [
    "Allow any-user to manage instance in ${var.compartment_ocid == var.tenancy_ocid ? "tenancy" : "compartment id ${var.compartment_ocid}"} where all {request.principal.type='resourceschedule', request.principal.id='${oci_resource_scheduler_schedule.stop_paid[0].id}'}",
  ]
}
