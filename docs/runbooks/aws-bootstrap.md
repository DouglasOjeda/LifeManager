# Runbook: AWS bootstrap

One time setup that makes the AWS account safe and ready for Terraform. Do the steps in order. Steps 1 to 6 are clicks in the AWS console, Porkbun and your terminal. Step 7 runs Terraform, and step 8 points the domain at AWS.

When it's done you have: root locked away with MFA, a daily SSO login, a billing alarm, the Terraform state bucket, and the domain's DNS in Route 53.

## Concepts

**Root user vs IAM Identity Center user.** The root user is the email and password you signed up with. It can do anything, including closing the account and changing billing, and no permission can restrict it. So you protect it with MFA, never create access keys for it, and only use it for the few tasks that require it. For daily work you use IAM Identity Center (the service formerly called AWS SSO). You sign in through a browser with MFA, and the CLI gets temporary credentials that expire after a few hours. Nothing permanent sits on your laptop for someone to steal.

**Region.** We use `us-east-1` (N. Virginia) for everything. CloudFront, which serves the app, only accepts TLS certificates from `us-east-1`. Keeping everything else there too means you never have to wonder which region something is in. Many console pages only show the region selected at the top right, so if something seems to have vanished, check that first.

**Terraform state.** Terraform records what it has created in a state file. On every `plan` it compares your `.tf` files, the state and what really exists in AWS. Without the state, Terraform doesn't know it owns your resources and would try to create them again. We keep state in S3, versioned and encrypted, so it isn't lost with your laptop and any older version can be recovered. Setting `use_lockfile = true` (Terraform 1.10 and later) makes S3 itself stop two applies from running at once, so no DynamoDB lock table is needed.

**Chicken and egg.** The state bucket can't hold its own state before it exists. So `infra/terraform/bootstrap/` keeps its state locally in `bootstrap/terraform.tfstate`. That file is gitignored, so it is committed nowhere. That's acceptable because bootstrap is small and rarely changes, and if the file is lost you can rebuild it by importing (see "If the bootstrap state is lost" below). Back it up somewhere private if you like. It holds no secrets.

**AWS Budgets.** A budget compares your actual and forecasted spend against a number you pick, and emails you when it crosses a threshold. It only warns. It never stops or limits anything, so the emails are worth reading. Ours is $40 a month, with alerts at 50% actual, 100% actual and 100% forecasted. The forecast alert usually arrives first, while there is still time to react.

**Hosted zone and name servers.** The domain is registered at Porkbun, but its DNS records (`app.<domain>`, `api.<domain>`, certificate checks) live in a Route 53 hosted zone, where Terraform can manage them. Every hosted zone gets four name servers. Entering those four at Porkbun tells the internet "ask Route 53 about this domain". This is called delegation. If the zone were deleted and recreated, it would get four new name servers, so Terraform refuses to destroy it.

## 1. Secure the root user

1. Sign in at https://console.aws.amazon.com as the root user.
2. Top right account menu → **Security credentials** → **Multi-factor authentication** → **Assign MFA device**. A passkey or an authenticator app both work. Registering two devices (for example a passkey and an authenticator app) means losing one doesn't lock you out.
3. On the same page, under **Access keys**, make sure there are none. Never create root access keys.

## 2. Billing alerts

1. **Billing and Cost Management → Billing preferences** → **Alert preferences** → Edit.
2. Turn on **Receive AWS Free Tier alerts** and **Receive CloudWatch billing alerts**. Save.

Free Tier alerts email you when a service is close to its free limit. CloudWatch billing alerts publish your estimated charges as a CloudWatch metric. Nothing uses that metric today (the budget in step 7 is the billing alarm), but turning it on costs nothing and only takes effect for charges from then on, so it's worth doing now in case a CloudWatch billing alarm is ever wanted.

## 3. IAM Identity Center

Set the region at the top right to **N. Virginia (us-east-1)** first.

1. Search for **IAM Identity Center** → **Enable** → choose **Enable with AWS Organizations**. Don't choose "account instance": an account instance can only grant access to applications, not to AWS accounts, so the CLI login would not work. Enabling creates an AWS Organization containing only your account. It's free and changes nothing else.
2. **Settings → Authentication → Multi-factor authentication → Configure**:
   - Prompt users for MFA: **Every time they sign in**
   - Allowed types: **Security keys and built-in authenticators** and **Authenticator apps**
   - No registered device yet: **Require them to register an MFA device at sign in**
3. **Users → Add user**: username `douglas`, choose "Send an email to this user with password setup instructions", fill in name and email. Skip groups. Accept the invitation email, set a password and register MFA.
4. **Permission sets → Create permission set** → Predefined → **AdministratorAccess**. Set the session duration to 8 hours. A permission set is a role template: it says what you can do once you're signed in.
5. **AWS accounts** → tick your account → **Assign users or groups** → user `douglas` → permission set `AdministratorAccess` → Submit.
6. **Dashboard** → copy the **AWS access portal URL** (`https://d-xxxxxxxxxx.awsapps.com/start`). That's your daily login page.

