variable "project_id" {
  description = "Google Cloud project ID."
  type        = string
}

variable "region" {
  description = "Region for every resource."
  type        = string
}

variable "alert_channel" {
  description = "Notification channel for alerts, from bootstrap."
  type        = string

  validation {
    condition     = can(regex("^projects/.+/notificationChannels/[0-9]+$", var.alert_channel))
    error_message = "Set the GCP_ALERT_CHANNEL repository variable: apply bootstrap, then repeat step 5 of docs/google-cloud-setup.md."
  }
}

variable "db_tier" {
  description = "Cloud SQL machine type. db-f1-micro (0.6 GB RAM) is the smallest; db-g1-small (1.7 GB) is next."
  type        = string
  default     = "db-f1-micro"
}

variable "db_disk_limit_gb" {
  description = "Automatic storage growth stops here, to cap the bill. Storage can never shrink."
  type        = number
  default     = 100
}

variable "db_password_version" {
  description = "Change to generate new database passwords. Run the deploy workflow afterwards to set them on the service roles."
  type        = string
  default     = "1"
}

# The one place to change when Blizzard's update minute moves: docs/design/scraper.md,
# "Moving the start time".
variable "scrape_minute" {
  description = "Minute past each hour when the scraper starts: about 5 after the auction houses update. The analyzer follows 20 minutes later."
  type        = number
  default     = 20

  validation {
    condition     = contains(range(60), var.scrape_minute)
    error_message = "Must be a whole number from 0 to 59."
  }
}

locals {
  # The scraper may wait 15 minutes for a late update. The analyzer may run for
  # 25, so it ends 15 before the next scrape.
  analyze_minute = (var.scrape_minute + 20) % 60
}
