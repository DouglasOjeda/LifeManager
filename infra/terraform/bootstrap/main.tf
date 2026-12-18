# Account id of whoever is running Terraform. Used to make the state bucket
# name unique (bucket names are global across all of AWS).
data "aws_caller_identity" "current" {}

# ---------------------------------------------------------------------------
# Terraform state bucket
# ---------------------------------------------------------------------------

# The bucket that holds Terraform state for every other stack (envs/prod and
# later ones). State is Terraform's record of what it created; losing it
# means Terraform no longer knows it owns your resources.
resource "aws_s3_bucket" "tfstate" {
  bucket = "lifemanager-tfstate-${data.aws_caller_identity.current.account_id}"

  # Refuse any plan that would delete this bucket. To ever remove it you
  # have to delete this block first, on purpose.
  lifecycle {
    prevent_destroy = true
  }
}

# Versioning keeps every old copy of each state file, so a bad apply or a
# corrupted state can be rolled back to an earlier version.
resource "aws_s3_bucket_versioning" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  versioning_configuration {
    status = "Enabled"
  }
}

# Encrypt state at rest. State files can contain secrets (database passwords,
# for example), so this is a must. AES256 means S3 managed keys: free, and no
# KMS key to manage.
resource "aws_s3_bucket_server_side_encryption_configuration" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Block every form of public access (public ACLs and public bucket policies).
# Nothing in this bucket should ever be readable from the internet.
resource "aws_s3_bucket_public_access_block" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Old state versions pile up on every apply. Keep them for 90 days (plenty
# of time to notice a problem and roll back), then let S3 delete them.
resource "aws_s3_bucket_lifecycle_configuration" "tfstate" {
  bucket = aws_s3_bucket.tfstate.id

  rule {
    id     = "expire-noncurrent-versions"
    status = "Enabled"

    # An empty filter means the rule applies to every object in the bucket.
    filter {}

    noncurrent_version_expiration {
      noncurrent_days = 90
    }
  }

  # Lifecycle rules only make sense once versioning is on.
  depends_on = [aws_s3_bucket_versioning.tfstate]
}

# ---------------------------------------------------------------------------
# Billing alarm
# ---------------------------------------------------------------------------

# A monthly cost budget that emails you when spending crosses a threshold.
# It only warns: it never stops or limits spending.
resource "aws_budgets_budget" "monthly" {
  name         = "lifemanager-monthly"
  budget_type  = "COST"
  limit_amount = tostring(var.monthly_budget_usd)
  limit_unit   = "USD"
  time_unit    = "MONTHLY"

  # Actual spend passed half the budget: an early heads up.
  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 50
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = [var.alert_email]
  }

  # Actual spend passed the whole budget.
  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = [var.alert_email]
  }

  # AWS predicts the month will end over budget. This one usually arrives
  # first, while there is still time to act.
  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "FORECASTED"
    subscriber_email_addresses = [var.alert_email]
  }
}

# ---------------------------------------------------------------------------
# DNS
# ---------------------------------------------------------------------------

# The Route 53 hosted zone for the app's domain: the place where DNS records
# (app.<domain>, api.<domain>, certificate validation) live. The domain is
# registered at Porkbun, which only points at this zone through its four
# name servers (see the name_servers output).
#
# It lives here and not in envs/prod so the zone, and with it the name
# servers set at Porkbun, survives anything done to prod. Later stacks find it
# with `data "aws_route53_zone"`.
resource "aws_route53_zone" "main" {
  name    = var.domain_name
  comment = "LifeManager. Registered at Porkbun, name servers point here."

  # A recreated zone gets four new name servers, and the site stops
  # resolving until Porkbun is updated. Never delete it by accident.
  lifecycle {
    prevent_destroy = true
  }
}
