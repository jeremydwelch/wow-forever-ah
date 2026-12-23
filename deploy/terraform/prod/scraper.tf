# The scraper (cmd/scraper): gets every auction house's hourly update, then
# exits. Cloud Scheduler starts it.

locals {
  # Environment variable => secret. pgx reads PGPASSWORD.
  scraper_secrets = {
    PGPASSWORD             = google_secret_manager_secret.db_password["ah_scraper"]
    BLIZZARD_CLIENT_ID     = google_secret_manager_secret.blizzard["blizzard-client-id"]
    BLIZZARD_CLIENT_SECRET = google_secret_manager_secret.blizzard["blizzard-client-secret"]
  }
}

resource "google_service_account" "scraper" {
  account_id   = "ah-scraper"
  display_name = "Scraper job"
}

resource "google_secret_manager_secret_iam_member" "scraper" {
  for_each = local.scraper_secrets

  secret_id = each.value.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.scraper.member
}

# Lets the deploy workflow update a job that runs as this account.
resource "google_service_account_iam_member" "deploy_updates_scraper" {
  service_account_id = google_service_account.scraper.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:github-deploy@${var.project_id}.iam.gserviceaccount.com" # from bootstrap
}

# Raw API documents, to replay ingest after a parsing bug. API terms §2(r) cap
# API data at 30 days, so nothing may keep deleted files around.
resource "google_storage_bucket" "payloads" {
  name                        = "${var.project_id}-payloads"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  soft_delete_policy {
    retention_duration_seconds = 0
  }

  lifecycle_rule {
    condition {
      age = 7 # days
    }
    action {
      type = "Delete"
    }
  }
}

resource "google_storage_bucket_iam_member" "scraper_payloads" {
  bucket = google_storage_bucket.payloads.name
  role   = "roles/storage.objectUser"
  member = google_service_account.scraper.member
}

resource "google_cloud_run_v2_job" "scraper" {
  name                = "scraper"
  location            = var.region
  deletion_protection = false # holds no data

  template {
    template {
      service_account = google_service_account.scraper.email
      # A run waits up to 15 minutes for late updates. Two attempts must end
      # before the next hour's run.
      timeout     = "1500s"
      max_retries = 1

      containers {
        # Placeholder until the first deploy sets the real image.
        image   = "us-docker.pkg.dev/cloudrun/container/job:latest"
        command = ["/usr/local/bin/scraper"]

        resources {
          limits = {
            cpu    = "1"
            memory = "1Gi" # three documents of ~16 MB at once, decoded, plus the bucket mount
          }
        }

        env {
          name  = "DATABASE_URL"
          value = "postgres://ah_scraper@${google_sql_database_instance.main.private_ip_address}:5432/${google_sql_database.ah.name}?sslmode=require"
        }
        env {
          name  = "BLIZZARD_REGION"
          value = "us"
        }
        env {
          name  = "PAYLOAD_DIR"
          value = "/data/payloads"
        }
        env {
          name  = "PAYLOAD_PRUNE"
          value = "false" # the bucket's lifecycle rule does it
        }

        dynamic "env" {
          for_each = local.scraper_secrets
          content {
            name = env.key
            value_source {
              secret_key_ref {
                secret  = env.value.secret_id
                version = "latest"
              }
            }
          }
        }

        volume_mounts {
          name       = "payloads"
          mount_path = "/data/payloads"
        }
      }

      volumes {
        name = "payloads"
        gcs {
          bucket        = google_storage_bucket.payloads.name
          mount_options = ["uid=65532", "gid=65532"] # the image's nonroot user
        }
      }

      # Only private addresses go through the network; Blizzard's API is
      # reached directly.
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
    google_secret_manager_secret_iam_member.scraper,
    google_secret_manager_secret_version.blizzard,
    google_secret_manager_secret_version.db_password,
    google_storage_bucket_iam_member.scraper_payloads,
  ]
}

resource "google_service_account" "scheduler" {
  account_id   = "ah-scheduler"
  display_name = "Cloud Scheduler: starts jobs"
}

resource "google_cloud_run_v2_job_iam_member" "scheduler_runs_scraper" {
  name     = google_cloud_run_v2_job.scraper.name
  location = google_cloud_run_v2_job.scraper.location
  role     = "roles/run.invoker"
  member   = google_service_account.scheduler.member
}

resource "google_cloud_scheduler_job" "scraper" {
  name      = "scraper"
  region    = var.region
  schedule  = var.scraper_schedule
  time_zone = "Etc/UTC"

  # Retries starting the job, not the job itself. Starting it twice is
  # harmless: the second run finds the lock taken and exits.
  retry_config {
    retry_count = 3
  }

  http_target {
    http_method = "POST"
    uri         = "https://run.googleapis.com/v2/${google_cloud_run_v2_job.scraper.id}:run"
    oauth_token {
      service_account_email = google_service_account.scheduler.email
    }
  }

  depends_on = [google_cloud_run_v2_job_iam_member.scheduler_runs_scraper]
}
