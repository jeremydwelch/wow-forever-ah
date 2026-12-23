# Private network. Cloud SQL runs in a Google-managed network, which "private
# services access" peers with ours, so the database has no public address.
#
# There are no firewall rules, so nothing can connect in to this network.

resource "google_compute_network" "main" {
  name                    = "ah-prod"
  auto_create_subnetworks = false
}

# Every Cloud Run job and service takes its addresses from here.
resource "google_compute_subnetwork" "cloud_run" {
  name                     = "cloud-run"
  region                   = var.region
  network                  = google_compute_network.main.id
  ip_cidr_range            = "10.0.0.0/24"
  private_ip_google_access = true
}

# Addresses set aside for Google-managed services. Our subnets must not overlap.
resource "google_compute_global_address" "managed_services" {
  name          = "managed-services"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  address       = "10.100.0.0"
  prefix_length = 20
  network       = google_compute_network.main.id
}

resource "google_service_networking_connection" "managed_services" {
  network                 = google_compute_network.main.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.managed_services.name]
}
