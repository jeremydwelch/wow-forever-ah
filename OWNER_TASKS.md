# Owner tasks

Things only the owner can do, grouped by where. One line each, most urgent first.
Delete a line when it's done, and put the answer in the file it names. Claude's work
is in [TASKS.md](TASKS.md).

## Phone or any browser

- Approve the waiting Release run for #37 (GitHub → Actions → Release → Review deployments), then the one for #40. The second can't start before the first.
- After the release that adds the catalog job, start its first run (Google Cloud console → Cloud Run → Jobs → catalog → Execute) instead of waiting for Wednesday. Check that it succeeds, and tell Claude how long it took.
- Read the database disk size on the "WoW Forever AH" dashboard on two days, and tell Claude both numbers. Needed for the 30-day storage estimate (PLAN.md, Risks), which predates #20.
- Ask Blizzard whether daily aggregates (such as a median price per item) fall under the 30-day limit (PLAN.md, open question 4). Decides how much price history the site can show; needed before going public.
- Check the Google Cloud bill after the first month.
- Pick a license for the repo (PLAN.md, open question 7).
- Pick a site name and domain, without Blizzard trademarks (PLAN.md, open question 5). Needed before going public.

## In game

- Note which auction durations are offered. Guides say 12, 24 and 48 hours; the sales rules depend on it.
- Note the deposit for one item at each duration, with its vendor price and quantity. Needed for flip deals.
- Sell something and note the price and what arrived in the mail, which gives the auction house cut. Guides say 5%, or 15% at Blackwater. Needed for flip deals.
- Find out which houses are PvP, Roleplay and Roleplay PvP (PLAN.md, open question 1). Needs a player on each.

## PC

- Measure how long listings last. Copies a week of house 114's payload files, about 400 MB, and deletes them after. Paste the output to Claude. Needed before the sales rules are coded.

  ```sh
  mkdir -p data/lifetimes
  gcloud storage cp -r "gs://$PROJECT_ID-payloads/us/114" data/lifetimes/
  go run ./cmd/probe lifetimes -dir data/lifetimes/114/regular
  go run ./cmd/probe lifetimes -dir data/lifetimes/114/commodities
  rm -r data/lifetimes
  ```
