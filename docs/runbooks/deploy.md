# Runbook: deploys

Every merge to `main` deploys itself: `.github/workflows/deploy.yml` runs CI, then the API, then the web app. This page covers the one time GitHub setup, what a deploy does, how to watch it, and how to roll back.

## One time setup

Prerequisite: `terraform apply` in `infra/terraform/envs/prod` with the `github_oidc` module (ticket 018). See `infra/terraform/modules/github_oidc/README.md` for what it creates.

### 1. The `production` environment

GitHub → the repo → **Settings → Environments → New environment** → name `production` (exact, lowercase).

- **Deployment branches and tags** → **Selected branches and tags** → add rule `main`. This is what stops a workflow on any other branch from running in `production`, and so from assuming the deploy role.
- Leave required reviewers off for now. Turning them on later makes every deploy wait for an approval click.

Or from the terminal:

```
gh api -X PUT repos/DouglasOjeda/LifeManager/environments/production \
  --input - <<'EOF'
{"deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}
EOF
gh api -X POST repos/DouglasOjeda/LifeManager/environments/production/deployment-branch-policies \
  -f name=main -f type=branch
```

### 2. Repository variables

These are **variables**, not secrets: an ARN, a bucket name or an instance id gives nobody access to anything, and variables show up readable in the logs, which helps debugging. The only credential is the 1 hour OIDC session, which is never stored.

| Variable | From `terraform output` |
| --- | --- |
| `AWS_DEPLOY_ROLE_ARN` | `github_deploy_role_arn` |
| `ECR_REPOSITORY_URL` | `ecr_repository_url` |
| `EC2_INSTANCE_ID` | `instance_id` |
| `WEB_BUCKET` | `web_bucket` |
| `CLOUDFRONT_DISTRIBUTION_ID` | `cloudfront_distribution_id` |

Set them all at once (Settings → Secrets and variables → Actions → Variables shows them afterwards):

```
cd infra/terraform/envs/prod
gh variable set AWS_DEPLOY_ROLE_ARN        --body "$(terraform output -raw github_deploy_role_arn)"
gh variable set ECR_REPOSITORY_URL         --body "$(terraform output -raw ecr_repository_url)"
gh variable set EC2_INSTANCE_ID            --body "$(terraform output -raw instance_id)"
gh variable set WEB_BUCKET                 --body "$(terraform output -raw web_bucket)"
gh variable set CLOUDFRONT_DISTRIBUTION_ID --body "$(terraform output -raw cloudfront_distribution_id)"
gh variable list
```

**When the server is replaced** (`terraform apply -replace=module.compute.aws_instance.app`), its instance id changes. Run the `EC2_INSTANCE_ID` line again, or the next deploy fails at the SSM step with `InvalidInstanceId`. Then deploy (below), because a new server runs no API until `deploy.sh` has run once.

## What a deploy does

```
push to main
  └─ ci            the same checks as on a pull request (ci.yml, called as a reusable workflow)
      └─ deploy-api   assume lifemanager-github-deploy (OIDC)
      │               build the API image for linux/arm64, push <repo>:<git sha>   (skipped if that sha is already in ECR)
      │               SSM → sudo /opt/lifemanager/deploy.sh <sha> on the server:
      │                   env file from Parameter Store, docker pull, migrate, restart, health check
      └─ deploy-web   npm ci && npm run build
                      assets/* → S3, cached for a year (hashed names)
                      index.html, sw.js, registerSW.js, manifest.webmanifest, icons → S3, no-cache
                      invalidate those four paths in CloudFront
                      delete files from older builds
```

- **One at a time.** Deploys share the concurrency group `deploy-prod` and never cancel each other. A merge during a deploy waits; if several pile up, only the newest waiting one runs, and it deploys the newest `main`.
- **API before web.** The new web build may call new endpoints, so the API goes first. If the API deploy fails, the `deploy-web` job does not run.
- **Migrations first, and backward compatible.** `deploy.sh` runs migrations with the new image *before* restarting the app. If a migration fails, it stops there and the old app keeps running untouched. If it succeeds, the old app still serves requests for a few seconds against the new schema, so every migration must work with the code before it: add a nullable column or a new table, deploy, and only drop or rename the old thing in a later deploy. Never rename or drop a column the running code uses in the same deploy.
- **Terraform does not run here.** Infra changes stay manual on the laptop.

