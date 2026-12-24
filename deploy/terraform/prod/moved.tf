# Tells Terraform these resources moved into modules/job, so it keeps them.
# Delete this file once it has been applied.

moved {
  from = google_service_account.migrate
  to   = module.migrate.google_service_account.job
}

moved {
  from = google_service_account.scraper
  to   = module.scraper.google_service_account.job
}

moved {
  from = google_secret_manager_secret_iam_member.migrate
  to   = module.migrate.google_secret_manager_secret_iam_member.job
}

moved {
  from = google_secret_manager_secret_iam_member.scraper
  to   = module.scraper.google_secret_manager_secret_iam_member.job
}

moved {
  from = google_service_account_iam_member.deploy_runs_migrate
  to   = module.migrate.google_service_account_iam_member.deploy
}

moved {
  from = google_service_account_iam_member.deploy_updates_scraper
  to   = module.scraper.google_service_account_iam_member.deploy
}

moved {
  from = google_cloud_run_v2_job.migrate
  to   = module.migrate.google_cloud_run_v2_job.job
}

moved {
  from = google_cloud_run_v2_job.scraper
  to   = module.scraper.google_cloud_run_v2_job.job
}

moved {
  from = google_storage_bucket_iam_member.scraper_payloads
  to   = module.scraper.google_storage_bucket_iam_member.job[0]
}

moved {
  from = google_cloud_run_v2_job_iam_member.scheduler_runs_scraper
  to   = module.scraper.google_cloud_run_v2_job_iam_member.scheduler[0]
}

moved {
  from = google_cloud_scheduler_job.scraper
  to   = module.scraper.google_cloud_scheduler_job.job[0]
}
