variable "name" {
  description = "Identifier for the instance and prefix for the subnet and parameter group names."
  type        = string
  default     = "lifemanager"
}

variable "private_subnet_ids" {
  description = "Private subnet ids (at least two, in different AZs) for the DB subnet group."
  type        = list(string)

  validation {
    condition     = length(var.private_subnet_ids) >= 2
    error_message = "RDS needs a subnet group with subnets in at least two Availability Zones."
  }
}

variable "db_security_group_id" {
  description = "Security group for the database. Its rules live in the network module."
  type        = string
}

variable "instance_class" {
  description = "RDS instance size. db.t4g.micro is the smallest Graviton class and plenty for two users."
  type        = string
  default     = "db.t4g.micro"
}
