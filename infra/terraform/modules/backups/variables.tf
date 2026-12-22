variable "name" {
  description = "Prefix for the bucket name and the SSM parameter path."
  type        = string
  default     = "lifemanager"
}

variable "instance_role_name" {
  description = "The instance's IAM role (module.compute.role_name). Gets s3:PutObject on pg_dump/ in the bucket, nothing else."
  type        = string
}
