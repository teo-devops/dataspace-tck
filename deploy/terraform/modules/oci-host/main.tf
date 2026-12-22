# One host on OCI: a VCN with a public subnet, a firewall (security list) that
# only lets 80 and 443 in from the internet, and one Ubuntu instance.
locals {
  flex      = endswith(var.shape, ".Flex")
  subnet    = cidrsubnet(var.vcn_cidr, 8, 0)
  dns_label = substr(replace(var.name, "-", ""), 0, 15)
  tags      = merge({ "managed-by" = "terraform", "app" = "dataspace-tck" }, var.labels)
  all_ipv4  = "0.0.0.0/0"
}

data "oci_identity_availability_domains" "ads" {
  compartment_id = var.tenancy_ocid
}

data "oci_core_images" "ubuntu" {
  compartment_id           = var.compartment_ocid
  operating_system         = "Canonical Ubuntu"
  operating_system_version = var.ubuntu_version
  shape                    = var.shape
  sort_by                  = "TIMECREATED"
  sort_order               = "DESC"
  state                    = "AVAILABLE"
}

resource "oci_core_vcn" "this" {
  compartment_id = var.compartment_ocid
  display_name   = "${var.name}-vcn"
  cidr_blocks    = [var.vcn_cidr]
  dns_label      = local.dns_label
  freeform_tags  = local.tags
}

resource "oci_core_internet_gateway" "this" {
  compartment_id = var.compartment_ocid
  vcn_id         = oci_core_vcn.this.id
  display_name   = "${var.name}-igw"
  enabled        = true
  freeform_tags  = local.tags
}

resource "oci_core_route_table" "public" {
  compartment_id = var.compartment_ocid
  vcn_id         = oci_core_vcn.this.id
  display_name   = "${var.name}-public"
  freeform_tags  = local.tags

  route_rules {
    destination       = local.all_ipv4
    destination_type  = "CIDR_BLOCK"
    network_entity_id = oci_core_internet_gateway.this.id
  }
}

resource "oci_core_security_list" "public" {
  compartment_id = var.compartment_ocid
  vcn_id         = oci_core_vcn.this.id
  display_name   = "${var.name}-public"
  freeform_tags  = local.tags

  # Egress stays open: the TCK reaches the connectors under test and resolves
  # their did:web, and Tailscale connects outwards (it needs no ingress rule).
  egress_security_rules {
    description = "all outbound"
    destination = local.all_ipv4
    protocol    = "all"
  }

  dynamic "ingress_security_rules" {
    for_each = { http = 80, https = 443 }
    content {
      description = ingress_security_rules.key == "http" ? "certificate issuance and redirect to https" : "the service"
      source      = local.all_ipv4
      protocol    = "6"
      tcp_options {
        min = ingress_security_rules.value
        max = ingress_security_rules.value
      }
    }
  }

  # SSH from the internet only while admin_cidrs is not empty (setup and
  # break-glass). Day to day, SSH travels over the tailnet.
  dynamic "ingress_security_rules" {
    for_each = toset(var.admin_cidrs)
    content {
      description = "SSH for setup or break-glass"
      source      = ingress_security_rules.value
      protocol    = "6"
      tcp_options {
        min = 22
        max = 22
      }
    }
  }

  # Path MTU discovery from anywhere, and ICMP unreachable inside the VCN: the
  # same ICMP rules the OCI VCN wizard creates.
  ingress_security_rules {
    description = "path MTU discovery"
    source      = local.all_ipv4
    protocol    = "1"
    icmp_options {
      type = 3
      code = 4
    }
  }
  ingress_security_rules {
    description = "ICMP unreachable inside the VCN"
    source      = var.vcn_cidr
    protocol    = "1"
    icmp_options {
      type = 3
    }
  }
}

resource "oci_core_subnet" "public" {
  compartment_id    = var.compartment_ocid
  vcn_id            = oci_core_vcn.this.id
  display_name      = "${var.name}-public"
  cidr_block        = local.subnet
  dns_label         = "public"
  route_table_id    = oci_core_route_table.public.id
  security_list_ids = [oci_core_security_list.public.id]
  freeform_tags     = local.tags
}

resource "oci_core_instance" "this" {
  compartment_id      = var.compartment_ocid
  availability_domain = data.oci_identity_availability_domains.ads.availability_domains[var.availability_domain_index].name
  display_name        = var.name
  shape               = var.shape
  freeform_tags       = local.tags

  dynamic "shape_config" {
    for_each = local.flex ? [1] : []
    content {
      ocpus         = var.ocpus
      memory_in_gbs = var.memory_gb
    }
  }

  source_details {
    source_type             = "image"
    source_id               = data.oci_core_images.ubuntu.images[0].id
    boot_volume_size_in_gbs = var.boot_volume_gb
  }

  create_vnic_details {
    subnet_id      = oci_core_subnet.public.id
    hostname_label = local.dns_label
    # With a reserved IP the VNIC starts without one, and oci_core_public_ip
    # attaches it below.
    assign_public_ip = !var.reserve_public_ip
  }

  metadata = {
    ssh_authorized_keys = var.ssh_public_key
    user_data           = base64encode(var.user_data)
  }

  preserve_boot_volume = false

  lifecycle {
    # A newer image or an edited cloud-init must not rebuild a running host:
    # rebuilding is a decision (terraform apply -replace), not a side effect.
    ignore_changes = [source_details[0].source_id, metadata["user_data"]]

    precondition {
      condition     = local.always_free || var.paid_until != ""
      error_message = "${var.shape} (${var.ocpus} OCPU, ${var.memory_gb} GB) is not Always Free: set paid_until, the day it must stop."
    }
    precondition {
      condition     = length(data.oci_core_images.ubuntu.images) > 0
      error_message = "No Canonical Ubuntu ${var.ubuntu_version} image for shape ${var.shape} in this region."
    }
    precondition {
      condition     = var.availability_domain_index < length(data.oci_identity_availability_domains.ads.availability_domains)
      error_message = "availability_domain_index is larger than the number of availability domains in this region."
    }
  }
}

# Reserved public IP (optional): survives an instance rebuild, so DNS stays.
data "oci_core_vnic_attachments" "this" {
  count          = var.reserve_public_ip ? 1 : 0
  compartment_id = var.compartment_ocid
  instance_id    = oci_core_instance.this.id
}

data "oci_core_private_ips" "this" {
  count   = var.reserve_public_ip ? 1 : 0
  vnic_id = data.oci_core_vnic_attachments.this[0].vnic_attachments[0].vnic_id
}

resource "oci_core_public_ip" "reserved" {
  count          = var.reserve_public_ip ? 1 : 0
  compartment_id = var.compartment_ocid
  display_name   = "${var.name}-ip"
  lifetime       = "RESERVED"
  private_ip_id  = data.oci_core_private_ips.this[0].private_ips[0].id
  freeform_tags  = local.tags
  # To keep the address across a full `destroy`, move it out of the stack first:
  # terraform state rm 'module.host.oci_core_public_ip.reserved[0]'
}
