# Container images, pushed by the deploy workflow.

resource "google_artifact_registry_repository" "ah" {
  repository_id = "ah"
  location      = var.region
  format        = "DOCKER"

  # KEEP wins over DELETE, so the 10 newest images stay however old they are.
  cleanup_policies {
    id     = "keep-newest"
    action = "KEEP"
    most_recent_versions {
      keep_count = 10
    }
  }
  cleanup_policies {
    id     = "delete-old"
    action = "DELETE"
    condition {
      tag_state  = "ANY"
      older_than = "7d"
    }
  }
}
