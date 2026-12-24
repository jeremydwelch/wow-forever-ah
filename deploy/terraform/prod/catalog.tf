# The catalog job (cmd/catalog): keeps item and recipe data up to date and
# under 30 days old, then exits. Cloud Scheduler starts it.

module "catalog" {
  source = "../modules/job"

  name         = "catalog"
  project_id   = var.project_id
  region       = var.region
  network      = google_compute_network.main.id
  subnetwork   = google_compute_subnetwork.cloud_run.id
  database_url = local.database_urls["ah_catalog"]
  secrets = {
    PGPASSWORD             = google_secret_manager_secret.db_password["ah_catalog"]
    BLIZZARD_CLIENT_ID     = google_secret_manager_secret.blizzard["blizzard-client-id"]
    BLIZZARD_CLIENT_SECRET = google_secret_manager_secret.blizzard["blizzard-client-secret"]
  }
  env = {
    BLIZZARD_REGION = "us"
  }
  # A full refresh fetches thousands of items one at a time, which can take
  # hours. A retry carries on with the items that are left.
  timeout = "14400s"
  schedule = {
    cron                  = "30 10 * * 3" # Wednesday: game updates usually come on Tuesday
    service_account_email = google_service_account.scheduler.email
  }

  # Not implied: the secrets must have values.
  depends_on = [
    google_secret_manager_secret_version.blizzard,
    google_secret_manager_secret_version.db_password,
  ]
}
