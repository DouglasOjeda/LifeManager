# GitHub OIDC module

Lets the deploy workflow (`.github/workflows/deploy.yml`) act in AWS without any AWS keys stored in GitHub. It creates GitHub's identity provider in IAM and one role, `lifemanager-github-deploy`, that only this repo's `production` environment can assume and that can only deploy.

## What it builds

```
IAM OIDC provider  token.actions.githubusercontent.com   (audience sts.amazonaws.com)
        │ trusts tokens signed by GitHub Actions
        ▼
IAM role "lifemanager-github-deploy"   sessions last 1 hour
   trust: aud = sts.amazonaws.com
          sub = repo:DouglasOjeda@134354015/LifeManager@1497067583:environment:production   (StringEquals)
   inline policy "deploy":
     ECR      GetAuthorizationToken (*); push + DescribeImages on lifemanager-api only
     SSM      SendCommand on the app server + AWS-RunShellScript only; read command results
     S3       ListBucket on the web bucket; PutObject, DeleteObject on its objects
     CloudFront  CreateInvalidation on our distribution only
```

## Concepts

**OIDC (OpenID Connect).** Every GitHub Actions job can ask GitHub for a short lived token, signed by GitHub, that states facts about the job: which repo, which branch, which environment, which workflow. AWS can be told to trust GitHub as an identity provider. Then a job hands its token to AWS STS (`AssumeRoleWithWebIdentity`), AWS checks the signature against the keys GitHub publishes, checks the role's trust policy, and returns credentials for that role that expire after 1 hour. Nothing long lived exists anywhere, so there is nothing to leak or rotate. The old way, an IAM user's access key pasted into GitHub secrets, works forever for whoever copies it.

A job only gets a token if it has `permissions: id-token: write`. In `deploy.yml` only the `deploy-api` and `deploy-web` jobs have it.

**The trust policy `sub` condition.** The provider alone says "tokens from GitHub Actions are genuine". It says nothing about *whose* workflow it is: every repository on GitHub, including a stranger's, gets tokens from the same issuer with the same audience. So the role's trust policy must pin the token's `sub` (subject) claim. GitHub builds it like this:

| The job | Its `sub` |
| --- | --- |
| runs in an environment | `repo:DouglasOjeda@134354015/LifeManager@1497067583:environment:production` |
| no environment, on a branch | `repo:DouglasOjeda@134354015/LifeManager@1497067583:ref:refs/heads/some-branch` |
| no environment, on a pull request | `repo:DouglasOjeda@134354015/LifeManager@1497067583:pull_request` |

The numbers after `@` are the owner's and the repo's GitHub ids. They are there because the repo has **immutable subjects** turned on (`use_immutable_subject: true` in `gh api repos/DouglasOjeda/LifeManager/actions/oidc/customization/sub`). Without it, `sub` is just `repo:DouglasOjeda/LifeManager:...`. The ids make the trust safer: names can be reused, ids cannot. If this repo were deleted (or the account renamed) and someone else created `DouglasOjeda/LifeManager`, their repo would have a different id and could not assume the role. Ticket 018 first wrote the trust policy for the plain format, and the first real deploy failed with `Not authorized`; CloudTrail's `AssumeRoleWithWebIdentity` event shows the `sub` GitHub really sent, under `userIdentity.userName`. Check there first if this ever breaks again.

Our trust policy allows exactly the first line, with `StringEquals`. The classic mistakes, each of which has opened real AWS accounts to the world:

- No `sub` condition at all, or only checking `aud`: any GitHub repo can assume the role.
- `StringLike` with a wildcard such as `repo:*` or `repo:DouglasOjeda/*`: any repo, or any of your repos.
- Wrong case or wrong format. IAM compares case sensitively and GitHub sends the names as shown on GitHub (`DouglasOjeda`, `LifeManager`). A mismatch does not open anything, it just makes every deploy fail with `Not authorized to perform sts:AssumeRoleWithWebIdentity`.

The module's variables reject wildcards, and `terraform output github_deploy_allowed_sub` prints the one value the role accepts.

**The `production` environment.** An environment is a named deploy target in the repo settings (Settings → Environments). A job that says `environment: production` is a deployment to it, and its token's `sub` names it. Two things make this the gate:

- **Deployment branches.** The environment is set to allow only `main`. A job on any other branch that asks for `production` is stopped by GitHub before it runs, so it never gets a token with the production `sub`. This matters because `workflow_dispatch` can run the workflow file from any branch.
- **Approval, later.** Required reviewers can be added to the environment, and then every deploy waits for a click. Not turned on now; with one developer it would only slow down every merge.

Pull requests from forks never get `id-token: write`, and their jobs would carry the `pull_request` sub anyway.

**Least privilege.** The role can push one image repository, run a command on one instance through one AWS owned document, write one bucket and invalidate one distribution. A few actions (`ecr:GetAuthorizationToken`, `ssm:GetCommandInvocation`, `ssm:ListCommandInvocations`) do not support resource level permissions, so AWS requires `*` for them; they only log Docker in and read command results. `ecr:DescribeImages` is there so the workflow can skip the build when the sha is already pushed (tags are immutable). The role cannot read the DB secret, open a shell session, change IAM or touch Terraform state.

What it *can* do through SSM is run `deploy.sh`, which runs as root on the server. Anyone who can push to `main` can therefore run code on the server. That is the point of a deploy pipeline; it is why `main` is the only branch the environment allows.

## Not included

- **Terraform in CI.** Infra changes stay manual: Douglas runs `terraform plan` and `apply` on the laptop. Running `plan` on every PR is a later learning step and needs a second, read only role.
- **A staging environment** and **automated rollback**. Rollback is manual: `docs/runbooks/deploy.md`.

## Apply checklist

1. `cd infra/terraform/envs/prod && terraform plan`. Expect 3 to add (provider, role, policy). Check the trust policy in the plan: `sub` must be exactly `repo:DouglasOjeda@134354015/LifeManager@1497067583:environment:production` under `StringEquals`.
2. `terraform apply`.
3. Set up GitHub (the environment and the variables): `docs/runbooks/deploy.md`, "One time setup".

## If something changes

- **Repo renamed or moved to another owner:** the names in `sub` change (the ids do not), so change `github_repository` in `envs/prod/main.tf` and apply, or every deploy fails to assume the role. A transfer to another owner also changes `github_owner_id`.
- **Server replaced** (`terraform apply -replace=module.compute.aws_instance.app`): the instance ARN in the policy updates in the same apply, but `EC2_INSTANCE_ID` in GitHub must be updated by hand.
- **OIDC subject settings.** GitHub lets a repo change how `sub` is built (`gh api repos/DouglasOjeda/LifeManager/actions/oidc/customization/sub`). We use the default claim keys with immutable subjects on. If either is ever changed, the trust policy must change with it.

## Cost

Free. IAM, OIDC providers and STS cost nothing.
