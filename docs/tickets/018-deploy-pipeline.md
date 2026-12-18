# 018: Deploy pipeline: GitHub Actions with OIDC

**Depends on:** 005, 017
**Phase:** AWS

## Goal

Every merge to `main` that passes CI deploys the API (build image, push to ECR, run migrations, restart) and then the web app (upload to S3, invalidate CloudFront). No AWS keys stored in GitHub.

## Concepts to explain (`infra/terraform/modules/github_oidc/README.md` and the workflow file comments)

- **OIDC:** GitHub Actions can prove "I am a workflow in repo X running for environment Y" with a signed token. AWS trusts GitHub's identity provider and lets that workflow assume a role for 1 hour. Nothing long lived to leak.
- **Trust policy `sub` condition:** restricts which repo and environment can assume the role. Getting this wrong is the classic mistake that lets any GitHub repo in the world into your account, so it must be exact.
- **GitHub environment `production`:** a named target in repo settings. Later you can require manual approval before deploys.
- **Why migrations run before the new app starts, and why migrations must be backward compatible:** the old app keeps running for a few seconds after the migration.

## Scope

### Terraform `infra/terraform/modules/github_oidc/`

- `aws_iam_openid_connect_provider` for `https://token.actions.githubusercontent.com`, client id `sts.amazonaws.com`. (AWS no longer requires a real thumbprint for this provider, but the argument may still be needed by the provider version; check the docs.)
- `aws_iam_role` `lifemanager-github-deploy` with trust policy:
  - `token.actions.githubusercontent.com:aud` = `sts.amazonaws.com`
  - `token.actions.githubusercontent.com:sub` = `repo:DouglasOjeda/LifeManager:environment:production` (StringEquals, exact case as GitHub shows the repo).
- Inline policy, least privilege:
  - `ecr:GetAuthorizationToken` on `*`; push actions (`BatchCheckLayerAvailability`, `InitiateLayerUpload`, `UploadLayerPart`, `CompleteLayerUpload`, `PutImage`, `BatchGetImage`) on the repo ARN only.
  - `ssm:SendCommand` on the instance ARN and on `arn:aws:ssm:us-east-1::document/AWS-RunShellScript`; `ssm:GetCommandInvocation` and `ssm:ListCommandInvocations` on `*`.
  - `s3:ListBucket` on the web bucket; `s3:PutObject`, `s3:DeleteObject` on `bucket/*`.
  - `cloudfront:CreateInvalidation` on the distribution ARN.
- Output role ARN.

### Workflows

1. Make `.github/workflows/ci.yml` reusable by adding `workflow_call` to its triggers.
2. New `.github/workflows/deploy.yml`:
   ```yaml
   on:
     push: { branches: [main] }
     workflow_dispatch: {}
   concurrency: { group: deploy-prod, cancel-in-progress: false }
   permissions: { id-token: write, contents: read }
   jobs:
     ci:      { uses: ./.github/workflows/ci.yml }
     api:     needs ci, environment production
     web:     needs api, environment production
   ```
   - `api` job: `aws-actions/configure-aws-credentials` with `role-to-assume: ${{ vars.AWS_DEPLOY_ROLE_ARN }}`, region us-east-1. `aws-actions/amazon-ecr-login`. `docker/setup-buildx-action`. `docker/build-push-action` with `platforms: linux/arm64`, context `api`, tags `<repo>:${{ github.sha }}`, GitHub Actions layer cache. Then `aws ssm send-command --document-name AWS-RunShellScript --instance-ids $INSTANCE_ID --parameters commands=["sudo /opt/lifemanager/deploy.sh ${{ github.sha }}"]`, then poll `get-command-invocation` until done (or use `aws ssm wait command-executed`), print stdout/stderr, fail the job if the status is not `Success`.
   - `web` job: `npm ci && npm run build`. Then:
     - `aws s3 sync web/dist s3://$BUCKET --delete --exclude index.html --exclude sw.js --exclude registerSW.js --exclude manifest.webmanifest --cache-control "public,max-age=31536000,immutable"`
     - upload those four files with `--cache-control "no-cache"`.
     - `aws cloudfront create-invalidation --paths /index.html /sw.js /registerSW.js /manifest.webmanifest`.
