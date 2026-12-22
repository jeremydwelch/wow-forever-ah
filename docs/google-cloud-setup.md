# Google Cloud setup

One-time steps to connect this repository to Google Cloud, then create the
database. Allow about an hour, including 10–20 minutes while Google creates
the instance.

**There is no key or credentials file to create.** GitHub signs a short-lived
token for each workflow job, and Google exchanges it for temporary credentials
(Workload Identity Federation). GitHub stores only a few IDs, none secret.

| | `deploy/terraform/bootstrap` | `deploy/terraform/prod` |
|---|---|---|
| Creates | APIs, state bucket, GitHub sign-in, two service accounts | Cloud SQL, database passwords |
| Applied by | you, from your PC | the Terraform workflow, after you approve |

The two service accounts are `terraform-plan` (read-only, used by pull
requests) and `terraform-apply` (used only by an approved job on `main`).

## Before you start

- A Google account with billing. New accounts get free trial credit.
- [gcloud CLI](https://cloud.google.com/sdk/docs/install),
  [Terraform](https://developer.hashicorp.com/terraform/install) 1.17.x,
  [GitHub CLI](https://cli.github.com) (`gh auth login`), and `jq`.
- This pull request checked out, or merged. Merging first is safe: until step 5
  the workflow only runs its checks.

Run everything from the repository root, in one terminal.

## 1. Create the project

Project IDs are unique across Google Cloud, permanent, and appear in public
workflow logs. Pick one without a Blizzard trademark or your name in it.

```sh
export PROJECT_ID=change-me
export REGION=us-central1

gcloud auth login
gcloud projects create "$PROJECT_ID"
gcloud config set project "$PROJECT_ID"

gcloud billing accounts list          # copy the ACCOUNT_ID
export BILLING_ACCOUNT=XXXXXX-XXXXXX-XXXXXX
gcloud billing projects link "$PROJECT_ID" --billing-account="$BILLING_ACCOUNT"
```

If the list is empty, create a billing account at
<https://console.cloud.google.com/billing>.

## 2. Set a budget alert

Do this before creating anything that costs money. A budget **sends email; it
does not stop spending**.

```sh
gcloud services enable billingbudgets.googleapis.com
gcloud billing budgets create \
  --billing-account="$BILLING_ACCOUNT" \
  --display-name="wow-forever-ah" \
  --budget-amount=40USD \
  --filter-projects="projects/$PROJECT_ID" \
  --threshold-rule=percent=0.5 \
  --threshold-rule=percent=0.9 \
  --threshold-rule=percent=1.0
```

If your billing account isn't in US dollars, change the currency.

## 3. Run the bootstrap

Terraform on your PC uses your own login. The state bucket is created by hand
because Terraform needs it before it can start; the first apply adopts it.

```sh
gcloud auth application-default login
gcloud auth application-default set-quota-project "$PROJECT_ID"
gcloud services enable cloudresourcemanager.googleapis.com serviceusage.googleapis.com \
  iam.googleapis.com storage.googleapis.com

gcloud storage buckets create "gs://$PROJECT_ID-tfstate" \
  --location="$REGION" --uniform-bucket-level-access --public-access-prevention

export TF_VAR_project_id="$PROJECT_ID" TF_VAR_region="$REGION"
terraform -chdir=deploy/terraform/bootstrap init -backend-config="bucket=$PROJECT_ID-tfstate"
terraform -chdir=deploy/terraform/bootstrap apply
```

Before typing `yes`, check the plan says **1 to import** and **0 to destroy**.
If it fails saying an API isn't enabled, wait a minute and apply again.

## 4. Create the approval gate

**Do this before step 5.** If the `production` environment doesn't exist,
GitHub creates it with no approval the first time the workflow uses it.

```sh
REPO=jeremydwelch/wow-forever-ah
gh api -X PUT "repos/$REPO/environments/production" --input - <<EOF
{
  "prevent_self_review": false,
  "reviewers": [{"type": "User", "id": $(gh api user --jq .id)}],
  "deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}
}
EOF
gh api -X POST "repos/$REPO/environments/production/deployment-branch-policies" \
  -f name=main -f type=branch
```

Check it in the repository under **Settings → Environments → production**: you
are a required reviewer, and only `main` may deploy.

Also protect `main` (**Settings → Rules → Rulesets**) if it isn't already:
require a pull request, and block force pushes.

## 5. Give GitHub the IDs

```sh
terraform -chdir=deploy/terraform/bootstrap output -json github_variables |
  jq -r 'to_entries[] | "\(.key) \(.value)"' |
  while read -r name value; do
    gh variable set "$name" --repo "$REPO" --body "$value" </dev/null
  done
gh variable list --repo "$REPO"       # six GCP_* variables
```

These are repository **variables**, not secrets. The workflow is now live.

## 6. Create the database

Merge the pull request if you haven't, then:

```sh
gh workflow run terraform.yml --repo "$REPO" --ref main
```

1. Open the run in the **Actions** tab. When `plan` finishes, read the plan on
   the run's summary page. The first one should be **13 to add, 0 to change,
   0 to destroy**.
2. Choose **Review deployments → production → Approve**.
3. `apply` takes 10–20 minutes. **Billing for the database starts here.**

## 7. Run the migrations

The database only accepts connections through a Cloud SQL connector. On your PC
that's the Cloud SQL Auth Proxy, which uses your login from step 3.
[Install it](https://cloud.google.com/sql/docs/postgres/sql-proxy#install),
then start it in a second terminal:

```sh
cloud-sql-proxy --port 5434 "PROJECT_ID:us-central1:ah-prod"   # your project and region
```

In the first terminal:

```sh
secret() { gcloud secrets versions access latest --secret="$1-db-password" --project="$PROJECT_ID"; }

DATABASE_URL="postgres://ah_owner:$(secret ah-owner)@localhost:5434/ah?sslmode=disable" \
AH_SCRAPER_DB_PASSWORD="$(secret ah-scraper)" \
AH_CATALOG_DB_PASSWORD="$(secret ah-catalog)" \
AH_ANALYZER_DB_PASSWORD="$(secret ah-analyzer)" \
AH_API_DB_PASSWORD="$(secret ah-api)" \
  go run ./cmd/migrate up
```

It should apply every migration and enable login for four roles.
`sslmode=disable` covers only the hop to the proxy on your own PC; the proxy
encrypts the rest.

## From now on

- **Change infrastructure:** open a pull request that edits
  `deploy/terraform/prod`, read the plan on the run's summary page, merge,
  approve. Never run `terraform apply` on `prod` by hand.
- **Terraform needs a new permission or API:** add it to
  `deploy/terraform/bootstrap` and repeat the `init` and `apply` from step 3.
- **Rotate database passwords:** change `db_password_version` in `prod`, apply,
  then repeat step 7.
- **Disk:** starts at 20 GB and grows up to 100 GB (`db_disk_limit_gb`). At the
  limit, writes fail. It can never shrink.

## If something fails

| Message | Cause |
|---|---|
| `plan` is skipped | `GCP_PROJECT_ID` isn't set (step 5), or the pull request is from a fork or Dependabot |
| `The given credential is rejected by the attribute condition` | The repository was recreated, so its ID changed: update `github_repository_id` in bootstrap |
| `Permission 'iam.serviceAccounts.getAccessToken' denied` | Bootstrap was applied less than ~5 minutes ago, or `apply` ran outside `main` / `production` |
| `Saved plan is stale` | Something else was applied since the plan: re-run the whole workflow |
| `Error acquiring the state lock` | A run was cancelled mid-apply. Make sure none is running, then in `deploy/terraform/prod` run the step 3 `init` and `terraform force-unlock ID` with the ID shown |
| A run on `main` stays pending | An earlier run is still waiting for approval: approve or reject it |
| Owner login fails after an interrupted apply | The stored and actual passwords may differ: rotate them (above) |
