# Where alerts go. prod's alert policies refer to it by ID.
resource "google_monitoring_notification_channel" "email" {
  display_name = "Owner's email"
  type         = "email"
  labels = {
    email_address = var.alert_email
  }

  depends_on = [google_project_service.this]
}
