# 015: Terraform: RDS Postgres and Secrets Manager

**Depends on:** 014
**Phase:** AWS

## Goal

A managed Postgres database in the private subnets, with its password generated and stored by AWS in Secrets Manager, and the Go app able to read that secret.

## Concepts to explain (`infra/terraform/modules/database/README.md`)

- **RDS:** AWS runs Postgres for you: patches, backups, disk. You pay per hour for the instance plus storage.
- **DB subnet group:** tells RDS which subnets it may live in (our two private ones).
- **Not publicly accessible:** the DB gets no public IP. Only the app server can reach it (security group from 014). You cannot connect from your laptop directly; use an SSM port forward through the EC2 instance (document the command).
- **Managed master password:** `manage_master_user_password = true` makes RDS generate the password and store it in Secrets Manager. Nobody types it, it never lands in Terraform state, and RDS rotates it every 7 days by default.
- **Backups:** automated daily snapshots kept 7 days, point in time restore within that window.
- **Deletion protection:** Terraform and the console refuse to delete the DB until you turn it off. Protects against a bad `apply`.

## Scope

### Terraform `infra/terraform/modules/database/`

- `aws_db_subnet_group` with the private subnets.
- `aws_db_parameter_group` family `postgres17`, set `rds.force_ssl = 1` (explicit, even though recent versions default to it).
- `aws_db_instance`:
  - engine `postgres`, engine_version `17` (major only so minor upgrades apply), `auto_minor_version_upgrade = true`
  - `instance_class = var.instance_class` default `db.t4g.micro`
  - `allocated_storage = 20`, `max_allocated_storage = 50`, `storage_type = "gp3"`, `storage_encrypted = true`
  - `db_name = "lifemanager"`, `username = "lifemanager_admin"`, `manage_master_user_password = true`
  - `multi_az = false`, `publicly_accessible = false`, `vpc_security_group_ids = [db sg]`
  - `backup_retention_period = 7`, `backup_window` and `maintenance_window` at night US Central time (convert to UTC)
  - `deletion_protection = true`, `skip_final_snapshot = false`, `final_snapshot_identifier = "lifemanager-final"`
  - `performance_insights_enabled = false` (cost), `copy_tags_to_snapshot = true`
- Outputs: endpoint address, port, db name, `master_user_secret[0].secret_arn`.
- Wire into `envs/prod`.

### Go app: read DB credentials from Secrets Manager

Add to `internal/platform/config` and `internal/platform/db`:

- New env vars: `DB_SECRET_ARN`, `DB_HOST`, `DB_PORT` (5432), `DB_NAME`. If `DB_SECRET_ARN` is set, ignore `DATABASE_URL` and build the connection from these plus the secret. Otherwise use `DATABASE_URL` (local dev unchanged).
- The RDS secret JSON looks like `{"username":"...","password":"..."}`.
- Because RDS rotates the password, do NOT read it once at startup. Use `pgxpool.Config.BeforeConnect` to set `User` and `Password` from a small cache that refetches the secret when older than 5 minutes, and immediately after a connection fails with an auth error (SQLSTATE `28P01`). This way rotation causes at most a brief blip.
- `sslmode=require` when connecting to RDS. (`verify-full` with the RDS CA bundle is better; do it if easy by embedding the `us-east-1` bundle from AWS, otherwise note it as follow up.)
- Use `github.com/aws/aws-sdk-go-v2/service/secretsmanager` with the default credential chain (the EC2 instance role from 016).
- Unit test the cache logic with a fake fetcher interface.
- `cmd/server migrate` and `lmctl` use the same connection code.

## Shortcut to note honestly

The app connects as the RDS master user. Proper practice is a separate least privilege app role. It is acceptable for a two user personal app in iteration 1; add a ticket in iteration 2 to create an `app` role via migration and a second secret.

## Notes from earlier tickets

- From 014: use `module.network.private_subnet_ids` for the DB subnet group and `module.network.db_security_group_id` for `vpc_security_group_ids`. The db group already allows 5432 from the app group and has no outbound rules, so do not add rules to it here.
- From 014: `envs/prod` already looks up the hosted zone (`data.aws_route53_zone.main`) and has the S3 backend and provider lock file (darwin_arm64 and linux_amd64). Adding a provider (for example `random`) means running `terraform providers lock -platform=darwin_arm64 -platform=linux_amd64` again so CI can init.

## Out of scope

Read replicas, Multi AZ, RDS Proxy, IAM database auth.

## Acceptance criteria

- [ ] `fmt`, `validate` pass. `plan` shows the subnet group, parameter group, instance and a secret managed by RDS.
- [ ] After apply: instance is "Available", not publicly accessible, secret exists.
- [ ] Go unit tests for the credential cache pass; local dev with `DATABASE_URL` still works unchanged.
- [ ] Module README includes the SSM port forward command for later debugging:
  `aws ssm start-session --target <instance id> --document-name AWS-StartPortForwardingSessionToRemoteHost --parameters host=<rds endpoint>,portNumber=5432,localPortNumber=15432`

## Cost note

db.t4g.micro + 20 GB gp3 is roughly $13 to $16/month. Check current pricing.
