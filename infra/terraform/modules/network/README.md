# Network module

The private network everything else lives in: one VPC, four subnets, an internet gateway, two route tables and two security groups. None of these cost money by themselves.

## What it builds

```
VPC 10.20.0.0/16
│
├── us-east-1a
│   ├── public  10.20.0.0/24   ── route 0.0.0.0/0 → internet gateway   (EC2 lives here)
│   └── private 10.20.10.0/24  ── local only                           (RDS)
│
├── us-east-1b
│   ├── public  10.20.1.0/24   ── route 0.0.0.0/0 → internet gateway   (spare)
│   └── private 10.20.11.0/24  ── local only                           (RDS standby slot)
│
├── security group "app":  in 443 from CloudFront only, 80 from anywhere. Out: everything.
├── security group "db":   in 5432 from "app" only. Out: nothing.
└── default security group: no rules (allows nothing).
```

The AZs are the first two available in the region, so the letters may differ from the picture.

## Concepts

**VPC (Virtual Private Cloud).** Your own private network inside AWS, with an IP range you pick. We use `10.20.0.0/16`, which is 65,536 private addresses. Nothing outside can reach anything inside unless you open a path on purpose.

**Subnet.** A slice of the VPC's range that sits in one Availability Zone. An Availability Zone (AZ) is one data center group within the region. A subnet is "public" or "private" only because of its route table: public ones have a route to the internet gateway, private ones do not.

**Internet gateway.** The door between the VPC and the internet. Only the public subnets route to it. Having a route is not enough on its own: a machine also needs a public IP. Public subnets here do not hand out public IPs automatically (`map_public_ip_on_launch = false`), so nothing gets exposed by accident. The EC2 instance gets an Elastic IP explicitly in ticket 016.

**Route table.** Rules for where traffic goes, picked by the most specific match. Every route table automatically has a `local` route for `10.20.0.0/16`, so anything inside the VPC can talk to anything else inside it (security groups still decide whether it is allowed).
- Public: `0.0.0.0/0 → internet gateway` (everything not local goes out to the internet).
- Private: local only. There is no way out.

**Why no NAT gateway.** A NAT gateway lets machines in private subnets reach out to the internet (for updates, pulling images) without being reachable from it. It costs around $32+ per month, more than the rest of the network and the database combined. The only private thing we have is the database, which never needs the internet. So we skip it, and put the EC2 instance in a public subnet guarded by a security group instead.

**Why two AZs.** RDS requires its subnet group to span at least two AZs, even for a single instance with no standby. So there are two private subnets. The second public subnet is not used yet; it keeps the layout symmetric and is there if a load balancer (which also needs two AZs) is ever added.

**Security group.** A firewall attached to a resource (an EC2 instance, a database), not to a subnet. Two things make them easy to reason about:
- They are *stateful*. If a connection is allowed in, its replies are allowed back out automatically, and the other way round. That is why the `db` group needs no outbound rules.
- Rules can name another security group instead of an IP range. "The database accepts 5432 only from members of the `app` group" is one rule, and it keeps working when the server is replaced and its IP changes.

When Terraform creates a security group it removes the "allow all outbound" rule AWS adds by default, so each group allows exactly what this module writes and nothing more.

**Managed prefix list.** A named list of IP ranges a rule can point at instead of one CIDR. AWS keeps `com.amazonaws.global.cloudfront.origin-facing` up to date with the addresses CloudFront uses to reach origins, so the `app` group accepts 443 from CloudFront and nobody else. A prefix list counts as its maximum size (about 55 entries) toward the limit of 60 inbound rules per group, so the `app` group has room for only a few more rules. The `X-Origin-Verify` header is still checked by the app as a second layer. A side effect: `curl https://api.<domain>` from a laptop now times out. Go through `https://app.<domain>/api/...` instead. deploy.sh's health check talks to the container inside the server and is not affected.

**Default security group.** Every VPC comes with one that allows all traffic between its members. Nothing uses it, but anything launched without a group would land in it. Terraform adopts it (`aws_default_security_group`) with no rules, which removes them all.

## The rules

| Group | Direction | Port | From / to | Why |
| --- | --- | --- | --- | --- |
| `app` | in | 443 | prefix list `com.amazonaws.global.cloudfront.origin-facing` | HTTPS, the app itself, from CloudFront only (ticket 029) |
| `app` | in | 80 | `0.0.0.0/0`, `::/0` | Let's Encrypt HTTP challenge and Caddy's redirect to 443 |
| `app` | out | all | `0.0.0.0/0`, `::/0` | Pull images from ECR, read Secrets Manager, talk to SSM, reach the DB |
| `db` | in | 5432 | security group `app` | Only the app server can reach Postgres |

There is no port 22. Nobody SSHes in; shell access and deploys go through SSM (ticket 016).

The VPC has no IPv6 range yet, so the `::/0` rules do nothing today. They are there so the rules stay right if IPv6 is ever turned on.

## Inputs

| Name | Default | Notes |
| --- | --- | --- |
| `name` | `lifemanager` | Prefix for Name tags and security group names |
| `vpc_cidr` | `10.20.0.0/16` | Must be a /16. Subnets are /24s numbered 0, 1 (public) and 10, 11 (private) |

## Outputs

`vpc_id`, `public_subnet_ids`, `private_subnet_ids`, `app_security_group_id`, `db_security_group_id`.

## Not here (yet)

- **IPv6.** Not needed for two users. Would mean an IPv6 range on the VPC and subnets, plus a `::/0` route.
- **VPC endpoints.** Private paths to AWS services (S3, ECR, Secrets Manager) without going over the internet. Interface endpoints cost around $7+ per month each, so not worth it while EC2 has a public IP.
- **Flow logs.** A record of every accepted and rejected connection in the VPC, sent to CloudWatch Logs or S3. Useful for learning what traffic actually hits the server, and for debugging a security group. A good later learning item.
- **NAT gateway.** See above.
