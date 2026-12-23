# Applies database migrations and sets the service roles' passwords
# (cmd/migrate). Run by the deploy workflow, once per deploy.

locals {
  # Environment variable => role whose password it holds. The first is the
  # login itself: pgx reads PGPASSWORD when the URL has no password.
  migrate_passwords = {
    PGPASSWORD              = "ah_owner"
    AH_SCRAPER_DB_PASSWORD  = "ah_scraper"
    AH_CATALOG_DB_PASSWORD  = "ah_catalog"
    AH_ANALYZER_DB_PASSWORD = "ah_analyzer"
    AH_API_DB_PASSWORD      = "ah_api"
  }
}

resource "google_service_account" "migrate" {
  account_id   = "ah-migrate"
  display_name = "Migrate job"
}

resource "google_secret_manager_secret_iam_member" "migrate" {
  for_each = local.migrate_passwords

  secret_id = google_secret_manager_secret.db_password[each.value].id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.migrate.member
}

# Lets the deploy workflow start a job that runs as this account.
resource "google_service_account_iam_member" "deploy_runs_migrate" {
  service_account_id = google_service_account.migrate.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:github-deploy@${var.project_id}.iam.gserviceaccount.com" # from bootstrap
}

resource "google_cloud_run_v2_job" "migrate" {
  name                = "migrate"
  location            = var.region
  deletion_protection = false # holds no data

  template {
    template {
      service_account = google_service_account.migrate.email
      timeout         = "600s"
      max_retries     = 1 # migrations take a lock and skip what's applied, so a retry is safe

      containers {
        # Placeholder until the first deploy sets the real image.
        image   = "us-docker.pkg.dev/cloudrun/container/job:latest"
        command = ["/usr/local/bin/migrate"]
        args    = ["up"]

        env {
          name  = "DATABASE_URL"
          value = "postgres://${google_sql_user.owner.name}@${google_sql_database_instance.main.private_ip_address}:5432/${google_sql_database.ah.name}?sslmode=require"
        }

        dynamic "env" {
          for_each = local.migrate_passwords
          content {
            name = env.key
            value_source {
              secret_key_ref {
                secret  = google_secret_manager_secret.db_password[env.value].secret_id
                version = "latest"
              }
            }
          }
        }
      }

      # Only private addresses go through the network; the rest goes straight
      # to the internet, so no NAT gateway is needed.
      vpc_access {
        egress = "PRIVATE_RANGES_ONLY"
        network_interfaces {
          network    = google_compute_network.main.id
          subnetwork = google_compute_subnetwork.cloud_run.id
        }
      }
    }
  }

  # The deploy workflow owns the image; gcloud stamps its name on what it edits.
  lifecycle {
    ignore_changes = [
      template[0].template[0].containers[0].image,
      client,
      client_version,
    ]
  }

  # Cloud Run checks that it can read the secrets when the job is created.
  depends_on = [
    google_secret_manager_secret_iam_member.migrate,
    google_secret_manager_secret_version.db_password,
  ]
}
