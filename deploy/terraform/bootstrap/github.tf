# Workload Identity Federation: GitHub signs a short-lived token for each job
# and Google exchanges it for credentials, so there is no key to store.

resource "google_iam_workload_identity_pool" "github" {
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"

  depends_on = [google_project_service.this]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github"
  display_name                       = "GitHub Actions"

  # GitHub's issuer is shared by every repository, so this condition is what
  # keeps the others out.
  attribute_condition = "assertion.repository_id == \"${var.github_repository_id}\""

  # tf_role is "apply" only for a job on main in the "production" environment,
  # which needs approval. The subject of a job in an environment ends with the
  # environment's name. Every other job in the repository can only plan.
  attribute_mapping = {
    "google.subject"    = "assertion.sub"
    "attribute.tf_role" = "assertion.ref == \"refs/heads/main\" && assertion.sub.endsWith(\":environment:production\") ? \"apply\" : \"plan\""
  }

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
}

locals {
  # Project roles per service account. Add to these as prod grows.
  github_roles = {
    terraform-plan = [
      "roles/artifactregistry.reader",
      "roles/cloudscheduler.viewer",
      "roles/cloudsql.viewer",
      "roles/compute.networkViewer",
      "roles/iam.securityReviewer", # read who has access to each resource
      "roles/iam.serviceAccountViewer",
      "roles/logging.viewer",
      "roles/monitoring.alertPolicyViewer",
      "roles/monitoring.dashboardViewer",
      "roles/run.viewer",
      "roles/secretmanager.viewer", # metadata only, not secret values
      "roles/storage.bucketViewer",
    ]
    terraform-apply = [
      "roles/artifactregistry.admin",
      "roles/cloudscheduler.admin",
      "roles/cloudsql.admin",
      "roles/compute.networkAdmin",    # includes the Service Networking connection
      "roles/iam.serviceAccountAdmin", # create one account per job
      "roles/iam.serviceAccountUser",  # create jobs that run as those accounts
      "roles/logging.configWriter",    # log-based metrics
      "roles/monitoring.alertPolicyEditor",
      "roles/monitoring.dashboardEditor",
      "roles/run.admin",
      "roles/secretmanager.admin",
      "roles/storage.admin",
    ]
    github-deploy = [
      "roles/artifactregistry.writer",
      "roles/run.developer",
    ]
  }

  project_role_bindings = merge([
    for name, roles in local.github_roles : {
      for role in roles : "${name} ${role}" => { name = name, role = role }
    }
  ]...)

  # Plans run with -lock=false, so they never write to the state bucket.
  state_bucket_roles = {
    terraform-plan  = "roles/storage.objectViewer"
    terraform-apply = "roles/storage.objectUser"
  }

  # Which tf_role may act as each account.
  account_tf_role = {
    terraform-plan  = "plan"
    terraform-apply = "apply"
    github-deploy   = "apply" # also an approved job on main
  }
}

resource "google_service_account" "github" {
  for_each = local.github_roles

  account_id   = each.key
  display_name = "GitHub Actions: ${each.key}"

  depends_on = [google_project_service.this]
}

resource "google_service_account_iam_member" "github" {
  for_each = google_service_account.github

  service_account_id = each.value.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.tf_role/${local.account_tf_role[each.key]}"
}

resource "google_project_iam_member" "github" {
  for_each = local.project_role_bindings

  project = var.project_id
  role    = each.value.role
  member  = google_service_account.github[each.value.name].member
}

resource "google_storage_bucket_iam_member" "terraform" {
  for_each = local.state_bucket_roles

  bucket = google_storage_bucket.tfstate.name
  role   = each.value
  member = google_service_account.github[each.key].member
}
