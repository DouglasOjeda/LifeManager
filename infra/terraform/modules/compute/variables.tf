variable "name" {
  description = "Prefix for resource names (ECR repo, IAM role, instance Name tag)."
  type        = string
  default     = "lifemanager"
}

variable "domain_name" {
  description = "The app's domain, for example example.com. The API answers at api.<domain>, the web app at app.<domain>."
  type        = string
}

variable "zone_id" {
  description = "Route 53 hosted zone id for domain_name (owned by bootstrap/). The api.<domain> record goes here."
  type        = string
}

variable "subnet_id" {
  description = "Public subnet for the instance (the network module's first public subnet)."
  type        = string
}

variable "security_group_id" {
  description = "Security group for the instance (the network module's app group: 80 and 443 in, all out)."
  type        = string
}

variable "db_address" {
  description = "RDS hostname, stored as /lifemanager/prod/db_host."
  type        = string
}

variable "db_secret_arn" {
  description = "ARN of the RDS managed master user secret. The instance role may read this one secret and nothing else."
  type        = string
}

variable "instance_type" {
  description = "EC2 size. t4g.small: 2 Graviton vCPUs, 2 GB RAM. Must be an arm64 type to match the image and the AMI."
  type        = string
  default     = "t4g.small"
}
