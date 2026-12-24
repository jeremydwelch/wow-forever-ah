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

module "migrate" {
  source = "../modules/job"

  name         = "migrate"
  project_id   = var.project_id
  region       = var.region
  network      = google_compute_network.main.id
  subnetwork   = google_compute_subnetwork.cloud_run.id
  database_url = local.database_urls["ah_owner"]
  secrets      = { for name, role in local.migrate_passwords : name => google_secret_manager_secret.db_password[role] }
  args         = ["up"]
  timeout      = "600s"

  # Not implied: the login must exist, and the secrets must have values.
  depends_on = [
    google_sql_user.owner,
    google_secret_manager_secret_version.db_password,
  ]
}
