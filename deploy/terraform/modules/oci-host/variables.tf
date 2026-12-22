# ---------------------------------------------------------------------------
# Host contract: every module in terraform/modules/ takes these inputs and
# gives the outputs in outputs.tf, so a stack can change cloud without
# touching Ansible. See deploy/README.md, "Adding a provider".
# ---------------------------------------------------------------------------
variable "name" {
  description = "Host name, also the prefix of every resource."
  type        = string
  default     = "tck"
  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,14}$", var.name))
    error_message = "name: lowercase letters, digits and dashes, 2-15 characters, starting with a letter."
  }
}

variable "ssh_public_key" {
  description = "OpenSSH public key allowed to log in as the image's default user."
  type        = string
  validation {
    condition     = can(regex("^(ssh-ed25519|ecdsa-sha2-nistp[0-9]+|ssh-rsa) ", var.ssh_public_key))
    error_message = "ssh_public_key must be an OpenSSH public key (the .pub file's contents)."
  }
}

variable "admin_cidrs" {
  description = "Sources allowed to reach SSH (22) from the internet. Your IP/32 during setup; [] once Tailscale works."
  type        = list(string)
  default     = []
  validation {
    condition     = alltrue([for c in var.admin_cidrs : can(cidrhost(c, 0)) && c != "0.0.0.0/0"])
    error_message = "admin_cidrs: valid CIDRs only, and never 0.0.0.0/0."
  }
}

variable "user_data" {
  description = "cloud-init document for the first boot (terraform/cloud-init/host.yaml)."
  type        = string
}

variable "labels" {
  description = "Tags/labels added to every resource."
  type        = map(string)
  default     = {}
}

# ---------------------------------------------------------------------------
# OCI-specific inputs
# ---------------------------------------------------------------------------
variable "tenancy_ocid" {
  description = "Tenancy OCID (to list availability domains)."
  type        = string
}

variable "compartment_ocid" {
  description = "Compartment for every resource. The tenancy OCID uses the root compartment."
  type        = string
}

variable "shape" {
  description = "VM.Standard.A1.Flex (Ampere, Always Free) or VM.Standard.E2.1.Micro when A1 has no capacity."
  type        = string
  default     = "VM.Standard.A1.Flex"
}

variable "ocpus" {
  description = "OCPUs for a Flex shape. Ignored by fixed shapes."
  type        = number
  default     = 1
}

variable "memory_gb" {
  description = "Memory in GB for a Flex shape. Ignored by fixed shapes."
  type        = number
  default     = 6
}

variable "paid_until" {
  description = "Required for a shape outside Always Free: day (YYYY-MM-DD, 05:00 UTC) from which OCI stops the instance. Ignored by free shapes."
  type        = string
  default     = ""
  validation {
    condition     = var.paid_until == "" || (can(regex("^\\d{4}-\\d{2}-\\d{2}$", var.paid_until)) && can(timeadd("${var.paid_until}T00:00:00Z", "0h")))
    error_message = "paid_until must be a date such as 2027-01-05."
  }
}

variable "availability_domain_index" {
  description = "Which availability domain (0-based). Change it when one reports 'Out of host capacity'."
  type        = number
  default     = 0
}

variable "ubuntu_version" {
  description = "Canonical Ubuntu release for the image lookup."
  type        = string
  default     = "24.04"
}

variable "boot_volume_gb" {
  description = "Boot volume size in GB (OCI's minimum is 47)."
  type        = number
  default     = 50
}

variable "vcn_cidr" {
  description = "Address space of the VCN; the public subnet takes the first /24."
  type        = string
  default     = "10.42.0.0/16"
}

variable "reserve_public_ip" {
  description = "Attach a RESERVED public IP that survives rebuilds, so DNS never changes. Check its cost in your tenancy first."
  type        = bool
  default     = false
}
