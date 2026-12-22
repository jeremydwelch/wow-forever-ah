output "db_connection_name" {
  description = "Instance name for Cloud SQL connectors: project:region:instance."
  value       = google_sql_database_instance.main.connection_name
}
