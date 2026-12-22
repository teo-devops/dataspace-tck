# terraform test, with a mocked OCI provider: no account and no cloud calls.
# Checks the firewall and the host contract, which are what must never regress.
mock_provider "oci" {
  mock_data "oci_identity_availability_domains" {
    defaults = {
      availability_domains = [{ name = "AD-1", id = "ad1", compartment_id = "c" }, { name = "AD-2", id = "ad2", compartment_id = "c" }]
    }
  }
  mock_data "oci_core_images" {
    defaults = { images = [{ id = "ocid1.image.oc1..ubuntu" }] }
  }
  mock_resource "oci_core_instance" {
    defaults = { public_ip = "198.51.100.10" }
  }
}

variables {
  name             = "tck"
  ssh_public_key   = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleKeyOnlyForTests test"
  user_data        = "#cloud-config\n"
  tenancy_ocid     = "ocid1.tenancy.oc1..test"
  compartment_ocid = "ocid1.tenancy.oc1..test"
}

run "default_opens_only_80_and_443" {
  command = plan

  assert {
    condition     = join(",", sort([for r in oci_core_security_list.public.ingress_security_rules : tostring(r.tcp_options[0].min) if length(r.tcp_options) > 0])) == "443,80"
    error_message = "With admin_cidrs = [], only 80 and 443 may be open to TCP."
  }
  assert {
    condition     = alltrue([for r in oci_core_security_list.public.ingress_security_rules : !(length(r.tcp_options) > 0 && tostring(r.tcp_options[0].min) == "22")])
    error_message = "Port 22 must be closed when admin_cidrs is empty."
  }
}

run "admin_cidr_opens_22_only_to_it" {
  command = plan
  variables {
    admin_cidrs = ["203.0.113.7/32"]
  }

  assert {
    condition     = join(",", [for r in oci_core_security_list.public.ingress_security_rules : r.source if length(r.tcp_options) > 0 && tostring(r.tcp_options[0].min) == "22"]) == "203.0.113.7/32"
    error_message = "Port 22 must be open to exactly the admin CIDR."
  }
}

run "refuses_ssh_from_the_whole_internet" {
  command = plan
  variables {
    admin_cidrs = ["0.0.0.0/0"]
  }
  expect_failures = [var.admin_cidrs]
}

run "refuses_a_private_key_as_public_key" {
  command = plan
  variables {
    ssh_public_key = "-----BEGIN OPENSSH PRIVATE KEY-----"
  }
  expect_failures = [var.ssh_public_key]
}

run "flex_shape_gets_ocpus_and_memory" {
  command = plan

  assert {
    condition     = oci_core_instance.this.shape_config[0].ocpus == 1 && oci_core_instance.this.shape_config[0].memory_in_gbs == 6
    error_message = "A1.Flex needs shape_config with 1 OCPU and 6 GB by default."
  }
}

run "fixed_shape_has_no_shape_config" {
  command = plan
  variables {
    shape = "VM.Standard.E2.1.Micro"
  }

  assert {
    condition     = length(oci_core_instance.this.shape_config) == 0
    error_message = "A fixed shape must not send shape_config."
  }
}

run "ephemeral_ip_by_default" {
  command = apply

  assert {
    condition     = oci_core_instance.this.create_vnic_details[0].assign_public_ip == "true" && length(oci_core_public_ip.reserved) == 0
    error_message = "Without reserve_public_ip the VNIC gets an ephemeral IP and no reserved one is created."
  }
  assert {
    condition     = output.public_ip == "198.51.100.10" && output.ssh_user == "ubuntu" && output.provider == "oci"
    error_message = "The host contract outputs are wrong."
  }
}

run "reserved_ip_replaces_the_ephemeral_one" {
  command = plan
  variables {
    reserve_public_ip = true
  }

  assert {
    condition     = oci_core_instance.this.create_vnic_details[0].assign_public_ip == "false" && oci_core_public_ip.reserved[0].lifetime == "RESERVED"
    error_message = "With reserve_public_ip the VNIC starts without an IP and a RESERVED one is attached."
  }
}

run "out_of_range_availability_domain_is_caught" {
  command = plan
  variables {
    availability_domain_index = 5
  }
  expect_failures = [oci_core_instance.this]
}

run "a_paid_shape_needs_an_end_date" {
  command = plan
  variables {
    shape = "VM.Standard.E5.Flex"
  }
  expect_failures = [oci_core_instance.this]
}

run "a1_beyond_the_free_allowance_needs_an_end_date" {
  command = plan
  variables {
    shape = "VM.Standard.A1.Flex"
    ocpus = 4
  }
  expect_failures = [oci_core_instance.this]
}

run "a_paid_shape_is_stopped_by_oci_every_day_from_its_date" {
  command = apply
  variables {
    shape      = "VM.Standard.E5.Flex"
    paid_until = "2027-01-05"
  }
  assert {
    condition = (
      oci_resource_scheduler_schedule.stop_paid[0].action == "STOP_RESOURCE" &&
      oci_resource_scheduler_schedule.stop_paid[0].time_starts == "2027-01-05T00:00:00Z" &&
      oci_resource_scheduler_schedule.stop_paid[0].resources[0].id == oci_core_instance.this.id
    )
    error_message = "The schedule must stop this instance from paid_until on."
  }
  assert {
    condition     = strcontains(oci_identity_policy.stop_paid[0].statements[0], oci_resource_scheduler_schedule.stop_paid[0].id)
    error_message = "Only this schedule may get the permission."
  }
}

run "a_free_shape_has_no_schedule" {
  command = plan
  assert {
    condition     = length(oci_resource_scheduler_schedule.stop_paid) == 0 && length(oci_identity_policy.stop_paid) == 0
    error_message = "Always Free instances must not be stopped."
  }
}

run "refuses_a_bad_date" {
  command = plan
  variables {
    paid_until = "05/01/2027"
  }
  expect_failures = [var.paid_until]
}
