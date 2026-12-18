terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

# The first two Availability Zones in the region. The opt-in filter skips
# Local Zones and Wavelength Zones, which are not normal AZs.
data "aws_availability_zones" "available" {
  state = "available"

  filter {
    name   = "opt-in-status"
    values = ["opt-in-not-required"]
  }
}

locals {
  azs = slice(data.aws_availability_zones.available.names, 0, 2)

  # cidrsubnet(vpc_cidr, 8, n) gives the nth /24 inside the /16:
  # 10.20.0.0/24, 10.20.1.0/24 for public and 10.20.10.0/24, 10.20.11.0/24
  # for private. The gap leaves room to add more public subnets later.
  public_cidrs  = [for i in range(2) : cidrsubnet(var.vpc_cidr, 8, i)]
  private_cidrs = [for i in range(2) : cidrsubnet(var.vpc_cidr, 8, 10 + i)]

  # Short AZ letter for Name tags, for example "a" from "us-east-1a".
  az_suffix = [for az in local.azs : substr(az, length(az) - 1, 1)]
}

# ---------------------------------------------------------------------------
# VPC
# ---------------------------------------------------------------------------

resource "aws_vpc" "main" {
  cidr_block = var.vpc_cidr

  # Both on so resources get DNS names inside the VPC. RDS needs this to hand
  # out its endpoint hostname.
  enable_dns_support   = true
  enable_dns_hostnames = true

  tags = { Name = var.name }
}

# ---------------------------------------------------------------------------
# Subnets
# ---------------------------------------------------------------------------

# Public subnets: routed to the internet gateway. The EC2 instance lives in
# the first one. map_public_ip_on_launch is off: nothing gets a public IP by
# accident. The instance gets an Elastic IP on purpose in ticket 016.
resource "aws_subnet" "public" {
  count = 2

  vpc_id                  = aws_vpc.main.id
  cidr_block              = local.public_cidrs[count.index]
  availability_zone       = local.azs[count.index]
  map_public_ip_on_launch = false

  tags = { Name = "${var.name}-public-${local.az_suffix[count.index]}" }
}

# Private subnets: no route to the internet at all. Only the database lives
# here. Two of them because an RDS subnet group must span two AZs.
resource "aws_subnet" "private" {
  count = 2

  vpc_id            = aws_vpc.main.id
  cidr_block        = local.private_cidrs[count.index]
  availability_zone = local.azs[count.index]

  tags = { Name = "${var.name}-private-${local.az_suffix[count.index]}" }
}

# ---------------------------------------------------------------------------
# Internet gateway and routes
# ---------------------------------------------------------------------------

resource "aws_internet_gateway" "main" {
  vpc_id = aws_vpc.main.id

  tags = { Name = var.name }
}

# Public route table: anything not inside the VPC goes out the internet
# gateway. Traffic inside the VPC (10.20.0.0/16) is routed locally; AWS adds
# that "local" route to every route table by itself.
resource "aws_route_table" "public" {
  vpc_id = aws_vpc.main.id

  tags = { Name = "${var.name}-public" }
}

resource "aws_route" "public_internet" {
  route_table_id         = aws_route_table.public.id
  destination_cidr_block = "0.0.0.0/0"
  gateway_id             = aws_internet_gateway.main.id
}

resource "aws_route_table_association" "public" {
  count = 2

  subnet_id      = aws_subnet.public[count.index].id
  route_table_id = aws_route_table.public.id
}

# Private route table: only the automatic local route. Without this table the
# private subnets would fall back to the VPC's main route table; giving them
# their own makes "no internet" explicit and keeps it that way.
resource "aws_route_table" "private" {
  vpc_id = aws_vpc.main.id

  tags = { Name = "${var.name}-private" }
}

resource "aws_route_table_association" "private" {
  count = 2

  subnet_id      = aws_subnet.private[count.index].id
  route_table_id = aws_route_table.private.id
}

# ---------------------------------------------------------------------------
# Security groups
# ---------------------------------------------------------------------------
#
# Rules are separate aws_vpc_security_group_*_rule resources (one rule each)
# rather than inline blocks. That is the provider's recommended style: each
# rule gets its own id and tags, and changing one rule does not rewrite the
# others.
#
# When Terraform creates a security group it deletes the allow all outbound
# rule AWS adds by default. So a group only allows what is written here.

# The app server (EC2 running Caddy and the Go container).
resource "aws_security_group" "app" {
  name        = "${var.name}-app"
  description = "App server: HTTPS and HTTP in from anywhere, all out"
  vpc_id      = aws_vpc.main.id

  tags = { Name = "${var.name}-app" }
}

locals {
  # Port 443 is the app. Port 80 is only for Let's Encrypt's HTTP challenge
  # and Caddy's redirect to 443. No 22: shell access goes through SSM.
  app_ingress = {
    https_ipv4 = { port = 443, cidr_ipv4 = "0.0.0.0/0", cidr_ipv6 = null }
    https_ipv6 = { port = 443, cidr_ipv4 = null, cidr_ipv6 = "::/0" }
    http_ipv4  = { port = 80, cidr_ipv4 = "0.0.0.0/0", cidr_ipv6 = null }
    http_ipv6  = { port = 80, cidr_ipv4 = null, cidr_ipv6 = "::/0" }
  }
}

resource "aws_vpc_security_group_ingress_rule" "app" {
  for_each = local.app_ingress

  security_group_id = aws_security_group.app.id
  description       = "${upper(split("_", each.key)[0])} from anywhere"
  ip_protocol       = "tcp"
  from_port         = each.value.port
  to_port           = each.value.port
  cidr_ipv4         = each.value.cidr_ipv4
  cidr_ipv6         = each.value.cidr_ipv6

  tags = { Name = "${var.name}-app-${replace(each.key, "_", "-")}" }
}

# All outbound, so the server can pull images from ECR, read Secrets Manager,
# talk to SSM and reach the database.
resource "aws_vpc_security_group_egress_rule" "app_all_ipv4" {
  security_group_id = aws_security_group.app.id
  description       = "All outbound IPv4"
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"

  tags = { Name = "${var.name}-app-all-out-ipv4" }
}

resource "aws_vpc_security_group_egress_rule" "app_all_ipv6" {
  security_group_id = aws_security_group.app.id
  description       = "All outbound IPv6"
  ip_protocol       = "-1"
  cidr_ipv6         = "::/0"

  tags = { Name = "${var.name}-app-all-out-ipv6" }
}

# The database. One inbound rule, and it names the app group rather than an
# IP, so it keeps working if the server is replaced or its IP changes.
# No outbound rules: security groups are stateful, so replies to the app's
# connections are allowed back out without one.
resource "aws_security_group" "db" {
  name        = "${var.name}-db"
  description = "Database: Postgres in from the app security group only"
  vpc_id      = aws_vpc.main.id

  tags = { Name = "${var.name}-db" }
}

resource "aws_vpc_security_group_ingress_rule" "db_from_app" {
  security_group_id            = aws_security_group.db.id
  description                  = "Postgres from the app server"
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  referenced_security_group_id = aws_security_group.app.id

  tags = { Name = "${var.name}-db-postgres-from-app" }
}
