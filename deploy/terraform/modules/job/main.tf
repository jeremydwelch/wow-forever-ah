# A run-once Cloud Run job with its own service account, database access and,
# if it has a schedule, the Cloud Scheduler job that starts it.

resource "google_service_account" "job" {
  account_id   = "ah-${var.name}"
  display_name = "${title(var.name)} job"
}

resource "google_secret_manager_secret_iam_member" "job" {
  for_each = var.secrets

  secret_id = each.value.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.job.member
}

resource "google_storage_bucket_iam_member" "job" {
  count = var.bucket == null ? 0 : 1

  bucket = var.bucket.name
  role   = "roles/storage.objectUser"
  member = google_service_account.job.member
}

# Lets the deploy workflow update and start a job that runs as this account.
resource "google_service_account_iam_member" "deploy" {
  service_account_id = google_service_account.job.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:github-deploy@${var.project_id}.iam.gserviceaccount.com" # from bootstrap
}

resource "google_cloud_run_v2_job" "job" {
  name                = var.name
  location            = var.region
  deletion_protection = false # holds no data

  template {
    template {
      service_account = google_service_account.job.email
      timeout         = var.timeout
      max_retries     = 1 # every job takes a lock and skips finished work, so a retry is safe

      containers {
        # Placeholder until the first deploy sets the real image.
        image   = "us-docker.pkg.dev/cloudrun/container/job:latest"
        command = ["/usr/local/bin/${var.name}"]
        args    = var.args

        dynamic "resources" {
          for_each = var.memory == null ? [] : [var.memory]
          content {
            limits = {
              cpu    = "1"
              memory = resources.value
            }
          }
        }

        env {
          name  = "DATABASE_URL"
          value = var.database_url
        }

        dynamic "env" {
          for_each = var.env
          content {
            name  = env.key
            value = env.value
          }
        }

        dynamic "env" {
          for_each = var.secrets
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

        dynamic "volume_mounts" {
          for_each = var.bucket == null ? [] : [var.bucket]
          content {
            name       = volume_mounts.value.volume
            mount_path = volume_mounts.value.mount_path
          }
        }
      }

      dynamic "volumes" {
        for_each = var.bucket == null ? [] : [var.bucket]
        content {
          name = volumes.value.volume
          gcs {
            bucket        = volumes.value.name
            mount_options = ["uid=65532", "gid=65532"] # the image's nonroot user
          }
        }
      }

      # Only private addresses go through the network; the rest goes straight
      # to the internet, so no NAT gateway is needed.
      vpc_access {
        egress = "PRIVATE_RANGES_ONLY"
        network_interfaces {
          network    = var.network
          subnetwork = var.subnetwork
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
    google_secret_manager_secret_iam_member.job,
    google_storage_bucket_iam_member.job,
  ]
}

resource "google_cloud_run_v2_job_iam_member" "scheduler" {
  count = var.schedule == null ? 0 : 1

  name     = google_cloud_run_v2_job.job.name
  location = google_cloud_run_v2_job.job.location
  role     = "roles/run.invoker"
  member   = "serviceAccount:${var.schedule.service_account_email}"
}

resource "google_cloud_scheduler_job" "job" {
  count = var.schedule == null ? 0 : 1

  name      = var.name
  region    = var.region
  schedule  = var.schedule.cron
  time_zone = "Etc/UTC"

  # Retries starting the job, not the job itself. Starting it twice is
  # harmless: the second run finds the lock taken and exits.
  retry_config {
    retry_count = 3
  }

  http_target {
    http_method = "POST"
    uri         = "https://run.googleapis.com/v2/${google_cloud_run_v2_job.job.id}:run"
    oauth_token {
      service_account_email = var.schedule.service_account_email
    }
  }

  depends_on = [google_cloud_run_v2_job_iam_member.scheduler]
}
