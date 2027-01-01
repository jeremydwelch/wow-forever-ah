# Google Cloud setup

One-time steps to connect this repository to Google Cloud, then create the
database. Allow about an hour, including 10–20 minutes while Google creates
the instance.

**There is no key or credentials file to create.** GitHub signs a short-lived
token for each workflow job, and Google exchanges it for temporary credentials
(Workload Identity Federation). GitHub stores only a few IDs, none secret.

| | `deploy/terraform/bootstrap` | `deploy/terraform/prod` |
|---|---|---|
| Creates | APIs, state bucket, GitHub sign-in, three service accounts, alert email | private network, Cloud SQL, database passwords, image registry, migrate and scraper jobs, hourly schedule, alerts, dashboard |
| Applied by | you, from your PC | the Terraform workflow, after you approve |

The service accounts are `terraform-plan` (read-only, used by pull requests),
`terraform-apply` and `github-deploy` (both used only by an approved job on
`main`).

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
export REGION=us-west1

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
export TF_VAR_alert_email=you@example.com   # where alerts go; never commit it
terraform -chdir=deploy/terraform/bootstrap init -backend-config="bucket=$PROJECT_ID-tfstate"
terraform -chdir=deploy/terraform/bootstrap apply
```

Before typing `yes`, check the plan says **1 to import** and **0 to destroy**.
If it fails saying an API isn't enabled, wait a minute and apply again.

Then create the empty state file for `prod`. The first `init` writes it, and the
read-only account that plans pull requests can't. This creates nothing else:

```sh
terraform -chdir=deploy/terraform/prod init -backend-config="bucket=$PROJECT_ID-tfstate"
```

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
gh variable list --repo "$REPO"       # eight GCP_* variables
```

These are repository **variables**, not secrets. The workflows are now live.

## 6. Create the database

With the pull request merged:

```sh
gh workflow run terraform.yml --repo "$REPO" --ref main
```

1. Open the run in the **Actions** tab. When `plan` finishes, read the plan on
   the run's summary page. The first one should be **54 to add, 0 to change,
   0 to destroy**.
2. Choose **Review deployments → production → Approve**.
3. `apply` takes 10–20 minutes. **Billing for the database starts here.**

The scraper's schedule starts now too. Its runs fail until step 8 is done;
that's harmless.

## 7. Add the Blizzard credentials

Terraform created both secrets with a placeholder. Add the real values from your
`.env`; jobs use the newest version:

```sh
for name in BLIZZARD_CLIENT_ID BLIZZARD_CLIENT_SECRET; do
  secret=$(echo "$name" | tr 'A-Z_' 'a-z-')
  (set -a; . ./.env; printenv "$name") | tr -d '\n' |
    gcloud secrets versions add "$secret" --data-file=- --project="$PROJECT_ID"
done
```

Set the website's password the same way. It starts as a random one, so until you
do this nobody can get in. The repository is public: don't write the password in it.

```sh
read -rs SITE_PASSWORD    # type it, then Enter; it isn't shown
printf %s "$SITE_PASSWORD" | gcloud secrets versions add site-password --data-file=- --project="$PROJECT_ID"
```

## 8. Deploy

The database has only a private address, so your PC can't reach it. The deploy
workflow builds the image, runs `cmd/migrate` as a Cloud Run job, then gives the
scraper, catalog and analyzer jobs and the website the same image:

```sh
gh workflow run deploy.yml --repo "$REPO" --ref main
```

Approve it like step 6. The job's log should show every migration applied and
login enabled for four roles:

```sh
gcloud logging read 'resource.type="cloud_run_job" resource.labels.job_name="migrate"' \
  --limit 30 --format 'value(textPayload)'
```

Then run the scraper once instead of waiting for its schedule:

```sh
gcloud run jobs execute scraper --region "$REGION" --project "$PROJECT_ID" --wait
gcloud logging read 'resource.type="cloud_run_job" resource.labels.job_name="scraper"' \
  --limit 5 --format json --project "$PROJECT_ID" | jq -c '.[].jsonPayload'
```

The newest line should say `run finished` with `failed: 0`. A run started just
before the houses update may wait up to 15 minutes for it.

The analyzer runs every hour, 20 minutes after the scraper, and needs no first run. The catalog job runs
on Wednesdays. Start its first run now; it can take hours,
so this doesn't wait for it:

```sh
gcloud run jobs execute catalog --region "$REGION" --project "$PROJECT_ID"
```

The website's address:

```sh
gcloud run services describe site --region "$REGION" --project "$PROJECT_ID" --format 'value(status.url)'
```

## 9. Connect the domain

The site's address is `auctions.juiceboxapps.com`. Do this before approving the
Terraform run that adds it: Google only maps a domain for an account that owns it.

