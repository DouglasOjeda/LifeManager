# Database module

Postgres 17 on RDS in the private subnets, with the password generated, stored and rotated by AWS in Secrets Manager. Three resources: a DB subnet group, a parameter group and the instance. RDS creates the secret itself.

## What it builds

```
VPC
├── private subnet us-east-1a ─┐
├── private subnet us-east-1b ─┴─ DB subnet group "lifemanager"
│                                    │
│                                    ▼
│                          RDS instance "lifemanager"
│                          Postgres 17, db.t4g.micro, 20 GB gp3 (grows to 50)
│                          security group "db": 5432 from "app" only
│                          parameter group "lifemanager-postgres17" (rds.force_ssl = 1)
│
Secrets Manager: rds!db-...   {"username":"lifemanager_admin","password":"..."}
                              created and rotated by RDS
```

## Concepts

**RDS.** AWS runs Postgres for you: it installs it, patches it, takes backups and manages the disk. You pay per hour for the instance plus per GB of storage, whether or not anyone uses the app.

**DB subnet group.** The list of subnets RDS may put the instance in. RDS insists on at least two Availability Zones even for a single instance, so a later Multi AZ switch has somewhere to go. Ours are the two private subnets from the network module.

**Not publicly accessible.** The instance gets no public IP, and its subnets have no route to the internet. On top of that, the `db` security group only accepts 5432 from members of the `app` group. So the only thing that can reach Postgres is the EC2 instance (ticket 016). You cannot connect from your laptop directly; see "Connecting from your laptop" below.

**Parameter group.** The Postgres server settings (`postgresql.conf`). RDS has defaults; a custom group lets us change one. We set `rds.force_ssl = 1` so the server refuses unencrypted connections. Postgres 15 and later on RDS already default to 1, but writing it down means nobody has to remember that. Its `apply_method` is `pending-reboot` because RDS reports the engine default that way; with `immediate` every plan showed a change that never settled. The value is 1 either way, so nothing waits for a reboot.

**Managed master password.** `manage_master_user_password = true` makes RDS generate the master password and keep it in a Secrets Manager secret that RDS owns. Nobody types it, it never appears in Terraform state or in the repo, and RDS rotates it every 7 days. The app reads the secret when it opens a connection, never once at startup (see "How the app connects").

**Backups.** RDS takes a daily automated snapshot during the backup window and keeps 7 days of them, plus the transaction logs in between. That allows a point in time restore to any second in the last 7 days (into a new instance). Automated backups are deleted with the instance, which is why a final snapshot is also taken on delete. Ticket 029 adds an independent weekly `pg_dump` to S3 (`modules/backups`). Restore steps for both are in `docs/runbooks/operations.md`, "Restore from backup".

**Deletion protection.** With `deletion_protection = true` both Terraform and the console refuse to delete the instance. A bad `apply` that would destroy or replace it fails instead. To really delete it: set it to `false`, apply, then remove the module and apply again. RDS then takes a last snapshot named `lifemanager-final`. The name is fixed, so if a snapshot with that name is still there from an earlier delete, the next delete fails until the old snapshot is deleted or renamed.

**Maintenance window.** When RDS may apply minor version upgrades and patches, which restart Postgres for a minute or so. `engine_version = "17"` (major only) with `auto_minor_version_upgrade = true` means 17.x minor releases arrive by themselves in this window. A major upgrade (to 18) only happens when we change the version here.

## Settings

| Setting | Value | Why |
| --- | --- | --- |
| Engine | Postgres 17, minor upgrades automatic | Same major as local docker compose |
| Instance | `db.t4g.micro` (`instance_class` input) | 2 vCPU burstable, 1 GB RAM, Graviton. Plenty for two users |
| Storage | 20 GB gp3, autoscaling to 50 GB, encrypted | A full disk grows instead of taking the app down |
| Multi AZ | off | A standby doubles the cost. A rare short outage is fine here |
| Backups | 7 days, window 08:00 to 08:30 UTC | 2:00 am Central standard time (3:00 am in daylight time) |
| Maintenance | Sunday 09:00 to 10:00 UTC | 3:00 am Central standard time (4:00 am in daylight time) |
| Deletion | protected, final snapshot `lifemanager-final` | See above |
| Performance Insights | off | Costs extra past the free tier, not needed at this size |
| TLS CA | `rds-ca-rsa2048-g1` | RDS default for new instances, valid until 2061. The app checks against it (see below) |

## How the app connects

