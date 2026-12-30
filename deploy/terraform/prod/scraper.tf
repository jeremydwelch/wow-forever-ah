# The scraper (cmd/scraper): gets every auction house's hourly update, then
# exits. Cloud Scheduler starts it.

module "scraper" {
  source = "../modules/job"

  name         = "scraper"
  project_id   = var.project_id
  region       = var.region
  network      = google_compute_network.main.id
  subnetwork   = google_compute_subnetwork.cloud_run.id
  database_url = local.database_urls["ah_scraper"]
  secrets = {
    PGPASSWORD             = google_secret_manager_secret.db_password["ah_scraper"]
    BLIZZARD_CLIENT_ID     = google_secret_manager_secret.blizzard["blizzard-client-id"]
    BLIZZARD_CLIENT_SECRET = google_secret_manager_secret.blizzard["blizzard-client-secret"]
  }
  env = {
    BLIZZARD_REGION = "us"
    PAYLOAD_DIR     = "/data/payloads"
    PAYLOAD_PRUNE   = "false" # the bucket's lifecycle rule does it
  }
  bucket = {
    name       = google_storage_bucket.payloads.name
    volume     = "payloads"
    mount_path = "/data/payloads"
  }
  memory = "1Gi" # three documents of ~16 MB at once, decoded, plus the bucket mount
  # A run waits up to 15 minutes for late updates. Two attempts must end
  # before the next hour's run.
  timeout = "1500s"
  schedule = {
    cron                  = "${var.scrape_minute} * * * *"
    service_account_email = google_service_account.scheduler.email
  }

  # Not implied: the secrets must have values.
  depends_on = [
    google_secret_manager_secret_version.blizzard,
    google_secret_manager_secret_version.db_password,
  ]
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

resource "google_service_account" "scheduler" {
  account_id   = "ah-scheduler"
  display_name = "Cloud Scheduler: starts jobs"
}
