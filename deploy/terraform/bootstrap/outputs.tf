output "github_variables" {
  description = "GitHub Actions repository variables the terraform workflow reads. None are secret."
  value = {
    GCP_PROJECT_ID      = var.project_id
    GCP_REGION          = var.region
    GCP_WIF_PROVIDER    = google_iam_workload_identity_pool_provider.github.name
    GCP_PLAN_SA         = google_service_account.terraform["plan"].email
    GCP_APPLY_SA        = google_service_account.terraform["apply"].email
    GCP_TF_STATE_BUCKET = google_storage_bucket.tfstate.name
  }
}
