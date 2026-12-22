terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

data "aws_region" "current" {}

locals {
  region = data.aws_region.current.region

  # Every alarm emails on ALARM and again on OK, so a recovery is visible
  # without opening the console.
  alert_actions = [aws_sns_topic.alerts.arn]

  # Custom metrics from the log metric filters live under this namespace.
  metric_namespace = "LifeManager"

  # Log lines from background jobs whose failure would otherwise go
  # unnoticed. One is enough to email. backup.sh writes "backup failed";
  # the rest come from the recurring expenses job (ticket 026).
  job_failure_messages = [
    "backup failed",
    "recurring generation failed",
    "recurring generation: listing households failed",
    "recurring generation before request failed",
  ]
}

# ---------------------------------------------------------------------------
# SNS: where alarms send email
# ---------------------------------------------------------------------------

# Not encrypted on purpose: CloudWatch alarms cannot publish to a topic
# encrypted with the AWS managed aws/sns key, and a customer managed key
# costs $1 a month for alert emails that hold nothing secret.
resource "aws_sns_topic" "alerts" {
  name = "${var.name}-alerts"
}

# AWS sends a confirmation email after apply. Nothing arrives until the
# link in it is clicked. Terraform shows the subscription as
# "pending confirmation" until then.
resource "aws_sns_topic_subscription" "email" {
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# ---------------------------------------------------------------------------
# CloudWatch Logs
# ---------------------------------------------------------------------------

# Docker's awslogs driver sends each container's output here (see
# compute/templates/host-config.sh). Streams: "app" and "backup" in the app
# group, "caddy" in the caddy group.
resource "aws_cloudwatch_log_group" "app" {
  name              = "/${var.name}/prod/app"
  retention_in_days = var.log_retention_days
}

resource "aws_cloudwatch_log_group" "caddy" {
  name              = "/${var.name}/prod/caddy"
  retention_in_days = var.log_retention_days
}

# The instance may add streams and lines to these two groups, nothing else:
# it cannot read, delete or change retention.
data "aws_iam_policy_document" "logs" {
  statement {
    sid     = "WriteAppLogs"
    actions = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = [
      "${aws_cloudwatch_log_group.app.arn}:*",
      "${aws_cloudwatch_log_group.caddy.arn}:*",
    ]
  }
}

resource "aws_iam_role_policy" "logs" {
  name   = "cloudwatch-logs"
  role   = var.instance_role_name
  policy = data.aws_iam_policy_document.logs.json
}

# Every app log line at error level. The app logs JSON in prod
# ({"time":...,"level":"ERROR","msg":...}), so a JSON filter pattern can
# match the field exactly.
resource "aws_cloudwatch_log_metric_filter" "app_errors" {
  name           = "app-errors"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ $.level = \"ERROR\" }"

  metric_transformation {
    namespace = local.metric_namespace
    name      = "AppErrors"
    value     = "1"
    unit      = "Count"
  }
}

resource "aws_cloudwatch_log_metric_filter" "job_failures" {
  name           = "job-failures"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "{ ${join(" || ", [for m in local.job_failure_messages : "($.msg = \"${m}\")"])} }"

  metric_transformation {
    namespace = local.metric_namespace
    name      = "JobFailures"
    value     = "1"
    unit      = "Count"
  }
}

# ---------------------------------------------------------------------------
# Alarms: EC2
# ---------------------------------------------------------------------------

# The hardware or AWS's network under the instance failed. The recover
# action moves the instance to healthy hardware, keeping its id, IPs and
# disk. t4g instances also recover on their own by default; this alarm
# makes it explicit and sends the email.
resource "aws_cloudwatch_metric_alarm" "ec2_system_check" {
  alarm_name        = "${var.name}-ec2-system-check-failed"
  alarm_description = "EC2 system status check failed for 2 minutes. AWS is moving the instance to healthy hardware (same id, IP and disk)."

  namespace           = "AWS/EC2"
  metric_name         = "StatusCheckFailed_System"
  dimensions          = { InstanceId = var.instance_id }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 2
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1

  alarm_actions = concat(["arn:aws:automate:${local.region}:ec2:recover"], local.alert_actions)
  ok_actions    = local.alert_actions
}

# The operating system on the instance is not responding (out of memory,
# kernel trouble, a full disk). AWS cannot fix this one; a reboot usually
# does: aws ec2 reboot-instances (runbook).
resource "aws_cloudwatch_metric_alarm" "ec2_instance_check" {
  alarm_name        = "${var.name}-ec2-instance-check-failed"
  alarm_description = "EC2 instance status check failed for 5 minutes. The OS is not responding. See docs/runbooks/operations.md, Alarms."

  namespace           = "AWS/EC2"
  metric_name         = "StatusCheckFailed_Instance"
  dimensions          = { InstanceId = var.instance_id }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 5
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}

