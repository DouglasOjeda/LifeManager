# 014: Terraform network: VPC, subnets, security groups

**Depends on:** 013
**Phase:** AWS

## Goal

Create the private network everything lives in. This costs nothing by itself, which makes it a good first real Terraform module.

## Concepts to explain (in `infra/terraform/modules/network/README.md`)

- **VPC:** your own private network in AWS with an IP range you pick (`10.20.0.0/16`).
- **Subnet:** a slice of the VPC inside one Availability Zone (one data center group). Public subnets have a route to the internet; private ones do not.
- **Internet Gateway:** the door between the VPC and the internet. Only public subnets route to it.
- **Route table:** rules for where traffic goes. Public subnets: `0.0.0.0/0 → internet gateway`. Private: local only.
- **Why no NAT gateway:** a NAT gateway lets private machines reach out to the internet, but costs around $32+ per month. The only private thing we have is the database, which never needs the internet. So we skip it and put the EC2 instance in a public subnet guarded by a security group.
- **Why two AZs:** RDS requires a subnet group spanning at least two AZs even for a single instance.
- **Security group:** a firewall attached to a resource. Rules can reference other security groups, so "the database accepts 5432 only from the app server's group" is one rule and survives IP changes.

## Scope

1. `infra/terraform/envs/prod/`: `versions.tf` with the S3 backend:
   ```hcl
   terraform {
     backend "s3" {
       bucket       = "lifemanager-tfstate-<account id>"   # from 013 output
       key          = "prod/terraform.tfstate"
       region       = "us-east-1"
       use_lockfile = true
       encrypt      = true
       profile      = "lifemanager"
     }
   }
   ```
   plus `providers.tf` (same default tags as bootstrap, plus `env = "prod"`), `variables.tf`, `main.tf`, `outputs.tf`, `terraform.tfvars.example`. Variables so far: `domain_name`, `aws_profile`.
2. `infra/terraform/modules/network/` (`main.tf`, `variables.tf`, `outputs.tf`, `README.md`):
   - VPC `10.20.0.0/16`, DNS hostnames and DNS support on.
   - Two public subnets (`10.20.0.0/24`, `10.20.1.0/24`) and two private (`10.20.10.0/24`, `10.20.11.0/24`) across the first two AZs from `data "aws_availability_zones"`. Public subnets do NOT auto assign public IPs (the EC2 gets an Elastic IP explicitly in 016).
   - Internet gateway, public route table with default route, associations.
   - Private route table with no internet route, associations.
   - Security group `app`: inbound 443 and 80 from `0.0.0.0/0` and `::/0` (80 is only for Let's Encrypt and redirect to 443). No 22. Outbound all.
   - Security group `db`: inbound 5432 from the `app` security group only. No outbound rules needed.
   - Outputs: vpc id, public subnet ids, private subnet ids, app sg id, db sg id.
3. Wire it in `envs/prod/main.tf`.
4. Extend CI `terraform` job (005): `terraform init -backend=false && terraform validate` for `envs/prod` and `bootstrap`, plus `fmt -check`. Optional: add `tflint`.

## Notes from earlier tickets

- From 005: the CI `terraform` job (`.github/workflows/ci.yml`) has a "Look for Terraform files" step that skips everything when `infra/terraform` has no `.tf` files. Once this ticket adds real files, replace that step with the `init -backend=false` and `validate` steps from scope item 4 rather than keeping the skip logic around. `fmt -check -recursive infra/terraform` is already there.
- From 005: the job name must stay `terraform`, because branch protection on `main` requires a check with that exact name.
- From 013: the state bucket is `lifemanager-tfstate-346057105433` (`terraform output state_bucket_name` in `bootstrap/`). Put it in the backend block.
- From 013: the domain is `rouglifemanager.com`, registered at Porkbun, not Route 53. Its hosted zone is created by `bootstrap/` (with `prevent_destroy`), so `envs/prod` must never create an `aws_route53_zone`; look it up with `data "aws_route53_zone"` by `var.domain_name`. Put `domain_name = "rouglifemanager.com"` in `envs/prod/terraform.tfvars.example`.
- From 013: `bootstrap/.terraform.lock.hcl` was locked for `darwin_arm64` and `linux_amd64` (`terraform providers lock -platform=...`) so CI on Linux can `init`. Do the same for `envs/prod`.

## Out of scope

IPv6, VPC endpoints, flow logs (could be a later learning item; note in README), NAT.

## Acceptance criteria

- [ ] `terraform fmt`, `validate` pass. CI runs them.
- [ ] `terraform plan` (Douglas) shows only network resources, all tagged.
- [ ] After apply, the VPC console shows 4 subnets in 2 AZs, 1 IGW, and the two security groups with exactly the rules above.

## Test steps (Douglas)

```
cd infra/terraform/envs/prod
terraform init && terraform plan
terraform apply
```