## Watching a deploy

GitHub → **Actions → Deploy**, or `gh run watch`. In the `deploy-api` job, the "Deploy on the server (SSM)" step prints everything `deploy.sh` printed (lines start with `deploy:`), including the last 50 app log lines if the health check failed.

After a deploy:

```
curl -s https://app.rouglifemanager.com/api/v1/health      # {"status":"ok"}
curl -s https://app.rouglifemanager.com/ | grep -o 'assets/index-[^"]*\.js'
# the JS file name changes whenever the web code changed
```

Which API image is live: `aws ssm start-session --profile lifemanager --target <instance id>`, then `cat /opt/lifemanager/current_tag` (it is the git sha; use `sudo` if a deploy from before ticket 029 left it root only).

**Redeploy by hand:** Actions → Deploy → **Run workflow** (branch `main`), or `gh workflow run deploy.yml --ref main`. The image is already in ECR, so it skips the build.

## Rollback

There is no automatic rollback. Pick the previous good sha (`git log --oneline main`, or the "restarting the app (<old> -> <new>)" line in the failed deploy's output) and choose:

### API

Run `deploy.sh` with the old sha on the server. ECR keeps the last 15 images; `aws ecr describe-images --profile lifemanager --repository-name lifemanager-api --query 'sort_by(imageDetails,&imagePushedAt)[].imageTags[0]'` lists them, newest last.

```
aws ssm start-session --profile lifemanager --target $(cd infra/terraform/envs/prod && terraform output -raw instance_id)
sudo /opt/lifemanager/deploy.sh <previous sha>
```

`deploy.sh` runs migrations first. Rolling back the code does **not** undo migrations (goose only goes forward here), which is fine as long as every migration was backward compatible, as above. If a migration itself was the problem, fix it forward with a new migration; never edit a merged one.

### Web

The quickest way is to deploy the old commit's build from the laptop:

```
git switch --detach <previous sha>
cd web && npm ci && npm run build
BUCKET=$(cd ../infra/terraform/envs/prod && terraform output -raw web_bucket)
DIST=$(cd ../infra/terraform/envs/prod && terraform output -raw cloudfront_distribution_id)
aws s3 sync dist/assets "s3://$BUCKET/assets" --profile lifemanager --cache-control "public,max-age=31536000,immutable"
aws s3 cp dist "s3://$BUCKET" --recursive --profile lifemanager --exclude "assets/*" --exclude manifest.webmanifest --cache-control no-cache
aws s3 cp dist/manifest.webmanifest "s3://$BUCKET/manifest.webmanifest" --profile lifemanager --cache-control no-cache --content-type application/manifest+json
aws cloudfront create-invalidation --profile lifemanager --distribution-id "$DIST" --paths /index.html /sw.js /registerSW.js /manifest.webmanifest
git switch main
```

Your SSO role can do all of this (the deploy role is only for GitHub). The installed iPhone app picks up the rolled back version the next time it is opened, like any deploy.

### Both, properly

Revert the bad commit on `main` (`git revert <sha>`, PR, merge). The pipeline deploys the result like any other merge. This is the right fix once the fire is out, because the next merge would otherwise deploy the bad code again.

## When a deploy fails

| Where | Message | Cause and fix |
| --- | --- | --- |
| Check repository variables | `Repository variable X is not set` | Set it (section 2). |
| Assume the deploy role | `Not authorized to perform sts:AssumeRoleWithWebIdentity` | The token's `sub` does not match the trust policy: the job did not run in `production`, the repo was renamed, or GitHub's subject format changed. `terraform output github_deploy_allowed_sub` shows what the role accepts; the failed `AssumeRoleWithWebIdentity` event in CloudTrail shows what GitHub sent (`userIdentity.userName`). |
| Job does not start | `Branch "x" is not allowed to deploy to production` | Expected: only `main` deploys. |
| Deploy on the server | `InvalidInstanceId` | The server was replaced. Update `EC2_INSTANCE_ID`. |
| Deploy on the server | status `Failed`, `deploy: FAILED: not healthy` | The new app did not start. Read the app log lines printed above it, then roll back the API. |
| Deploy on the server | status `Failed` during `running migrations` | The migration failed and the old app is still running. Fix forward with a new migration. |
| Build and push | `tag invalid: The image tag ... already exists` | Should not happen (the workflow checks first). Re-run the job. |