3. Non secret config as GitHub **variables** (not secrets): `AWS_DEPLOY_ROLE_ARN`, `ECR_REPOSITORY_URL`, `EC2_INSTANCE_ID`, `WEB_BUCKET`, `CLOUDFRONT_DISTRIBUTION_ID`. Document how to set them from `terraform output`.
4. Terraform is NOT applied in CI. Infra changes stay manual for now (note in README; automating plan on PR is a later learning step).

## Notes from earlier tickets

- From 005: `ci.yml` has `concurrency: group: ci-${{ github.head_ref || github.ref }}` with `cancel-in-progress: true`. In a workflow called with `workflow_call`, the `github` context is the caller's, so on a push to `main` the standalone CI run (it also triggers on `push` to `main`) and the CI run nested in `deploy.yml` land in the same group `ci-refs/heads/main` and cancel each other, which would cancel the deploy. Fix it here: either drop the `push: main` trigger from `ci.yml` (the deploy runs CI anyway), or put `${{ github.workflow }}` in the group. Also give `deploy.yml` its own concurrency group with `cancel-in-progress: false`, so a second merge never kills a deploy halfway through migrations.
- From 005: `ci.yml` sets top level `permissions: contents: read`. The deploy jobs need `id-token: write` on their own job; a called workflow cannot get more permissions than its caller grants.
- From 016: root outputs `instance_id` and `ecr_repository_url` exist for the GitHub variables. The OIDC policy also needs the repo ARN and the instance ARN; add `aws_ecr_repository.api.arn` and `aws_instance.app.arn` as outputs of `modules/compute` (they are not there yet).
- From 016: `deploy.sh` is `/opt/lifemanager/deploy.sh <tag>`. `AWS-RunShellScript` runs as root, so `sudo` is harmless. It accepts tags of letters, digits, `_ . -` up to 128 chars (a full 40 char sha is fine), prints progress with a `deploy:` prefix, and on failure exits non zero after printing the app's last log lines and the rollback command.
- From 016: ECR tags are immutable. Re running the deploy for the same sha (a retried workflow or `workflow_dispatch`) fails at push with "tag already exists". Skip the build and push when the tag is already there (`aws ecr describe-images --repository-name lifemanager-api --image-ids imageTag=$SHA`) and go straight to the SSM deploy.
- From 016: replacing the instance (`terraform apply -replace=module.compute.aws_instance.app`) changes its id, so `EC2_INSTANCE_ID` must be updated. Document that next to the variables.
- From 017: root outputs `web_bucket` and `cloudfront_distribution_id` exist for the GitHub variables. The OIDC policy also needs the bucket ARN and the distribution ARN; add `aws_s3_bucket.web.arn` and `aws_cloudfront_distribution.web.arn` as outputs of `modules/frontend` (they are not there yet).
- From 017: invalidating `/index.html` covers every app route. The `spa-rewrite` function turns `/budget` and friends into `/index.html` before the cache lookup, so the edge only ever caches them under `/index.html`. No `/*` invalidation needed.
- From 017: `no-cache` works with the managed `CachingOptimized` policy. Its minimum TTL is 1 second, so the edge keeps those four files for at most a second, and the invalidation clears them anyway. The hashed files in `assets/` keep the one year `immutable` header.

## Out of scope

Rollback automation (document the manual rollback: run `deploy.sh <previous sha>`), staging environment, Terraform in CI.

## Acceptance criteria

- [ ] `fmt`, `validate` pass. Trust policy `sub` reviewed for exact repo and environment.
- [ ] A push to `main` runs CI, then api, then web, all green.
- [ ] A workflow from a different branch without the `production` environment cannot assume the role (show the failure from a test run or explain why it cannot).
- [ ] After deploy, `https://app.<domain>/api/v1/health` is ok and the new web build is live (check the JS file hash changed).
- [ ] Rollback steps documented in `docs/runbooks/deploy.md`.
