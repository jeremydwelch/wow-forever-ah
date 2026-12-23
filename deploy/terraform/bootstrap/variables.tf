variable "project_id" {
  description = "Google Cloud project ID."
  type        = string
}

variable "region" {
  description = "Region for the state bucket and everything in prod."
  type        = string
  default     = "us-west1"
}

# IDs, not names: a name can be given up and registered by someone else.
variable "github_repository_id" {
  description = "Numeric ID of the GitHub repository allowed to sign in."
  type        = string
  default     = "1496965272" # jeremydwelch/wow-forever-ah
}

variable "alert_email" {
  description = "Where alerts are sent. Kept here, not in prod, whose plans are public."
  type        = string
  sensitive   = true
}
