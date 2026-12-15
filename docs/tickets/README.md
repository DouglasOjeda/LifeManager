# Iteration 1: Budget module

Goal: a working budget app on Douglas's iPhone (as an installed PWA), hosted on AWS, where he can enter transactions by hand, import bank CSVs, set a monthly budget per category, and see planned vs actual.

Read `docs/ARCHITECTURE.md` and `CLAUDE.md` before any ticket.

## How to use these tickets

- Do them in order. Each one is about one PR.
- Each ticket lists its dependencies. Do not start a ticket until those are merged.
- Tickets marked **[manual]** have steps only Douglas can do (AWS console, buying a domain, running `terraform apply`). Claude Code writes the code and the instructions; Douglas runs the steps.
- Tick the box here in the same PR that finishes the ticket.

## Phases

1. **Foundation (001 to 005):** repo, local DB, empty API and web app, CI. After this, `make dev` shows a page.
2. **Core (006 to 012):** users, households, login, accounts, categories. After this, you can log in locally and set up your accounts.
3. **AWS (013 to 019):** Terraform for everything, deploy pipeline, first real deploy. After this, the app (login, accounts, categories) is live on your phone.
4. **Budget (020 to 027):** transactions, CSV import, budgets, dashboard. Each one deploys on merge.
5. **Hardening (028):** backups, logs, alarms.

## Tickets

| # | Ticket | Depends on | Done |
| --- | --- | --- | --- |
| 001 | [Repo scaffold and tooling](001-repo-scaffold.md) | none | [ ] |
| 002 | [Local Postgres, migrations and sqlc](002-local-postgres-migrations-sqlc.md) | 001 | [ ] |
| 003 | [Go API skeleton](003-api-skeleton.md) | 002 | [ ] |
| 004 | [React PWA shell with module registry](004-web-pwa-shell.md) | 001 | [ ] |
| 005 | [CI checks in GitHub Actions](005-ci-checks.md) | 003, 004 | [ ] |
| 006 | [Core schema: users, households, sessions](006-core-schema.md) | 003 | [ ] |
| 007 | [Auth API: login, logout, me, sessions](007-auth-api.md) | 006 | [ ] |
| 008 | [lmctl admin CLI](008-lmctl-admin-cli.md) | 007 | [ ] |
| 009 | [Login screen and protected routes](009-auth-ui.md) | 004, 007 | [ ] |
| 010 | [Financial accounts API](010-financial-accounts-api.md) | 007 | [ ] |
| 011 | [Categories API with defaults](011-categories-api.md) | 007 | [ ] |
| 012 | [Accounts and categories settings UI](012-accounts-categories-ui.md) | 009, 010, 011 | [ ] |
| 013 | [AWS bootstrap: account, billing alarm, state bucket, domain](013-aws-bootstrap.md) **[manual]** | none (can start any time) | [ ] |
| 014 | [Terraform: network (VPC, subnets, security groups)](014-terraform-network.md) | 013 | [ ] |
| 015 | [Terraform: RDS Postgres and Secrets Manager](015-terraform-database.md) | 014 | [ ] |
| 016 | [Terraform: ECR, EC2, Caddy, IAM](016-terraform-compute.md) | 015 | [ ] |
| 017 | [Terraform: S3 + CloudFront for the web app](017-terraform-frontend.md) | 016 | [ ] |
| 018 | [Deploy pipeline: GitHub Actions with OIDC](018-deploy-pipeline.md) | 005, 017 | [ ] |
| 019 | [First production deploy and iPhone install](019-first-deploy.md) **[manual]** | 012, 018 | [ ] |
| 020 | [Transactions API](020-transactions-api.md) | 010, 011 | [ ] |
| 021 | [Transactions UI](021-transactions-ui.md) | 012, 020 | [ ] |
| 022 | [CSV import: upload, mapping and preview API](022-csv-import-preview-api.md) | 020 | [ ] |
| 023 | [CSV import: commit, dedupe and undo API](023-csv-import-commit-api.md) | 022 | [ ] |
| 024 | [CSV import UI](024-csv-import-ui.md) | 021, 023 | [ ] |
| 025 | [Monthly budgets API](025-budgets-api.md) | 020 | [ ] |
| 026 | [Budget month UI](026-budget-month-ui.md) | 021, 025 | [ ] |
| 027 | [Home dashboard](027-dashboard.md) | 026 | [ ] |
| 028 | [Ops hardening: backups, logs, alarms](028-ops-hardening.md) | 019 | [ ] |

013 is independent of the app tickets. Douglas can do it in parallel with 001 to 012 so AWS is ready when the code is.

## Iteration 2 candidates (not planned yet)

Auto categorization rules (payee contains X then category Y), split transactions, recurring transactions, transfers linked across two accounts, receipts as attachments in core (S3), Rayna's viewer login, bank sync (Plaid or SimpleFIN), moving compute to ECS Fargate + ALB as an AWS learning step, then the Investments and Assets modules.
