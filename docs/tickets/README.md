# Iteration 1: Budget module

Goal: a budget app on Douglas's iPhone (installed PWA), hosted on AWS, where he logs expenses by hand in a few taps, plans the year by category, and sees each month against the plan with drill down to every expense.

Read `docs/ARCHITECTURE.md`, `docs/DESIGN.md` and `CLAUDE.md` before any ticket.

## How to use these tickets

- Do them in order. Each one is about one PR.
- Each ticket lists its dependencies. Do not start a ticket until those are merged.
- Tickets marked **[manual]** have steps only Douglas can do (AWS console, buying a domain, running `terraform apply`). Claude Code writes the code and the instructions; Douglas runs the steps.
- Tick the box here in the same PR that finishes the ticket.

## Phases

1. **Foundation (001 to 005):** repo, local DB, empty API and web app, CI. After this, `make dev` shows a page.
2. **Core (006 to 012):** users, households, login, accounts, categories. After this, you can log in locally and set up accounts and subcategories.
3. **AWS (013 to 019):** Terraform for everything, deploy pipeline, first real deploy. After this, the app (login, accounts, categories) is live on your phone.
4. **Budget (020 to 028):** expenses, quick add, yearly plan, month screen with drill down, recurring, year view. Each one deploys on merge.
5. **Hardening (029):** backups, logs, alarms.

## Tickets

| # | Ticket | Depends on | Done |
| --- | --- | --- | --- |
| 001 | [Repo scaffold and tooling](001-repo-scaffold.md) | none | [x] |
| 002 | [Local Postgres, migrations and sqlc](002-local-postgres-migrations-sqlc.md) | 001 | [x] |
| 003 | [Go API skeleton](003-api-skeleton.md) | 002 | [x] |
| 004 | [React PWA shell with module registry](004-web-pwa-shell.md) | 001 | [x] |
| 005 | [CI checks in GitHub Actions](005-ci-checks.md) | 003, 004 | [x] |
| 006 | [Core schema: users, households, sessions](006-core-schema.md) | 003 | [x] |
| 007 | [Auth API: login, logout, me, sessions](007-auth-api.md) | 006 | [x] |
| 008 | [lmctl admin CLI](008-lmctl-admin-cli.md) | 007 | [x] |
| 009 | [Login screen and protected routes](009-auth-ui.md) | 004, 007 | [x] |
| 010 | [Accounts API (labels only)](010-accounts-api.md) | 007 | [x] |
| 011 | [Categories API: fixed parents, user subcategories](011-categories-api.md) | 007 | [x] |
| 012 | [Accounts and categories settings UI](012-accounts-categories-ui.md) | 009, 010, 011 | [x] |
| 013 | [AWS bootstrap: account, billing alarm, state bucket, domain](013-aws-bootstrap.md) **[manual]** | none (can start any time) | [x] |
| 014 | [Terraform: network (VPC, subnets, security groups)](014-terraform-network.md) | 013 | [x] |
| 015 | [Terraform: RDS Postgres and Secrets Manager](015-terraform-database.md) | 014 | [x] |
| 016 | [Terraform: ECR, EC2, Caddy, IAM](016-terraform-compute.md) | 015 | [x] |
| 017 | [Terraform: S3 + CloudFront for the web app](017-terraform-frontend.md) | 016 | [x] |
| 018 | [Deploy pipeline: GitHub Actions with OIDC](018-deploy-pipeline.md) | 005, 017 | [x] |
| 019 | [First production deploy and iPhone install](019-first-deploy.md) **[manual]** | 012, 018 | [x] |
| 020 | [Expenses and income API](020-expenses-api.md) | 010, 011 | [x] |
| 021 | [Quick add, expense detail and edit UI](021-quick-add-ui.md) | 012, 020 | [x] |
| 022 | [Yearly plan API](022-plan-api.md) | 020 | [x] |
| 023 | [Plan editor UI](023-plan-ui.md) | 021, 022 | [x] |
| 024 | [Month overview API](024-month-overview-api.md) | 022 | [x] |
| 025 | [Month screen and drill down UI](025-month-ui.md) | 021, 024 | [x] |
| 026 | [Recurring expenses API](026-recurring-api.md) | 024 | [x] |
| 027 | [Recurring expenses UI](027-recurring-ui.md) | 025, 026 | [x] |
| 028 | [Year view](028-year-view.md) | 025 | [x] |
| 029 | [Ops hardening: backups, logs, alarms](029-ops-hardening.md) | 019 | [ ] |

013 is independent of the app tickets. Douglas can do it in parallel with 001 to 012 so AWS is ready when the code is.

## Iteration 2 candidates (not planned yet)

Real account balances with transfers (fixes the credit card payment double count), weekly/biweekly recurring for paychecks, quick add from an iPhone Shortcut, receipts as photos, search, category charts over time, Rayna's viewer login, CSV export, a least privilege DB role, a customer managed copy of `AmazonSSMManagedInstanceCore` without parameter reads (from 029), moving compute to ECS Fargate + ALB as an AWS learning step, then the Investments and Assets modules.
