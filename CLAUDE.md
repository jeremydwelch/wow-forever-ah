# CLAUDE.md

Guidance for Claude Code sessions in this repo, on the laptop or in the cloud
(claude.ai/code, the mobile app). PLAN.md has the overall design
and says which file in `docs/` to read before changing a component. Decisions and
their reasons are in docs/decisions.md: add a row when you make one.

## What this is

A public website that analyzes WoW Forever auction houses: a Go scraper polls
Blizzard's Game Data API hourly, Postgres keeps price history, an analyzer
precomputes results, and a Go API + React/Vite/TS web app serve them. US first;
`region` is on every record.

Layout: `cmd/` (scraper, catalog, analyzer, api, migrate, probe), `internal/` (auction,
blizzard, ingest, analysis, analyzer, httpapi, job, scraper, catalog, catalogsync, store, money,
config, harvest; markettest is for tests only), `web/` (the site; read `web/CLAUDE.md`), `addon/` (our game addon; read `addon/README.md`), `migrations/` (goose SQL, embedded), `deploy/compose.yaml`, `deploy/terraform/` (Google Cloud).

## Keep it simple

This covers replies, docs, PRs, comments and code.

- Answer first. Short sentences, common words. Explain technical terms.
- Say each thing once. Link instead of repeating.
- Docs say what is true now and why, not how we got there.
- PRs: what changed, why, how it was tested. A few lines each.
- Comments explain why, and only when the code can't.
- Code: small, tested functions with few branches: CI fails when `gocognit` scores
  one over 15. Prefer pure functions (see `internal/ingest`) with thin I/O around
  them. Pick the plainest solution that works. Add a package, interface or
  dependency only when it's needed now.
- Cut words, not facts. Keep numbers, limits, risks, failures and anything not
  verified.

## How we work

- **Small PRs, one concern each.** The owner squash-merges, so for stacked PRs
  rebase with `git rebase --onto origin/main <old-base>` after the base merges.
  When the owner asks for a change, open its PR without asking again. Merge only
  with the owner's permission.
- **Open every PR as a draft** (`gh pr create --draft`). Mark it ready
  (`gh pr ready`) once the work is finished, its description is current and CI passes.
- **Then expect one review.** Marking a PR ready starts the `Claude review` workflow,
  which comments within 30 minutes. Wait for it, then answer every inline comment in
  its thread: fix it and name the commit, or say why not. Check each finding first,
  as the reviewer can be wrong. Later pushes aren't reviewed again, and don't ask for
  another review unless the owner wants one. What it looks for is in
  `.github/review-instructions.md`.
- **One job per service.** E.g. the catalog is split from the scraper. The scraper,
  catalog and analyzer are run-once jobs (`make scrape`, `make catalog`,
  `make analyze`), not services: no metrics, no healthz, they log a summary. All start
  through `internal/job`, and so does the API (`make api`), which runs until stopped. Cloud Scheduler
  runs them in production.
- **No trivial tests.** Skip tests for log formats and cosmetic changes.
- The owner is comfortable with Go, Postgres and Kubernetes but new to frontend:
  explain frontend choices (React, Vite, TS tooling) more than backend ones.

## Tracking work

`TASKS.md` lists what to do next: **Tasks** (one PR each) and **Plans**
(features and ideas). Keep every entry to one line. If a task needs context, link
to a short section in `docs/briefs.md` (why, where, done when) and read it before
starting. A PR that finishes a task deletes its line and its brief. When asked to
plan a feature, add its tasks there, in order. Edit only the lines you mean to,
to keep merges clean.

`OWNER_TASKS.md` lists what only the owner can do: approvals, in-game checks, runs on
their PC. When you're blocked on one, add a line there, under where it can be done.

## Code conventions

- **SQL goes through sqlc** (`internal/store/queries` -> `internal/store/db`,
  one store file per schema). Don't hand-write pgx query code. Run `make sqlc`
  after changing queries; CI fails if generated code is stale.
- **Migrations: goose**, embedded SQL in `migrations/`. `cmd/migrate` also sets
  role passwords. Don't propose switching migration tools.
- **PostgreSQL 17, no extensions.** Plain Postgres so any host works.
- Raw layer (scraper-owned, append-only) stays strictly separate from derived
  data (analyzer-owned, rebuildable from raw). Each layer has its own schema
  and role.
- Logs via `slog`. Metrics, for long-running services only, via
  `prometheus/client_golang`.
- Pinned versions, bump only in their own PR: Go 1.26.12 (go.mod), sqlc
  v1.31.1 and golangci-lint v2.16.0 (Makefile), Terraform 1.17.3 (terraform.yml).
- **Terraform:** `bootstrap` is applied by hand, `prod` only by the Terraform
  workflow after approval (`docs/google-cloud-setup.md`). Plans are public:
  pass secrets only through ephemeral values and `_wo` arguments.

## Domain facts (don't re-derive)

- WoW Forever has **no realms**, only rulesets; auction houses are
  region-wide. The API doesn't map houses to rulesets: the owner's table is in
  `web/src/lib/house.ts`. The owner plays Normal Horde, house 114.
- Every house's data updates **hourly, all together**, at a minute that drifts
  (:32, later :15). The scraper starts about 5 minutes later. When the minute moves,
  change `scrape_minute` ([how](docs/design/scraper.md#moving-the-start-time)). It uses `If-Modified-Since` (304 when unchanged).
- About half of AH gear IDs 404 in `static-forever-us`; fall back to
  `static-classic1x-us`.
- What a vendor pays is `catalog.items.vendor_pays`. The API's `sell_price` is wrong for
  some items, and deposits use it.
- Vendor reagents are a list made from EG Link: `internal/catalog/vendor_items.json`.
  Unit vendor price = `purchase_price / purchase_quantity`.
- Auctions last 2, 8 or 24 hours. The AH cut is 5%, or 15% at the neutral house
  (Blackwater), where the deposit is also 5 times higher. `analysis.Deposit` works
  it out; it's only lost if the item doesn't sell.

## API terms (must hold)

- Blizzard API terms §2(r): **at most 30 days** of API data. Retention is a
  per-layer setting. Raw is 29 days, because whole days are deleted and 30 would
  overshoot. No long-term raw archive. Daily price stats are our own
  analysis and have no limit ([why](docs/decisions.md)).
- No public data dumps or third-party API. No Blizzard trademarks in the site
  name or URL.

## Secrets

- The website's password is only in Secret Manager. Never write it in the repo.
- Credentials live only in the git-ignored `.env` (mode 0600, see
  `.env.example`). Never commit, print or paste them.
- **Cloud sessions have no Blizzard credentials and no production database.**
  Don't run the scraper, catalog or probe there. Tests never call Blizzard;
  they use recorded payloads.

## Build and test

```sh
go test ./...        # unit tests; database tests skip without TEST_DATABASE_URL
make verify          # everything CI runs for Go
make verify-web      # the same for web/ (needs Node 22)
```

Run `make verify` before every push. It checks gofmt, build, vet, `sqlc diff`,
golangci-lint and `go test -race`. It uses the database in `TEST_DATABASE_URL`,
or else starts the compose one, which needs `.env`.

**Cloud sessions:** a SessionStart hook (`.claude/settings.json`) runs
`scripts/cloud-test-db.sh`, which starts a throwaway `postgres:17` container
and exports `TEST_DATABASE_URL`, so `go test -race ./...` runs the database
tests too. If it failed, run the script by hand and read its output.

**Laptop:** containers run under **colima** (`colima start`), not system
Docker. Never use `sudo` or `systemctl` for Docker. `make up`, `make db` and
`make verify` work as-is.
