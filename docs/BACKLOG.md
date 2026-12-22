# Backlog

Things worth doing later that no ticket covers yet: gaps found along the way, cleanups, ideas. Nothing here is planned or promised. When an item gets planned, turn it into a ticket in `docs/tickets/` and delete it here.

Bigger product features for the next iteration are listed under "Iteration 2 candidates" in `docs/tickets/README.md`. If a finding belongs to a ticket that already exists, put it in that ticket's "Notes from earlier tickets" instead.

Each item says what the gap is, why it matters, and roughly what the fix is, so it can be picked up cold.

## Ops

### Old API images pile up on the server

**Found in:** ticket 029 review.

Every deploy pulls a new API image tagged with its git sha (`deploy.sh`), and nothing ever removes the old ones. `docker image prune -f` in `backup.sh` does not help, because it only removes untagged (dangling) images. At about 11 MB per image that is roughly 1 GB per 100 deploys on a 20 GB disk, and no alarm watches disk space.

Not urgent: at the current pace it takes years to matter. Fix: at the end of a successful `deploy.sh`, remove `lifemanager-api` images except the running tag and the previous one or two, for example by listing `docker images <repo> --format '{{.Tag}}'` and `docker rmi` the rest. Keep at least one previous tag on the server so a rollback does not have to pull. Roll out with `push-host-config.sh`.

### No alarm if the weekly backup never runs

**Found in:** ticket 029.

The `lifemanager-job-failed` alarm fires when `backup.sh` runs and fails. If the timer itself stops firing (a broken unit, a server replaced and set up wrong), there are no log lines at all, so nothing alarms. A CloudWatch alarm cannot easily look back 8 days for a missing weekly "backup finished" line.

Fix options: a scheduled Lambda or EventBridge rule that checks the newest object under `s3://lifemanager-backups-<account id>/pg_dump/` and alerts through SNS if it is older than 8 days; or a quick look at `aws s3 ls` once a month (cheaper, needs remembering).

### Instance role can read every SSM parameter

**Found in:** ticket 016 review, left out of ticket 029.

`AmazonSSMManagedInstanceCore` grants `ssm:GetParameter(s)` on `*`, so the scoped statement in `modules/compute/iam.tf` narrows nothing. Fix: replace the managed policy with a customer managed copy without those two actions (keep the `ssmmessages:*`, `ec2messages:*` and `ssm:UpdateInstanceInformation` style actions), then check that `start-session`, `send-command` and `deploy.sh` still work. Low risk while this app is alone in the account, and a mistake breaks shell access and deploys, so do it carefully. Details in `infra/terraform/modules/compute/README.md`.
