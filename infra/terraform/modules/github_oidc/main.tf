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
  oidc_host = "token.actions.githubusercontent.com"

  # The repo has GitHub's immutable subjects turned on (use_immutable_subject
  # in gh api repos/<owner>/<repo>/actions/oidc/customization/sub), so the
  # owner and repo names in sub carry their numeric ids:
  #   repo:<owner>@<owner id>/<repo>@<repo id>:environment:<name>
  # A repo deleted and recreated under the same name gets a new id, so it
  # cannot reuse this trust. Jobs without an environment get
  # ...:ref:refs/heads/<branch> (or :pull_request), which does not match, so
  # they cannot assume the role.
  owner       = split("/", var.github_repository)[0]
  repo        = split("/", var.github_repository)[1]
  allowed_sub = "repo:${local.owner}@${var.github_owner_id}/${local.repo}@${var.github_repository_id}:environment:${var.github_environment}"
}

# ---------------------------------------------------------------------------
# The identity provider: AWS trusts tokens signed by GitHub Actions
# ---------------------------------------------------------------------------

# One per account for this URL. AWS checks GitHub's token signature against
# the keys GitHub publishes, and for this provider no longer uses a
# thumbprint, so thumbprint_list is left out (optional since provider 5.x).
resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://${local.oidc_host}"
  client_id_list = ["sts.amazonaws.com"]
}

# ---------------------------------------------------------------------------
# The deploy role and who may assume it
# ---------------------------------------------------------------------------

data "aws_iam_policy_document" "trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }

    # The token was minted for AWS STS (what configure-aws-credentials asks
    # for), not for some other audience.
    condition {
      test     = "StringEquals"
      variable = "${local.oidc_host}:aud"
      values   = ["sts.amazonaws.com"]
    }

    # THE important line. Without it, or with StringLike and a "*", any
    # workflow in any GitHub repo in the world could assume this role.
    # StringEquals, one exact value: this repo, the production environment.
    condition {
      test     = "StringEquals"
      variable = "${local.oidc_host}:sub"
      values   = [local.allowed_sub]
    }
  }
}

resource "aws_iam_role" "deploy" {
  name                 = "${var.name}-github-deploy"
  description          = "GitHub Actions deploy (${local.allowed_sub}): push the API image, run deploy.sh over SSM, upload the web app"
  assume_role_policy   = data.aws_iam_policy_document.trust.json
  max_session_duration = 3600 # 1 hour, the minimum and the default
}

# ---------------------------------------------------------------------------
# What the role may do, and nothing more
# ---------------------------------------------------------------------------

data "aws_iam_policy_document" "deploy" {
  # docker login to ECR. This action has no resource level permissions, so
  # it must be "*". The token it returns is still limited by the statements
  # below to pushing into our one repository.
  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }

  # Push the API image. DescribeImages lets the workflow see whether the
  # tag (the git sha) is already there, because tags are immutable and a
  # second push of the same sha would fail.
  statement {
    sid = "EcrPushApi"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:InitiateLayerUpload",
      "ecr:UploadLayerPart",
      "ecr:CompleteLayerUpload",
      "ecr:PutImage",
      "ecr:BatchGetImage",
      "ecr:DescribeImages",
    ]
    resources = [var.ecr_repository_arn]
  }

  # Run deploy.sh on the app server, and only there, and only through the
  # AWS owned RunShellScript document. SendCommand needs both the target
  # and the document in its resources. AWS owned documents have no account
  # id in their ARN.
  statement {
    sid     = "SsmRunDeploy"
    actions = ["ssm:SendCommand"]
    resources = [
      var.instance_arn,
      "arn:aws:ssm:${data.aws_region.current.region}::document/AWS-RunShellScript",
    ]
  }

  # Read the command's status and output. These actions have no resource
  # level permissions, so "*". They only read results of commands.
  statement {
    sid       = "SsmReadCommandResults"
    actions   = ["ssm:GetCommandInvocation", "ssm:ListCommandInvocations"]
    resources = ["*"]
  }

  # aws s3 sync lists the bucket to compare and to find files to delete.
  statement {
    sid       = "WebBucketList"
    actions   = ["s3:ListBucket"]
    resources = [var.web_bucket_arn]
  }

  statement {
    sid       = "WebBucketWrite"
    actions   = ["s3:PutObject", "s3:DeleteObject"]
    resources = ["${var.web_bucket_arn}/*"]
  }

  # Drop the no-cache files (index.html, sw.js, ...) from the edge after an
  # upload.
  statement {
    sid       = "CloudFrontInvalidate"
    actions   = ["cloudfront:CreateInvalidation"]
    resources = [var.cloudfront_distribution_arn]
  }
}

resource "aws_iam_role_policy" "deploy" {
  name   = "deploy"
  role   = aws_iam_role.deploy.id
  policy = data.aws_iam_policy_document.deploy.json
}
