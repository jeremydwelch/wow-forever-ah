# Owner tasks

Things only the owner can do, grouped by where. One line each, most urgent first.
Delete a line when it's done, and put the answer in the file it names. Claude's work
is in [TASKS.md](TASKS.md).

## Phone or any browser

- Before approving the Terraform run that adds `auctions.juiceboxapps.com`: verify the domain, make `terraform-apply` an owner, and add the DNS record ([step 9](docs/google-cloud-setup.md#9-connect-the-domain)).
- After the release that adds the site: approve Terraform, set the password ([step 7](docs/google-cloud-setup.md#7-add-the-blizzard-credentials)), then approve the deploy.
- After the release that adds the analyzer job, open its first run (Google Cloud console → Cloud Run → Jobs → analyzer) and tell Claude the `run finished` line. It shows how long real data takes on the small database.
- After the release that adds the catalog job, start its first run (Google Cloud console → Cloud Run → Jobs → catalog → Execute) instead of waiting for Wednesday. Check that it succeeds, and tell Claude how long it took.
- Read the database disk size on the "WoW Forever AH" dashboard on two days, and tell Claude both numbers. Needed for the 30-day storage estimate (PLAN.md, Risks), which predates #20.
- Ask Blizzard whether the 30-day limit covers anonymous auction data, and daily aggregates made from it such as a median price per item (PLAN.md, open question 4). We keep daily stats for now; a yes means deleting those over 30 days old. Needed before going public.
- Check the Google Cloud bill after the first month.
- Pick a license for the repo (PLAN.md, open question 7).
- Pick a site name, without Blizzard trademarks (PLAN.md, open question 5). Needed before going public.

## In game

- Note the deposit for one item at each duration (2, 8 and 24 hours), with its vendor price and quantity. Needed for flip deals.

## PC

- Measure how long listings last. Copies a week of house 114's payload files, about 400 MB, and deletes them after. Paste the output to Claude. Needed before the sales rules are coded.

  ```sh
  mkdir -p data/lifetimes
  gcloud storage cp -r "gs://$PROJECT_ID-payloads/us/114" data/lifetimes/
  go run ./cmd/probe lifetimes -dir data/lifetimes/114/regular
  go run ./cmd/probe lifetimes -dir data/lifetimes/114/commodities
  rm -r data/lifetimes
  ```
