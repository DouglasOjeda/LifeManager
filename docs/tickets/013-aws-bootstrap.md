# 013: AWS bootstrap: account, billing alarm, state bucket, domain [manual]

**Depends on:** none (do it in parallel with the app tickets)
**Phase:** AWS

## Goal

Get the AWS account safe and ready for Terraform: secure the root user, set up a daily login for Douglas, put a billing alarm in place before anything costs money, create the Terraform state bucket, and register the domain.

Most of this ticket is manual steps for Douglas. Claude Code's job is to write the Terraform in `infra/terraform/bootstrap/` and a runbook `docs/runbooks/aws-bootstrap.md` that walks through every click, explaining what each thing is and why.

## Concepts to explain in the runbook (short paragraphs each)

- **Root user vs IAM Identity Center user.** Root can do anything including closing the account. You lock it away with MFA and never use it day to day. Identity Center gives you a normal login with temporary credentials.
- **Region.** We use `us-east-1` for everything. CloudFront certificates must live there anyway, so one region keeps it simple.
- **Terraform state.** Terraform remembers what it created in a state file. Keeping it in S3 (versioned, encrypted) means it is not lost with your laptop and you can recover old versions. `use_lockfile = true` (Terraform 1.10+) makes S3 itself prevent two applies at once, so no DynamoDB table is needed.
- **Chicken and egg.** The state bucket cannot store its own state before it exists, so `bootstrap/` uses local state, which is committed to nothing (gitignored) and is small enough to recreate by importing if ever lost.
- **AWS Budgets.** Emails you when actual or forecasted spend crosses a number. It does not stop spending; it warns you.

## Manual steps (runbook content)

1. Sign in as root. Enable MFA on root (a passkey or authenticator app). Do not create root access keys.
2. Billing console → Billing preferences: turn on "Receive AWS Free Tier alerts" and "Receive CloudWatch billing alerts".
3. IAM Identity Center → Enable (in `us-east-1`). Create user `douglas`, permission set `AdministratorAccess`, assign it to the account. Turn on MFA for Identity Center users.
4. Install AWS CLI v2 and run `aws configure sso` with profile name `lifemanager`. Test with `aws sts get-caller-identity --profile lifemanager`.
5. Install Terraform (latest 1.x, at least 1.10).
6. Route 53 → Registered domains → register a domain (a `.com` is roughly $15/year). Route 53 creates a hosted zone for it automatically. Note the domain; it goes into `terraform.tfvars` later as `domain_name`. Registration can take up to a day.
7. Run the bootstrap Terraform (below).

## Terraform: `infra/terraform/bootstrap/`

Files: `versions.tf`, `main.tf`, `variables.tf`, `outputs.tf`, `terraform.tfvars.example`.

- `required_version >= 1.10`, AWS provider `~> 6.0` (check the registry for the current major and use it), `provider "aws" { region = "us-east-1"; profile = var.aws_profile; default_tags { tags = { app = "lifemanager", managed_by = "terraform" } } }`.
- S3 bucket `lifemanager-tfstate-<account id>`: versioning enabled, SSE (AES256), all public access blocked, `prevent_destroy` lifecycle, a lifecycle rule expiring noncurrent versions after 90 days.
- `aws_budgets_budget` monthly COST budget, amount `var.monthly_budget_usd` (default 40), notifications to `var.alert_email`: actual > 50%, actual > 100%, forecasted > 100%.
- Outputs: state bucket name, account id.
- Comments on every resource explaining what it is.

`variables.tf`: `aws_profile` (default `lifemanager`), `alert_email`, `monthly_budget_usd`.

`terraform.tfvars` is gitignored; commit `terraform.tfvars.example`.

## Also in this PR

- `infra/terraform/README.md`: the layout (bootstrap, modules, envs/prod), the rule that Douglas runs `apply` by hand, and the order of tickets 013 to 017.
- `.gitignore` additions: `infra/terraform/**/terraform.tfvars`, `.terraform/`, `*.tfstate`, `*.tfstate.backup` (keep `.terraform.lock.hcl` committed).

## Out of scope

Anything in `envs/prod` (014+). AWS Organizations, multiple accounts (overkill for now; mention as a later learning option in the runbook).

## Acceptance criteria

- [ ] `terraform fmt -check` and `terraform validate` pass in `bootstrap/`.
- [ ] Runbook covers every manual step above with the "why".
- [ ] Douglas has: root MFA on, SSO login working, budget email received (AWS sends a confirmation), state bucket created, domain registered.

## Test steps (Douglas)

```
cd infra/terraform/bootstrap
cp terraform.tfvars.example terraform.tfvars   # fill in email
terraform init && terraform plan && terraform apply
aws s3 ls --profile lifemanager | grep tfstate
```
