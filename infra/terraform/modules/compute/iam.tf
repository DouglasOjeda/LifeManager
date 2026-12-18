# The instance's identity. The EC2 service assumes this role on the
# instance's behalf, and the instance metadata service (IMDSv2) hands out
# short lived credentials for it. The app, `server migrate`, deploy.sh and
# the SSM agent all use these; there are no access keys on disk.

data "aws_iam_policy_document" "ec2_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "app" {
  name               = "${var.name}-ec2"
  description        = "LifeManager app server: SSM, ECR pull, DB secret, app config"
  assume_role_policy = data.aws_iam_policy_document.ec2_assume.json
}

# Lets the SSM agent register the instance, so `aws ssm start-session` and
# `aws ssm send-command` (deploys) work without SSH.
resource "aws_iam_role_policy_attachment" "ssm_core" {
  role       = aws_iam_role.app.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

# Pull images from ECR (read only: the instance never pushes).
resource "aws_iam_role_policy_attachment" "ecr_read" {
  role       = aws_iam_role.app.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"
}

data "aws_iam_policy_document" "app" {
  # The RDS master user secret, and no other secret.
  statement {
    sid       = "ReadDbSecret"
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [var.db_secret_arn]
  }

  # The app's config parameters. Note: AmazonSSMManagedInstanceCore above
  # already allows ssm:GetParameter(s) on every parameter, so this does not
  # narrow anything today; it records what the app needs. See the README.
  statement {
    sid       = "ReadAppParams"
    actions   = ["ssm:GetParameter", "ssm:GetParameters"]
    resources = ["arn:aws:ssm:${data.aws_region.current.region}:${data.aws_caller_identity.current.account_id}:parameter${local.param_prefix}/*"]
  }

  # Decrypt the SecureString parameter. It is encrypted with the AWS managed
  # aws/ssm key, which only exists once the first SecureString is created,
  # so it cannot be looked up by ARN at plan time. The condition limits this
  # to decryption done by SSM on our behalf. (The managed key's own policy
  # already allows that for principals in the account; this states it.)
  statement {
    sid       = "DecryptSsmSecureString"
    actions   = ["kms:Decrypt"]
    resources = ["arn:aws:kms:${data.aws_region.current.region}:${data.aws_caller_identity.current.account_id}:key/*"]

    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["ssm.${data.aws_region.current.region}.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy" "app" {
  name   = "app"
  role   = aws_iam_role.app.id
  policy = data.aws_iam_policy_document.app.json
}

# EC2 attaches roles through an instance profile, a thin wrapper around one role.
resource "aws_iam_instance_profile" "app" {
  name = "${var.name}-ec2"
  role = aws_iam_role.app.name
}