resource "aws_cloudwatch_metric_alarm" "ec2_cpu" {
  alarm_name        = "${var.name}-ec2-cpu-high"
  alarm_description = "EC2 CPU above 80% for 15 minutes."

  namespace           = "AWS/EC2"
  metric_name         = "CPUUtilization"
  dimensions          = { InstanceId = var.instance_id }
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 3
  comparison_operator = "GreaterThanThreshold"
  threshold           = 80

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}

# ---------------------------------------------------------------------------
# Alarms: RDS
# ---------------------------------------------------------------------------

# Storage autoscaling grows the disk (up to 50 GB) when free space drops
# under 10%, which at 20 GB is also about 2 GB, so this email usually means
# "the database is growing, autoscaling is kicking in", not an outage.
resource "aws_cloudwatch_metric_alarm" "rds_free_storage" {
  alarm_name        = "${var.name}-rds-free-storage-low"
  alarm_description = "RDS free storage under 2 GB."

  namespace           = "AWS/RDS"
  metric_name         = "FreeStorageSpace"
  dimensions          = { DBInstanceIdentifier = var.db_instance_identifier }
  statistic           = "Minimum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "LessThanThreshold"
  threshold           = 2 * 1024 * 1024 * 1024 # bytes

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}

resource "aws_cloudwatch_metric_alarm" "rds_cpu" {
  alarm_name        = "${var.name}-rds-cpu-high"
  alarm_description = "RDS CPU above 80% for 15 minutes."

  namespace           = "AWS/RDS"
  metric_name         = "CPUUtilization"
  dimensions          = { DBInstanceIdentifier = var.db_instance_identifier }
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 3
  comparison_operator = "GreaterThanThreshold"
  threshold           = 80

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}

# ---------------------------------------------------------------------------
# Alarms: logs
# ---------------------------------------------------------------------------

# No log lines means no data points; that is the normal, healthy case, so
# missing data counts as "not breaching" for both log alarms.
resource "aws_cloudwatch_metric_alarm" "app_errors" {
  alarm_name        = "${var.name}-app-errors"
  alarm_description = "More than 5 app log lines at level ERROR in 5 minutes. Logs: CloudWatch, log group /${var.name}/prod/app."

  namespace           = local.metric_namespace
  metric_name         = aws_cloudwatch_log_metric_filter.app_errors.metric_transformation[0].name
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "GreaterThanThreshold"
  threshold           = 5
  treat_missing_data  = "notBreaching"

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}

resource "aws_cloudwatch_metric_alarm" "job_failures" {
  alarm_name        = "${var.name}-job-failed"
  alarm_description = "A background job failed: the weekly backup or recurring expense generation. Logs: CloudWatch, log group /${var.name}/prod/app."

  namespace           = local.metric_namespace
  metric_name         = aws_cloudwatch_log_metric_filter.job_failures.metric_transformation[0].name
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "notBreaching"

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}

# ---------------------------------------------------------------------------
# Health check: is the app up, seen from outside
# ---------------------------------------------------------------------------

# Route 53 health checkers in three regions request
# https://app.<domain>/api/v1/health every 30 seconds. It goes to CloudFront
# like any viewer, so CloudFront adds the origin verify header on the way to
# the server. It catches what the alarms above cannot: the app container
# down, Caddy or its certificate broken, the database unreachable (health
# answers 503), or the instance stopped. About $1.50 to $1.75 a month
# ($0.50 to $0.75 for the check, $1 for HTTPS).
resource "aws_route53_health_check" "app" {
  count = var.health_check_fqdn == null ? 0 : 1

  type              = "HTTPS"
  fqdn              = var.health_check_fqdn
  port              = 443
  resource_path     = "/api/v1/health"
  enable_sni        = true # CloudFront needs SNI to pick the certificate
  request_interval  = 30
  failure_threshold = 3
  regions           = ["us-east-1", "us-west-2", "eu-west-1"] # the minimum is 3

  tags = { Name = "${var.name}-app-health" }
}

# Route 53 publishes HealthCheckStatus (1 healthy, 0 not) in us-east-1 only,
# which is where everything here lives. Missing data counts as unhealthy.
resource "aws_cloudwatch_metric_alarm" "health_check" {
  count = var.health_check_fqdn == null ? 0 : 1

  alarm_name        = "${var.name}-app-down"
  alarm_description = "https://${var.health_check_fqdn}/api/v1/health has failed for 3 minutes, as seen by Route 53 health checkers through CloudFront."

  namespace           = "AWS/Route53"
  metric_name         = "HealthCheckStatus"
  dimensions          = { HealthCheckId = aws_route53_health_check.app[0].id }
  statistic           = "Minimum"
  period              = 60
  evaluation_periods  = 3
  comparison_operator = "LessThanThreshold"
  threshold           = 1
  treat_missing_data  = "breaching"

  alarm_actions = local.alert_actions
  ok_actions    = local.alert_actions
}
