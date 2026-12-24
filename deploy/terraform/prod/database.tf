# Cloud SQL for PostgreSQL (docs/design/data-model.md, docs/design/hosting.md).

resource "google_sql_database_instance" "main" {
  name             = "ah-prod"
  database_version = "POSTGRES_17"
  region           = var.region

  # Two locks against deletion: this one stops Terraform, the one in settings
  # stops the console and gcloud too.
  deletion_protection = true

  # Not implied by private_network: the peering must exist first.
  depends_on = [google_service_networking_connection.managed_services]

  settings {
    edition           = "ENTERPRISE" # Postgres 16+ defaults to Enterprise Plus, which has no shared-core tiers
    tier              = var.db_tier
    availability_type = "ZONAL"

    disk_type             = "PD_SSD"
    disk_size             = 20
    disk_autoresize       = true
    disk_autoresize_limit = var.db_disk_limit_gb

    deletion_protection_enabled = true

    # Backups hold Blizzard API data, so they must not outlive the instance.
    # The oldest holds data past the 30-day limit, which the owner accepted
    # (docs/decisions.md).
    retain_backups_on_delete = false
    backup_configuration {
      enabled    = true
      start_time = "09:30" # UTC; clear of the scrape on the hour
      backup_retention_settings {
        retained_backups = 7
        retention_unit   = "COUNT"
      }
    }

    # Private address only (network.tf), and connections must use TLS. The
    # private network can't be removed from an instance once it's set.
    ip_configuration {
      ipv4_enabled    = false
      private_network = google_compute_network.main.id
      ssl_mode        = "ENCRYPTED_ONLY"
    }
  }

  lifecycle {
    prevent_destroy = true
    ignore_changes  = [settings[0].disk_size] # grows by itself
  }
}

locals {
  # Login role => database URL. The password comes from PGPASSWORD.
  database_urls = {
    for role in local.db_roles :
    role => "postgres://${role}@${google_sql_database_instance.main.private_ip_address}:5432/${google_sql_database.ah.name}?sslmode=require"
  }
}

resource "google_sql_database" "ah" {
  name     = "ah"
  instance = google_sql_database_instance.main.name
}

# Owns the schema and runs migrations. The per-service roles (ah_scraper, ...)
# are created by the migrations, not here.
resource "google_sql_user" "owner" {
  name                = "ah_owner"
  instance            = google_sql_database_instance.main.name
  password_wo         = ephemeral.random_password.db["ah_owner"].result
  password_wo_version = var.db_password_version
  deletion_policy     = "ABANDON" # it owns tables, so Postgres would refuse to drop it
}
