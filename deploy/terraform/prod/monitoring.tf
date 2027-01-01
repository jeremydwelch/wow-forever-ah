# Email alerts and a dashboard for the jobs and the database. The email address
# is only in bootstrap: plans here are public, so this uses the channel's ID.

locals {
  job_runs  = "metric.type=\"run.googleapis.com/job/completed_execution_count\" resource.type=\"cloud_run_job\""
  disk_used = "metric.type=\"cloudsql.googleapis.com/database/disk/bytes_used\" resource.type=\"cloudsql_database\""

  disk_limit_bytes = var.db_disk_limit_gb * 1024 * 1024 * 1024
}

# How long each scraper run took, from the summary it logs.
resource "google_logging_metric" "scrape_seconds" {
  name            = "scraper/run_seconds"
  filter          = "resource.type=\"cloud_run_job\" resource.labels.job_name=\"${module.scraper.name}\" jsonPayload.msg=\"run finished\""
  value_extractor = "EXTRACT(jsonPayload.endpoints.took_seconds)"

  metric_descriptor {
    metric_kind = "DELTA"
    value_type  = "DISTRIBUTION"
    unit        = "s"
  }

  # Required by the API. The dashboard shows the mean, which buckets don't affect.
  bucket_options {
    exponential_buckets {
      num_finite_buckets = 12 # 1 s to about an hour
      growth_factor      = 2
      scale              = 1
    }
  }
}

resource "google_monitoring_alert_policy" "job_failed" {
  display_name          = "Job failed"
  combiner              = "OR"
  notification_channels = [var.alert_channel]

  conditions {
    display_name = "A Cloud Run job failed, retries included"
    condition_threshold {
      filter          = "${local.job_runs} metric.labels.result=\"failed\""
      comparison      = "COMPARISON_GT"
      threshold_value = 0
      duration        = "0s"
      aggregations {
        alignment_period   = "300s"
        per_series_aligner = "ALIGN_SUM"
      }
    }
  }

  documentation {
    content = "Job $${resource.label.job_name} failed. Its logs are in the Cloud Run console, under Jobs. The scraper runs again at minute ${var.scrape_minute} of every hour, and the analyzer at minute ${local.analyze_minute}: one failure fixes itself, but prices go stale if they keep failing. The catalog runs again in a week: if it failed, run it by hand, because its data must stay under 30 days old."
  }
}

# Catches what a failure alert can't: runs that never start or never end.
resource "google_monitoring_alert_policy" "scraper_silent" {
  display_name          = "No successful scrape for 2.5 hours"
  combiner              = "OR"
  notification_channels = [var.alert_channel]

  conditions {
    display_name = "No scraper run succeeded"
    condition_absent {
      filter   = "${local.job_runs} resource.labels.job_name=\"${module.scraper.name}\" metric.labels.result=\"succeeded\""
      duration = "9000s" # two missed runs
      aggregations {
        alignment_period   = "300s"
        per_series_aligner = "ALIGN_SUM"
      }
    }
  }

  documentation {
    content = "Prices are going stale. Check that the scraper's Cloud Scheduler job isn't paused, then the Cloud Run job's logs."
  }
}

# Catches what the alerts above can't: runs that succeed, but find nothing new.
resource "google_monitoring_alert_policy" "houses_stale" {
  display_name          = "Auction houses stopped updating"
  combiner              = "OR"
  notification_channels = [var.alert_channel]

  conditions {
    display_name = "A house has had no update for 12 hours" # staleAfter in internal/scraper
    condition_matched_log {
      filter = "resource.type=\"cloud_run_job\" resource.labels.job_name=\"${module.scraper.name}\" jsonPayload.msg=\"run finished\" jsonPayload.endpoints.stale>0"
    }
  }

  # Every hourly run matches while it lasts.
  alert_strategy {
    notification_rate_limit {
      period = "86400s" # at most one email a day
    }
    auto_close = "7200s"
  }

  documentation {
    content = "The scraper works, but Blizzard's data for at least one house hasn't changed for 12 hours, so the site shows old prices. The houses are in the scraper's logs, in the \"update is late\" warnings. If Blizzard's servers are up and the game's auction house works, check whether the API has moved."
  }
}

resource "google_monitoring_alert_policy" "disk_filling" {
  display_name          = "Database disk is 80% of its limit"
  combiner              = "OR"
  notification_channels = [var.alert_channel]

  conditions {
    display_name = "Disk used"
    condition_threshold {
      filter          = local.disk_used
      comparison      = "COMPARISON_GT"
      threshold_value = local.disk_limit_bytes * 0.8
      duration        = "0s"
      aggregations {
        alignment_period   = "300s"
        per_series_aligner = "ALIGN_MAX"
      }
    }
  }

  documentation {
    content = "At the limit, database writes fail. Shorten raw retention, or raise db_disk_limit_gb (storage can never shrink)."
  }
}

# Leave zeros (xPos, yPos, value) out of the JSON: the API drops them, and every
# plan would then show a change.
resource "google_monitoring_dashboard" "overview" {
  dashboard_json = templatefile("${path.module}/dashboard.json.tftpl", {
    job_runs         = local.job_runs
    disk_used        = local.disk_used
    disk_limit_bytes = local.disk_limit_bytes
    scrape_seconds   = "metric.type=\"logging.googleapis.com/user/${google_logging_metric.scrape_seconds.name}\" resource.type=\"cloud_run_job\""
    scraper          = "resource.labels.job_name=\"${module.scraper.name}\""
    analyzer         = "resource.labels.job_name=\"${module.analyzer.name}\""
    # Its tiles count 8 days, so a slow weekly run doesn't show as none.
    catalog = "resource.labels.job_name=\"${module.catalog.name}\""
  })
}
