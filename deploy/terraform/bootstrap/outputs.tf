output "github_variables" {
  description = "GitHub Actions repository variables the workflows read. None are secret."
  value = {
    GCP_PROJECT_ID      = var.project_id
    GCP_REGION          = var.region
    GCP_WIF_PROVIDER    = google_iam_workload_identity_pool_provider.github.name
    GCP_PLAN_SA         = google_service_account.github["terraform-plan"].email
    GCP_APPLY_SA        = google_service_account.github["terraform-apply"].email
    GCP_DEPLOY_SA       = google_service_account.github["github-deploy"].email
    GCP_TF_STATE_BUCKET = google_storage_bucket.tfstate.name
    GCP_ALERT_CHANNEL   = google_monitoring_notification_channel.email.name
  }
}
