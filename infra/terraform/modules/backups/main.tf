terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

data "aws_caller_identity" "current" {}
data "aws_region" "current" {}

locals {
  # Bucket names are global across all AWS accounts; the account id makes
  # this one ours.
  bucket_name = "${var.name}-backups-${data.aws_caller_identity.current.account_id}"
}

# Weekly pg_dump files from compute/templates/backup.sh, under pg_dump/.
# A second copy of the data that does not depend on the RDS instance: it
# survives deleting the instance and can be restored anywhere, even locally.
resource "aws_s3_bucket" "backups" {
  bucket = local.bucket_name
}

resource "aws_s3_bucket_public_access_block" "backups" {
  bucket = aws_s3_bucket.backups.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# ACLs off: only IAM and the bucket policy decide access.
resource "aws_s3_bucket_ownership_controls" "backups" {
  bucket = aws_s3_bucket.backups.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

# SSE-S3: S3 encrypts every object with keys it manages. Free, and it needs
# no KMS permissions on the instance (SSE-KMS would).
resource "aws_s3_bucket_server_side_encryption_configuration" "backups" {
  bucket = aws_s3_bucket.backups.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Versioning: overwriting or deleting a dump keeps the old version, so even
# something holding the instance's credentials cannot destroy a backup (the
# instance may only put objects).
resource "aws_s3_bucket_versioning" "backups" {
  bucket = aws_s3_bucket.backups.id

  versioning_configuration {
    status = "Enabled"
  }
}

# After 30 days a dump moves to Glacier Instant Retrieval: about a sixth of
# the price, still downloadable right away (with a small per GB retrieval
# fee). After 365 days it is deleted. Glacier IR bills at least 128 KB per
# object and 90 days of storage, which is pennies at this size.
resource "aws_s3_bucket_lifecycle_configuration" "backups" {
  bucket = aws_s3_bucket.backups.id

  rule {
    id     = "age-out-dumps"
    status = "Enabled"

    filter {}

    transition {
      days          = 30
      storage_class = "GLACIER_IR"
    }

    expiration {
      days = 365
    }

    # Old versions (from an overwrite, a delete or the expiration above)
    # are kept 30 more days, then removed for good.
    noncurrent_version_expiration {
      noncurrent_days = 30
    }

    abort_incomplete_multipart_upload {
      days_after_initiation = 7
    }
  }

  # Lifecycle rules need versioning settled first.
  depends_on = [aws_s3_bucket_versioning.backups]
}

# Refuse plain HTTP requests, whoever makes them.
data "aws_iam_policy_document" "bucket" {
  statement {
    sid       = "DenyInsecureTransport"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.backups.arn, "${aws_s3_bucket.backups.arn}/*"]

    principals {
      type        = "*"
      identifiers = ["*"]
    }

    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "backups" {
  bucket = aws_s3_bucket.backups.id
  policy = data.aws_iam_policy_document.bucket.json

  depends_on = [aws_s3_bucket_public_access_block.backups]
}

# The instance may add dumps and do nothing else: it cannot list, read or
# delete them. Restores are done with your own SSO role (runbook).
data "aws_iam_policy_document" "instance" {
  statement {
    sid       = "PutDumps"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.backups.arn}/pg_dump/*"]
  }
}

resource "aws_iam_role_policy" "instance" {
  name   = "backups"
  role   = var.instance_role_name
  policy = data.aws_iam_policy_document.instance.json
}

# backup.sh reads the bucket name from here, next to the app's other config.
resource "aws_ssm_parameter" "backup_bucket" {
  name        = "/${var.name}/prod/backup_bucket"
  description = "S3 bucket for the weekly pg_dump backups."
  type        = "String"
  value       = aws_s3_bucket.backups.bucket
}