If you made an IAM user (like `iamadmin`) before this, delete its access keys and then the user, once SSO works. Root plus Identity Center is all you need.

## 4. AWS CLI with SSO

Install AWS CLI v2 (`brew install awscli`), then:

```
aws configure sso --profile lifemanager
```

| Prompt | Answer |
| --- | --- |
| SSO session name | `lifemanager` |
| SSO start URL | the portal URL from step 3.6 (it ends in `awsapps.com/start`) |
| SSO region | `us-east-1` |
| SSO registration scopes | press Enter |
| Account and role | your account, `AdministratorAccess` |
| Default client Region | `us-east-1` |
| Output format | `json` |

Test it:

```
aws sts get-caller-identity --profile lifemanager
```

The `Arn` should contain `assumed-role/AWSReservedSSO_AdministratorAccess_...`. When the session expires, run `aws sso login --profile lifemanager`.

## 5. Terraform

Install Terraform 1.10 or later:

```
brew install hashicorp/tap/terraform
terraform version
```

## 6. Domain

The domain is `rouglifemanager.com`, registered at **Porkbun**. Registering through Route 53 failed for this account, and any registrar works: only the name servers have to point at Route 53 (step 8). It goes into `terraform.tfvars` as `domain_name`.

Before step 8, open the domain in Porkbun and check that **DNSSEC** is off. If DNSSEC is on while the name servers point somewhere else, the domain stops resolving.

## 7. Run the bootstrap Terraform

```
cd infra/terraform/bootstrap
cp terraform.tfvars.example terraform.tfvars   # set alert_email; domain_name is already filled in
terraform init
terraform plan
```

The plan should say `Plan: 7 to add, 0 to change, 0 to destroy`:

- `aws_s3_bucket.tfstate` plus its versioning, encryption, public access block and lifecycle settings (5 resources)
- `aws_budgets_budget.monthly`
- `aws_route53_zone.main`

Then:

```
terraform apply                                  # type yes
aws s3 ls --profile lifemanager | grep tfstate   # shows lifemanager-tfstate-<account id>
terraform output                                 # bucket name, account id, zone id, name servers
```

Check the budget at **Billing and Cost Management → Budgets**: `lifemanager-monthly` with three alerts. Budgets emails you directly, so there's no confirmation link to click. The first email arrives when spend crosses 50%.

If you made a budget in the console before this, decide whether to keep it. Two budgets work fine, but you get duplicate emails. To delete the old one: Budgets → select it → Actions → Delete.

## 8. Point the domain at Route 53

1. Copy the four name servers from `terraform output name_servers`. They look like `ns-123.awsdns-45.com`.
2. In Porkbun, go to **Domain Management** → `rouglifemanager.com` → **Details** → **Authoritative Nameservers** → Edit. Delete Porkbun's four (`*.ns.porkbun.com`), paste the four AWS ones (without a trailing dot), and Submit.
3. Wait, then check:

   ```
   dig +short NS rouglifemanager.com
   ```

   It should list the four `awsdns` servers. This usually takes minutes, and at most about 48 hours. Until it does, Let's Encrypt (016) and ACM certificate validation (017) cannot succeed.

DNS records you add at Porkbun after this point do nothing: DNS for the domain now lives in Route 53.

## If the bootstrap state is lost

The resources still exist in AWS. Only Terraform's local record of them is gone. Recreate `terraform.tfvars`, then import each resource (replace `ACCOUNT` and `ZONE_ID`):

```
cd infra/terraform/bootstrap
terraform init
terraform import aws_s3_bucket.tfstate lifemanager-tfstate-ACCOUNT
terraform import aws_s3_bucket_versioning.tfstate lifemanager-tfstate-ACCOUNT
terraform import aws_s3_bucket_server_side_encryption_configuration.tfstate lifemanager-tfstate-ACCOUNT
terraform import aws_s3_bucket_public_access_block.tfstate lifemanager-tfstate-ACCOUNT
terraform import aws_s3_bucket_lifecycle_configuration.tfstate lifemanager-tfstate-ACCOUNT
terraform import aws_budgets_budget.monthly ACCOUNT:lifemanager-monthly
terraform import aws_route53_zone.main ZONE_ID
terraform plan   # should show no changes
```

`aws route53 list-hosted-zones --profile lifemanager` gives the zone id.

## Later learning option: multiple accounts

Bigger setups use AWS Organizations with separate accounts for prod, staging and logs, so a mistake in one can't touch the others. For one app and two users that's overkill. The Organization created in step 3 makes it easy to add accounts later if you want to learn it.
