# The website (cmd/api): the built site and its API in one Cloud Run service,
# behind a shared password until launch. Anyone can reach it; without the
# password they get no data.

resource "google_service_account" "site" {
  account_id   = "ah-site"
  display_name = "Website"
}

# Starts as a random password that nobody knows, so the site is never open by
# accident. The real one is added by hand as a newer version
# (docs/google-cloud-setup.md).
ephemeral "random_password" "site" {
  length  = 32
  special = false
}

resource "google_secret_manager_secret" "site_password" {
  secret_id = "site-password"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "site_password" {
  secret                 = google_secret_manager_secret.site_password.id
  secret_data_wo         = ephemeral.random_password.site.result
  secret_data_wo_version = "1" # never change: a new random one would become the latest
}

locals {
  # Environment variable => secret it's read from.
  site_secrets = {
    PGPASSWORD    = google_secret_manager_secret.db_password["ah_api"]
    SITE_PASSWORD = google_secret_manager_secret.site_password
  }
}

resource "google_secret_manager_secret_iam_member" "site" {
  for_each = local.site_secrets

  secret_id = each.value.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.site.member
}

# Lets the deploy workflow update a service that runs as this account.
resource "google_service_account_iam_member" "site_deploy" {
  service_account_id = google_service_account.site.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:github-deploy@${var.project_id}.iam.gserviceaccount.com" # from bootstrap
}

resource "google_cloud_run_v2_service" "site" {
  name                = "site"
  location            = var.region
  deletion_protection = false # holds no data

  template {
    service_account = google_service_account.site.email
    timeout         = "30s"

    scaling {
      min_instance_count = 0 # costs nothing while nobody visits
      max_instance_count = 2 # caps the bill, and connections to the small database
    }

    containers {
      # Google's hello page until the first deploy sets the real image. No
      # command, because it must start with either: ours runs the site by default.
      image = "us-docker.pkg.dev/cloudrun/container/hello:latest"

      resources {
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
        cpu_idle = true # pay for CPU only while answering
      }

      env {
        name  = "DATABASE_URL"
        value = local.database_urls["ah_api"]
      }
      env {
        name  = "BLIZZARD_REGION"
        value = "us"
      }

      dynamic "env" {
        for_each = local.site_secrets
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
    }

    # As in modules/job: only private addresses go through the network.
    vpc_access {
      egress = "PRIVATE_RANGES_ONLY"
      network_interfaces {
        network    = google_compute_network.main.id
        subnetwork = google_compute_subnetwork.cloud_run.id
      }
    }
  }

  # The deploy workflow owns the image; gcloud stamps its name on what it edits.
  lifecycle {
    ignore_changes = [
      template[0].containers[0].image,
      client,
      client_version,
    ]
  }

  # Not implied: the secrets must have values, and the account must read them.
  depends_on = [
    google_secret_manager_secret_iam_member.site,
    google_secret_manager_secret_version.db_password,
    google_secret_manager_secret_version.site_password,
  ]
}

# Reachable without a Google sign-in. The site's own password does the rest.
resource "google_cloud_run_v2_service_iam_member" "site_visitors" {
  name     = google_cloud_run_v2_service.site.name
  location = google_cloud_run_v2_service.site.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}

# The site's own address. Google issues and renews its certificate. Needs a DNS
# record and domain ownership first (docs/google-cloud-setup.md, step 9).
resource "google_cloud_run_domain_mapping" "site" {
  name     = "auctions.juiceboxapps.com"
  location = google_cloud_run_v2_service.site.location

  metadata {
    namespace = var.project_id
  }

  spec {
    route_name = google_cloud_run_v2_service.site.name
  }
}

output "site_url" {
  description = "Address Google gave the website. It works without the domain."
  value       = google_cloud_run_v2_service.site.uri
}
