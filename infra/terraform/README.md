# Terraform

All AWS infrastructure for LifeManager. One AWS account, one region (`us-east-1`), one environment (`prod`).

## Layout

```
infra/terraform/
├── bootstrap/     One time setup: Terraform state bucket, billing budget, Route 53 hosted zone.
│                  Uses local state (gitignored). See docs/runbooks/aws-bootstrap.md.
├── modules/       Reusable pieces: network, database, compute, frontend, github_oidc,
│                  monitoring, backups.
│                  A module never runs on its own; an environment calls it.
└── envs/prod/     The one real environment. Wires the modules together and keeps its
                   state in the bootstrap bucket (S3 backend with use_lockfile).
```

## Rules

- **Douglas runs `terraform apply` by hand.** Claude Code (and CI) only run `fmt`, `validate` and `plan`. CI only runs `fmt` and `validate`, with no AWS access; the deploy pipeline (`deploy.yml`) ships the app, never infrastructure. Running `plan` on pull requests is a later learning step. Read the plan before every apply: the last line says how many resources are added, changed and destroyed, and anything "destroyed" or "must be replaced" deserves a second look.
- Everything runs as the `lifemanager` AWS CLI profile (IAM Identity Center). If a command says the token expired, run `aws sso login --profile lifemanager`.
- `terraform.tfvars` holds real values and is gitignored. Each stack commits a `terraform.tfvars.example` instead.
- `.terraform.lock.hcl` is committed. It pins the exact provider versions so every machine and CI use the same ones. After changing a provider version, run `terraform init -upgrade`, then `terraform providers lock -platform=darwin_arm64 -platform=linux_amd64` so CI on Linux has hashes too.
- Every resource gets the default tags `app = "lifemanager"` and `managed_by = "terraform"` (envs/prod adds `env = "prod"`).

## Order

Each ticket builds on the one before it. Apply them in this order:

| Ticket | Stack | What it adds |
| --- | --- | --- |
| 013 | `bootstrap/` | State bucket, monthly budget, hosted zone for the domain |
| 014 | `envs/prod` + `modules/network` | VPC, subnets, security groups |
| 015 | `envs/prod` + `modules/database` | RDS Postgres, Secrets Manager |
| 016 | `envs/prod` + `modules/compute` | ECR, EC2 with Caddy, IAM, `api.<domain>` record |
| 017 | `envs/prod` + `modules/frontend` | S3 + CloudFront, ACM certificate, `app.<domain>` record |
| 018 | `envs/prod` + `modules/github_oidc` | GitHub OIDC provider and the deploy role. Then set up GitHub: `docs/runbooks/deploy.md` |
| 029 | `envs/prod` + `modules/monitoring`, `modules/backups` | Alarm emails, CloudWatch Logs, alarms, health check, backups bucket; 443 from CloudFront only. Then `modules/compute/scripts/push-host-config.sh` |

## Common commands

```
cd infra/terraform/<stack>
terraform init          # once per stack, and after adding providers or modules
terraform fmt           # format files
terraform validate      # check syntax and references, no AWS calls
terraform plan          # show what would change (reads AWS, changes nothing)
terraform apply         # make the changes (Douglas only)
terraform output        # print outputs again
```
