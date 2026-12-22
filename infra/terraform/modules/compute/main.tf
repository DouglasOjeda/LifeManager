terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }
}

data "aws_caller_identity" "current" {}
data "aws_region" "current" {}

locals {
  api_domain = "api.${var.domain_name}"
  app_origin = "https://app.${var.domain_name}"

  # Every SSM parameter the app reads lives under this path. The instance
  # role may read this path and nothing else in Parameter Store.
  param_prefix = "/lifemanager/prod"
}

# ---------------------------------------------------------------------------
# ECR: the private registry for the API image
# ---------------------------------------------------------------------------

resource "aws_ecr_repository" "api" {
  name = "${var.name}-api"

  # A tag (the git sha) always means the same image. Pushing the same tag
  # twice fails instead of silently changing what a deploy runs.
  image_tag_mutability = "IMMUTABLE"

  # Free basic scan for known CVEs in the image's packages, on every push.
  image_scanning_configuration {
    scan_on_push = true
  }
}

# Keep the newest 15 images and delete older ones, so storage stays at
# pennies. 15 is plenty to roll back a few deploys.
resource "aws_ecr_lifecycle_policy" "api" {
  repository = aws_ecr_repository.api.name

  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep the last 15 images"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 15
      }
      action = { type = "expire" }
    }]
  })
}

# ---------------------------------------------------------------------------
# SSM Parameter Store: config the instance reads at deploy time
# ---------------------------------------------------------------------------

# CloudFront sends this as X-Origin-Verify and the app rejects /api requests
# without it. Letters and digits only, so it is safe in an env file and a
# header without quoting. It lives in Terraform state, which is encrypted in
# the state bucket.
resource "random_password" "origin_verify" {
  length  = 48
  special = false
}

resource "aws_ssm_parameter" "origin_verify_secret" {
  name        = "${local.param_prefix}/origin_verify_secret"
  description = "Secret header value CloudFront sends to the API (X-Origin-Verify)."
  type        = "SecureString" # encrypted with the AWS managed aws/ssm key
  value       = random_password.origin_verify.result
}

# Plain config. Not secret, so String, not SecureString.
locals {
  plain_params = {
    app_origin    = { value = local.app_origin, description = "Web app origin (APP_ORIGIN)." }
    db_host       = { value = var.db_address, description = "RDS hostname (DB_HOST)." }
    db_secret_arn = { value = var.db_secret_arn, description = "Secrets Manager ARN of the RDS master user secret (DB_SECRET_ARN)." }
    ecr_repo_url  = { value = aws_ecr_repository.api.repository_url, description = "ECR repository the API image is pulled from." }
  }
}

resource "aws_ssm_parameter" "plain" {
  for_each = local.plain_params

  name        = "${local.param_prefix}/${each.key}"
  description = each.value.description
  type        = "String"
  value       = each.value.value
}

# ---------------------------------------------------------------------------
# EC2 instance
# ---------------------------------------------------------------------------

# AWS publishes the id of the newest Amazon Linux 2023 AMI in this public
# parameter. Reading it here means a fresh instance always starts on the
# latest patched image. The instance ignores later AMI changes (see the
# lifecycle block), so a new AMI never replaces the server on its own.
data "aws_ssm_parameter" "al2023_arm64" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64"
}

# The network interface and its Elastic IP exist before the instance does,
# and the instance launches with this interface. The public subnets do not
# hand out public IPs and there is no NAT, so without this the instance
# would have no way out to the internet while user data runs (dnf, Docker
# Hub, ECR) until a separately attached EIP showed up.
resource "aws_network_interface" "app" {
  subnet_id       = var.subnet_id
  security_groups = [var.security_group_id]
  description     = "${var.name} app server"

  tags = { Name = "${var.name}-app" }
}

resource "aws_eip" "app" {
  domain            = "vpc"
  network_interface = aws_network_interface.app.id

  tags = { Name = "${var.name}-app" }
}

resource "aws_instance" "app" {
  ami                  = data.aws_ssm_parameter.al2023_arm64.insecure_value
  instance_type        = var.instance_type
  iam_instance_profile = aws_iam_instance_profile.app.name

  primary_network_interface {
    network_interface_id = aws_network_interface.app.id
  }

  # IMDSv2 only: credentials need a session token from a PUT request, which
  # blocks the classic SSRF trick of making the app GET the metadata URL.
  # Hop limit 2 so containers (one network hop further away) can still
  # reach it for the instance role's credentials.
  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 2
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
    encrypted   = true
  }

  # No key_name: there is no SSH key. Shell access is SSM only.

  user_data = templatefile("${path.module}/templates/user_data.sh.tftpl", {
    api_domain     = local.api_domain
    image_repo     = aws_ecr_repository.api.repository_url
    deploy_sh      = base64gzip(file("${path.module}/templates/deploy.sh"))
    backup_sh      = base64gzip(file("${path.module}/templates/backup.sh"))
    host_config_sh = base64gzip(file("${path.module}/templates/host-config.sh"))
  })

  # The AMI id changes whenever AWS publishes a new image, and user data
  # only runs on first boot anyway. Without this, either change would make
  # Terraform replace the server. To roll one out on purpose, replace it:
  #   terraform apply -replace=module.compute.aws_instance.app
  # (README: "Replacing the server").
  lifecycle {
    ignore_changes = [ami, user_data]
  }

  tags = { Name = "${var.name}-app" }

  # The EIP must be on the interface before boot, so user data has internet.
  depends_on = [aws_eip.app]
}

# ---------------------------------------------------------------------------
# DNS
# ---------------------------------------------------------------------------

resource "aws_route53_record" "api" {
  zone_id = var.zone_id
  name    = local.api_domain
  type    = "A"
  ttl     = 300
  records = [aws_eip.app.public_ip]
}
