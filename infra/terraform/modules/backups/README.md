# Backups module

A private S3 bucket for a weekly logical backup of the database, and the instance's permission to write to it. The backup job itself lives on the server (`compute/templates/backup.sh`, run by `lifemanager-backup.timer`). Added in ticket 029.

## What it builds

```
S3 bucket "lifemanager-backups-<account id>"
│  private (public access block, ACLs off), TLS only, SSE-S3, versioning
│  lifecycle: Glacier Instant Retrieval after 30 days, deleted after 365,
│             old versions removed 30 days after they stop being current
└── pg_dump/YYYY-MM-DD.dump    one per week, pg_dump --format=custom

IAM: the instance role may s3:PutObject on pg_dump/* (no list, read or delete)
SSM: /lifemanager/prod/backup_bucket = the bucket name (backup.sh reads it)
```

## Concepts

**RDS backups vs a separate dump.** RDS already takes a daily snapshot and keeps 7 days of point in time restore (`modules/database`). Those are good for "undo the last few days", but they live in the same account, are tied to the instance, and are deleted with it after the retention window (only the final snapshot stays). A weekly `pg_dump` to S3 is a second, independent copy: a plain file you can download and restore anywhere, including the local docker Postgres, with no RDS involved. If the instance, its snapshots, or the whole RDS setup were lost, the dumps are still here.

**pg_dump custom format.** `--format=custom` writes a compressed archive that `pg_restore` reads. It can restore everything or pick single tables, and `--no-owner` makes it work on a database with different user names (like the local one). A dump is consistent: it sees the database as of the moment it started, even while the app writes.

**Versioning.** Overwriting or deleting an object keeps the old version. The instance can only add files, so even something holding its credentials cannot destroy a backup: an overwrite just adds a version.

**Glacier Instant Retrieval.** A cheaper storage class (about $0.004 per GB month instead of $0.023) that still downloads in milliseconds, with a small retrieval fee per GB. It bills at least 128 KB per object and 90 days, which does not matter here.

## Settings

| Setting | Value | Why |
| --- | --- | --- |
| Encryption | SSE-S3 (AES256) | Free and needs no KMS permissions on the instance |
| Versioning | on | See above |
| Transition | Glacier IR after 30 days | Recent dumps stay in Standard for quick restores |
| Expiration | 365 days | A year of weekly dumps |
| Old versions | deleted 30 days after replaced | They only exist after an overwrite or delete |
| Instance access | `s3:PutObject` on `pg_dump/*` | Restores use your own SSO role, not the server |

## Cost

At a few MB per dump: well under $0.10 a month for a year of weekly dumps.