1. In [Search Console](https://search.google.com/search-console), add
   `juiceboxapps.com` as a **Domain** property. Add the TXT record it shows in
   Cloudflare (name `@`), then choose **Verify**. Keep the record: Google checks again.
2. In that property, open **Settings → Users and permissions → Add user**. Add the
   account below as an **Owner**, because Terraform creates the mapping as it:

   ```sh
   echo "terraform-apply@$PROJECT_ID.iam.gserviceaccount.com"
   ```
3. In Cloudflare, add a **CNAME** record: name `auctions`, target
   `ghs.googlehosted.com`, **DNS only** (grey cloud). Cloudflare's proxy can stop
   Google from issuing the certificate.

After the apply, the certificate usually takes under an hour, but can take a day.
Until then the new address shows a certificate error; the `run.app` one still works.
Check it with:

```sh
gcloud beta run domain-mappings describe --domain auctions.juiceboxapps.com \
  --region "$REGION" --project "$PROJECT_ID"
```

## From now on

- **Change the website's password:** add a version as in step 7, then run the deploy
  workflow, because a running site keeps the old one. Everyone has to sign in again.
- **Dashboard:** <https://console.cloud.google.com/monitoring/dashboards>, named
  "WoW Forever AH". Alerts are emailed when a job fails, when no scrape has
  succeeded for 2.5 hours, when a house hasn't updated for 12 hours, and when the
  database disk nears its limit.
- **Release:** merging a change to Terraform, the Go code or migrations starts
  the Release workflow. It applies Terraform, then deploys, asking for your
  approval before each and skipping what hasn't changed. If Terraform fails or
  you reject it, nothing is deployed. Whatever a release left out is included in
  the next one.
- **Deploy anyway:** `gh workflow run deploy.yml --ref main` skips Terraform.
- **Pause the scraper:** `gcloud scheduler jobs pause scraper --location "$REGION"`,
  and `resume` to restart it.
- **Rebuild past prices** after a fix to the analyzer (leave out `-house` for all):
  `gcloud run jobs execute analyzer --region "$REGION" --args=-reprocess-from=2027-01-01,-house=114 --wait`.
  It only marks the days. The hourly runs do the work, and log `hours_left` and
  `days_left`. If it fails with "another run is in progress", try again later.
- **Backtest [sales a day](design/analyzer.md#backtest):** start it 5 to 15 minutes after the
  scraper, so it's done before the next scrape. If it's still running when the hourly
  analyzer starts, that run is skipped and the next one catches up.

  ```sh
  gcloud run jobs execute analyzer --region "$REGION" --args=-backtest,-house=114 --wait
  gcloud logging read 'resource.labels.job_name="analyzer" AND jsonPayload.backtest:*' \
    --limit 1 --format='json(jsonPayload.backtest)'
  ```
- **Change infrastructure:** open a pull request that edits
  `deploy/terraform/prod`, read the plan on the run's summary page, merge,
  approve. Never run `terraform apply` on `prod` by hand.
- **Terraform needs a new permission or API:** add it to
  `deploy/terraform/bootstrap` and repeat the `init` and `apply` from step 3.
- **Rotate database passwords:** change `db_password_version` in `prod`, apply,
  then run the deploy workflow, which sets them on the service roles.
- **Database access from your PC:** none, on purpose. If you need it later, add a
  small VM without a public address, reached through an IAP tunnel, and delete it
  when you're done.
- **Disk:** starts at 20 GB and grows up to 100 GB (`db_disk_limit_gb`). At the
  limit, writes fail. It can never shrink.

## If something fails

| Message | Cause |
|---|---|
| `plan` is skipped | `GCP_PROJECT_ID` isn't set (step 5), or the pull request is from a fork or Dependabot |
| `Error loading state` ... `default.tflock` ... `storage.objects.create` denied | The `prod` state file doesn't exist yet: run the `prod` `init` at the end of step 3 |
| `The given credential is rejected by the attribute condition` | The repository was recreated, so its ID changed: update `github_repository_id` in bootstrap |
| `Permission 'iam.serviceAccounts.getAccessToken' denied` | Bootstrap was applied less than ~5 minutes ago, or `apply` ran outside `main` / `production` |
| `Saved plan is stale` | Something else was applied since the plan: re-run the whole workflow |
| `Error acquiring the state lock` | A run was cancelled mid-apply. Make sure none is running, then in `deploy/terraform/prod` run the step 3 `init` and `terraform force-unlock ID` with the ID shown |
| A run on `main` stays pending | An earlier run is still waiting for approval: approve or reject it |
| `Caller is not authorized to administer the domain` | `terraform-apply` isn't an owner of the domain in Search Console (step 9) |
| Owner login fails after an interrupted apply | The stored and actual passwords may differ: rotate them (above) |
