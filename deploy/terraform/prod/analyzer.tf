# The analyzer (cmd/analyzer): turns the scraper's latest data into prices, then
# exits. Cloud Scheduler starts it. It never calls Blizzard.

module "analyzer" {
  source = "../modules/job"

  name         = "analyzer"
  project_id   = var.project_id
  region       = var.region
  network      = google_compute_network.main.id
  subnetwork   = google_compute_subnetwork.cloud_run.id
  database_url = local.database_urls["ah_analyzer"]
  secrets = {
    PGPASSWORD = google_secret_manager_secret.db_password["ah_analyzer"]
  }
  env = {
    BLIZZARD_REGION = "us"
  }
  memory = "3Gi" # two days of the largest house are held in memory: 1.8 GB measured with 275,000 listings (passListings)
  # Must end before the scraper starts on the hour: together they overload the
  # database, and hours the scraper misses are lost. So no retry; the next run
  # picks up what's left.
  timeout     = "1500s"
  max_retries = 0
  schedule = {
    # The scraper starts on the hour and waits up to 15 minutes for late
    # updates. If it takes longer, the next run picks up what this one missed.
    cron                  = "20 * * * *"
    service_account_email = google_service_account.scheduler.email
  }

  # Not implied: the secrets must have values.
  depends_on = [google_secret_manager_secret_version.db_password]
}
