variable "name" {
  description = "Job name. Also names its account (ah-NAME) and its binary (/usr/local/bin/NAME)."
  type        = string
}

variable "project_id" {
  description = "Google Cloud project ID."
  type        = string
}

variable "region" {
  description = "Region of the job and its schedule."
  type        = string
}

variable "network" {
  description = "ID of the network that reaches the database."
  type        = string
}

variable "subnetwork" {
  description = "ID of the subnetwork the job takes its address from."
  type        = string
}

variable "database_url" {
  description = "Database URL without a password. The password is the PGPASSWORD secret."
  type        = string
}

variable "secrets" {
  description = "Environment variable => Secret Manager secret the job reads it from."
  type        = map(object({ id = string, secret_id = string }))
}

variable "env" {
  description = "Other environment variables. Never secrets: plans are public."
  type        = map(string)
  default     = {}
}

variable "args" {
  description = "Command-line arguments."
  type        = list(string)
  default     = null
}

variable "timeout" {
  description = "Longest one attempt may take, in seconds, such as 600s."
  type        = string
}

variable "memory" {
  description = "Memory limit, such as 1Gi. Null means the Cloud Run default."
  type        = string
  default     = null
}

variable "bucket" {
  description = "Storage bucket to mount, writable, at mount_path."
  type        = object({ name = string, volume = string, mount_path = string })
  default     = null
}

variable "schedule" {
  description = "When Cloud Scheduler starts the job (cron, UTC), and the account it uses. Null means never."
  type        = object({ cron = string, service_account_email = string })
  default     = null
}

variable "max_retries" {
  description = "How often a failed attempt is retried. Safe for every job: each takes a lock and skips finished work."
  type        = number
  default     = 1
}