Prod sets these instead of `DATABASE_URL` (ticket 016 writes them into the app's env file):

| Variable | From |
| --- | --- |
| `DB_SECRET_ARN` | `terraform output db_secret_arn` |
| `DB_HOST` | `terraform output db_address` |
| `DB_PORT` | `terraform output db_port` (default 5432) |
| `DB_NAME` | `terraform output db_name` |

When `DB_SECRET_ARN` is set, `api/internal/platform/db`:

1. Reads the secret with the AWS SDK using the default credential chain (the EC2 instance role from 016). The region comes from the ARN.
2. Keeps the username and password in a small cache. Every new pool connection asks the cache. The cache refetches when its copy is older than 5 minutes, and right after Postgres rejects a password (SQLSTATE `28P01`), which is what happens after a rotation. A rotation therefore costs at most one failed connection attempt, not an outage.
3. Connects with `sslmode=verify-full`: encrypted, and the server's certificate must match `DB_HOST` and be signed by one of the RDS us-east-1 root CAs embedded in the binary (`api/internal/platform/db/certs/`).

The server, `server migrate` and `lmctl` all use this same code. Locally nothing changes: without `DB_SECRET_ARN`, `DATABASE_URL` is used as before.

**Shortcut, on purpose.** The app connects as the RDS master user. Proper practice is a separate least privilege `app` role with its own secret. That is fine for a two user personal app in iteration 1 and is listed under "Iteration 2 candidates" in `docs/tickets/README.md`.

## Connecting from your laptop

The database only accepts connections from the app server, so tunnel through it with SSM (needs the EC2 instance from ticket 016 and the Session Manager plugin for the AWS CLI: `brew install --cask session-manager-plugin`).

1. Find the instance id and the endpoint:
   ```
   cd infra/terraform/envs/prod
   terraform output db_address
   aws ec2 describe-instances --profile lifemanager \
     --filters Name=tag:Name,Values=lifemanager-app Name=instance-state-name,Values=running \
     --query 'Reservations[].Instances[].InstanceId' --output text
   ```
2. Open the tunnel (leave it running):
   ```
   aws ssm start-session --profile lifemanager --target <instance id> --document-name AWS-StartPortForwardingSessionToRemoteHost --parameters host=<rds endpoint>,portNumber=5432,localPortNumber=15432
   ```
3. In another terminal, read the current password and connect:
   ```
   export PGPASSWORD=$(aws secretsmanager get-secret-value --profile lifemanager \
     --secret-id "$(terraform output -raw db_secret_arn)" \
     --query SecretString --output text | jq -r .password)
   psql "host=localhost port=15432 dbname=lifemanager user=lifemanager_admin sslmode=require"
   ```
   `sslmode=require` rather than `verify-full` here, because the certificate names the RDS hostname and you are connecting to `localhost`.

The password rotates every 7 days, so read it fresh each time instead of saving it.

## Checking it after apply

```
aws rds describe-db-instances --profile lifemanager --db-instance-identifier lifemanager \
  --query 'DBInstances[0].[DBInstanceStatus,PubliclyAccessible,MasterUserSecret.SecretStatus]'
```

Expect `available`, `false`, `active`. Creating the instance takes about 10 minutes.

## Inputs

| Name | Default | Notes |
| --- | --- | --- |
| `name` | `lifemanager` | Instance identifier, subnet group name, parameter group prefix, final snapshot prefix |
| `private_subnet_ids` | (required) | At least two, in different AZs |
| `db_security_group_id` | (required) | Rules live in the network module; this module adds none |
| `instance_class` | `db.t4g.micro` | |

## Outputs

`address`, `port`, `db_name`, `master_user_secret_arn`. `envs/prod` re-exports them as `db_address`, `db_port`, `db_name`, `db_secret_arn`.

## Cost

About $14 a month (AWS Pricing API, us-east-1, checked 2026-12-18): `db.t4g.micro` Single AZ Postgres at $0.016 an hour ($11.68 a month) plus 20 GB of gp3 at $0.115 per GB month ($2.30). gp3 includes baseline IOPS and throughput at this size, so those line items stay at zero. Backups up to the size of the database are free. The secret costs $0.40 a month plus $0.05 per 10,000 reads; with a 5 minute cache that is well under a dollar. Prices change, so check again before a big change.

## Not here

- **Multi AZ, read replicas.** More cost for availability two users do not need.
- **RDS Proxy.** Pools connections and handles rotation for you; costs more than the instance.
- **IAM database auth.** Log in with short lived IAM tokens instead of a password. A good learning item later.
- **Log exports to CloudWatch.** Postgres's own logs stay in RDS (console: the instance → Logs & events). Ticket 029 added storage and CPU alarms (`modules/monitoring`).
