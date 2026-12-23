# Database passwords, one per login role, in Secret Manager.
#
# Ephemeral values and write-only (_wo) arguments keep them out of the state
# and the plan file. That matters: plan files are artifacts of a public
# repository. Never pass a secret through an ordinary argument here.

locals {
  db_roles = toset(["ah_owner", "ah_scraper", "ah_catalog", "ah_analyzer", "ah_api"])
}

ephemeral "random_password" "db" {
  for_each = local.db_roles

  length  = 32
  special = false # goes into connection URLs unescaped
}

resource "google_secret_manager_secret" "db_password" {
  for_each = local.db_roles

  secret_id = "${replace(each.key, "_", "-")}-db-password"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "db_password" {
  for_each = local.db_roles

  secret                 = google_secret_manager_secret.db_password[each.key].id
  secret_data_wo         = ephemeral.random_password.db[each.key].result
  secret_data_wo_version = var.db_password_version
}

# Blizzard API credentials. Terraform creates each secret with a placeholder,
# because Cloud Run won't create a job whose secrets are empty. The real values
# are added by hand as newer versions (docs/google-cloud-setup.md), and jobs
# read the latest.
resource "google_secret_manager_secret" "blizzard" {
  for_each = toset(["blizzard-client-id", "blizzard-client-secret"])

  secret_id = each.key

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "blizzard" {
  for_each = google_secret_manager_secret.blizzard

  secret                 = each.value.id
  secret_data_wo         = "placeholder"
  secret_data_wo_version = "1" # never change: a new placeholder would become the latest
}
