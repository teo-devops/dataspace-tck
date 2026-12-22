variable "region" {
  type = string
}

variable "tenancy_ocid" {
  type = string
}

variable "config_file_profile" {
  type    = string
  default = "DEFAULT"
}

variable "auth" {
  type    = string
  default = "ApiKey"
}

variable "allow_paid_e5" {
  description = "Lets ONE E5 instance (1 OCPU, 2 GB) be created or started. Only while a trial credit pays for it."
  type        = bool
  default     = false
}
