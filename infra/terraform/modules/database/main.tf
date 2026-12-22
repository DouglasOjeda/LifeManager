terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

# Which subnets RDS may place the instance in: the two private ones. RDS
# requires two AZs in the group even for a single AZ instance.
resource "aws_db_subnet_group" "main" {
  name        = var.name
  description = "Private subnets for the ${var.name} database"
  subnet_ids  = var.private_subnet_ids

  tags = { Name = var.name }
}

# Server settings. Only one is changed from the RDS defaults.
resource "aws_db_parameter_group" "main" {
  name        = "${var.name}-postgres17"
  family      = "postgres17"
  description = "Postgres 17 settings for ${var.name}"

  # Refuse any connection that is not encrypted. Postgres 15 and later on
  # RDS already default to 1; it is written here so nobody has to know that.
  # apply_method is "pending-reboot" only because RDS reports the engine
  # default that way, and "immediate" left a diff in every plan. The value
  # is already 1 on the server, so nothing waits for a reboot.
  parameter {
    name         = "rds.force_ssl"
    value        = "1"
    apply_method = "pending-reboot"
  }

  tags = { Name = "${var.name}-postgres17" }
}

resource "aws_db_instance" "main" {
  identifier = var.name

  # Major version only: RDS picks the newest 17.x, and minor upgrades
  # (17.4 to 17.5) are applied in the maintenance window. A major upgrade
  # (17 to 18) only happens when this line changes.
  engine                     = "postgres"
  engine_version             = "17"
  auto_minor_version_upgrade = true

  instance_class = var.instance_class

  # 20 GB to start. Storage autoscaling grows it up to 50 GB if it fills up,
  # so a full disk never takes the app down. gp3 is the cheaper, faster
  # general purpose SSD. Encrypted with the AWS managed KMS key (free).
  allocated_storage     = 20
  max_allocated_storage = 50
  storage_type          = "gp3"
  storage_encrypted     = true

  db_name  = "lifemanager"
  username = "lifemanager_admin"

  # RDS generates the password and keeps it in a Secrets Manager secret it
  # owns, and rotates it every 7 days. Nobody types it and it never lands in
  # Terraform state. The app reads it at connect time (DB_SECRET_ARN).
  manage_master_user_password = true

  # The CA that signs the server's TLS certificate. This is the RDS default
  # for new instances, valid until 2061. Written out because the app checks
  # the certificate against the RDS CA bundle it embeds (sslmode=verify-full).
  ca_cert_identifier = "rds-ca-rsa2048-g1"

  db_subnet_group_name   = aws_db_subnet_group.main.name
  parameter_group_name   = aws_db_parameter_group.main.name
  vpc_security_group_ids = [var.db_security_group_id]
  publicly_accessible    = false
  multi_az               = false

  # Daily automated backups kept 7 days, with point in time restore inside
  # that window. Windows are UTC and must not overlap:
  #   backup       08:00 to 08:30 UTC = 2:00 to 2:30 am CST (3:00 to 3:30 am CDT)
  #   maintenance  Sun 09:00 to 10:00 UTC = 3:00 to 4:00 am CST (4:00 to 5:00 am CDT)
  backup_retention_period = 7
  backup_window           = "08:00-08:30"
  maintenance_window      = "sun:09:00-sun:10:00"
  copy_tags_to_snapshot   = true

  # Terraform and the console refuse to delete the instance while this is on.
  # To really delete it: set false, apply, then remove the module and apply.
  # On delete RDS takes one last snapshot with this name.
  deletion_protection       = true
  skip_final_snapshot       = false
  final_snapshot_identifier = "${var.name}-final"

  # Costs extra after the free tier; not needed at this size.
  performance_insights_enabled = false

  tags = { Name = var.name }
}
