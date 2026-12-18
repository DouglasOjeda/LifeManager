variable "name" {
  description = "Prefix for Name tags and security group names."
  type        = string
  default     = "lifemanager"
}

variable "vpc_cidr" {
  description = "IP range for the VPC. Must be a /16: subnets are carved out of it as /24s."
  type        = string
  default     = "10.20.0.0/16"

  validation {
    condition     = can(cidrhost(var.vpc_cidr, 0)) && endswith(var.vpc_cidr, "/16")
    error_message = "vpc_cidr must be a valid /16 CIDR block, for example 10.20.0.0/16."
  }
}
