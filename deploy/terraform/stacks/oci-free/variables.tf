variable "region" {
  description = "Your home region (Always Free compute only exists there), e.g. eu-madrid-1."
  type        = string
}

variable "config_file_profile" {
  description = "Profile in ~/.oci/config."
  type        = string
  default     = "DEFAULT"
}

variable "auth" {
  description = "ApiKey for a profile with an API key; SecurityToken for one made by `oci session authenticate` (1 h, refreshable)."
  type        = string
  default     = "ApiKey"
  validation {
    condition     = contains(["ApiKey", "SecurityToken"], var.auth)
    error_message = "auth must be ApiKey or SecurityToken."
  }
}

variable "tenancy_ocid" {
  type = string
}

variable "compartment_ocid" {
  description = "Defaults to the tenancy (root compartment) when empty."
  type        = string
  default     = ""
}

variable "ssh_public_key_path" {
  type    = string
  default = "~/.ssh/personal_ed25519.pub"
}

variable "admin_cidrs" {
  description = "Your IP/32 for the first Ansible run; [] afterwards (SSH over Tailscale)."
  type        = list(string)
  default     = []
}

variable "shape" {
  type    = string
  default = "VM.Standard.A1.Flex"
}

variable "memory_gb" {
  description = "Memory in GB for a Flex shape. Lower it on a paid shape such as VM.Standard.E5.Flex."
  type        = number
  default     = 6
}

variable "paid_until" {
  description = "Required for a shape outside Always Free: day (YYYY-MM-DD) from which OCI stops it."
  type        = string
  default     = ""
}

variable "availability_domain_index" {
  type    = number
  default = 0
}

variable "reserve_public_ip" {
  type    = bool
  default = false
}

variable "domain" {
  description = "Public domain of the service; only used for outputs and the inventory."
  type        = string
}
