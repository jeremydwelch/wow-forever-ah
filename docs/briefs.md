# Task briefs

Context for tasks in [TASKS.md](../TASKS.md) that need more than one line. The PR
that finishes a task deletes its brief. Written 2026-12-24: check against the code
before you start.

## Swallowed error

- **Why:** a failed query looks like "never fetched", because
  `Raw.LatestLastModified` checks `t == nil` before `err`. Confirmed with a
  cancelled context.
- **Where:** `internal/store/raw.go`.
- **Done when:** only `pgx.ErrNoRows` means "none", and a test covers a failed
  query.

## Stuck suspect

- **Why:** if a house loses over half its listings for good, it's marked suspect
  until its old snapshots expire. In a simulation that was all 696 hours of 29
  days. The analyzer would ignore the house all that time.
- **Where:** `internal/ingest/validate.go`, and `RecentRowCounts` in
  `internal/store/queries/raw.sql`.
- **Done when:** a drop that lasts a few snapshots becomes normal, a one-hour
  glitch is still suspect, and both are tested.

## Docs that contradict the code

- **Why:** Claude trusts what it reads.
- **Fix:**
  - `README.md`: says Phase 0, but the scraper already has a release workflow.
  - `PLAN.md` §5.4: catalog scheduling is Cloud Scheduler, not cron or Kubernetes.
  - `PLAN.md` §5.5: uses the last `time_left`, which we stopped storing in #20.
  - `PLAN.md` §5.9: plans an `images.yml`, but `deploy.yml` builds the image.
  - `PLAN.md` §7 Phase 1: rebuilt snapshots are exact except for `time_left`.
  - `PLAN.md` §5.2, `compose.yaml`, `payloads.go`: say payloads never leave the
    machine. Production stores them in a Cloud Storage bucket.
  - `docs/discovery.md`: its recommended poll interval is out of date. We run
    hourly.
  - `internal/blizzard/client.go`: calls `static-forever` unverified.
  - `deploy/terraform/prod/database.tf`: says backups stay inside the 30-day
    limit. They don't (`PLAN.md` §5.2, Backups).
- **Done when:** each is fixed or removed. Don't reorganize here.

## Split PLAN.md

- **Why:** it's 40 KB, and mixes design, decisions and finished work.
- **Do:**
  - `PLAN.md`: goal, diagram, phases, open questions, and which file to read when.
  - `docs/design/`: one file each for data model, scraper, catalog, analyzer, API,
    web and hosting.
  - `docs/decisions.md`: date, decision, reason.
- **Done when:** nothing is said twice, and every `PLAN.md §` reference in the
  repo points to the right place. Shorten as you move, but keep every fact. Don't
  change the design.

## Claude guardrails

- **Why:** "never print `.env`" and "run gofmt" are only written rules.
- **Do,** in `.claude/settings.json`:
  - Block reading `.env`, but not `.env.example`. This stops accidents, not a
    script that opens the file.
  - Run `gofmt -w` after each edit to a `.go` file.
- **Done when:** both are tried and work. Use a dummy `.env`.

## make verify

- **Why:** `make check` needs `.env` and skips lint, so cloud sessions can't use it.
  CI also uses the newest golangci-lint instead of a pinned one.
- **Do:** `make verify` runs gofmt, vet, `sqlc diff`, lint, race tests and build. It
  uses `TEST_DATABASE_URL` if set, or else starts the compose database. Pin
  golangci-lint. Remove `make check`.
- **Done when:** it passes in the cloud and on the laptop, CI runs the same steps,
  and CLAUDE.md says to run it before every push.

## API client retries

- **Why:** `Client.do` does too much (complexity 17) and has two gaps:
  - A failed token request isn't retried, so one blip ends a catalog run.
  - `Retry-After` has no limit, so a long wait can outlast the scraper's 25-minute
    timeout.
- **Where:** `internal/blizzard/client.go`. Split `once` too.
- **Done when:** both gaps are fixed and tested.

## Complexity limit

- **Why:** nothing checks that functions stay simple.
- **Do:** split `run` in `cmd/migrate/main.go` (complexity 26), one function per
  command. Then turn on `gocognit` with a limit of 15. Skip tests, generated code
  and, for now, `cmd/probe`.
- **Needs:** [API client retries](#api-client-retries).
- **Done when:** CI fails on a function over 15, and CLAUDE.md gives the limit.

## Shared job startup

- **Why:** `cmd/scraper` and `cmd/catalog` repeat the same untested startup code.
  The analyzer would be a third copy.
- **Do:** move it to one small package. Keep Blizzard credentials optional, since
  the analyzer needs none. Every job logs JSON and ends with "run finished", which
  the scraper's dashboard already reads.
- **Done when:** each `main.go` holds only what's special to it, and startup is
  tested once.

## Domain types

- **Why:** the database code imports the API client just for types like `Kind`. The
  analyzer and API would have to as well.
- **Do:** move `Kind`, factions, `Listing` and snapshot statuses to
  `internal/auction`, which imports none of our packages. Update `sqlc.yaml`.
- **Done when:** `internal/store` no longer imports `internal/blizzard` or
  `internal/ingest`, and nothing behaves differently.

## Terraform job module

- **Why:** each job repeats about 60 lines. The catalog and analyzer would make four
  copies.
- **Do:** one module in `deploy/terraform/modules/job`, with `moved` blocks so
  Terraform keeps the existing jobs. Loop over job names in `deploy.yml`.
- **Done when:** the plan shows no job destroyed or recreated.

## Catalog refresh

- **Why:** the API terms allow 30 days, but items and recipes are only refetched
  after a game update. Between updates they get older than that.
- **Where:** `StaleItemIDs` in `internal/store/queries/catalog.sql`, and
  `syncRecipesFor` in `internal/catalogsync/recipes.go`.
- **Do:** also refresh rows that would pass 30 days before the next weekly run,
  allowing for one missed run. Delete rows the API no longer has.
- **Done when:** a test with a fake clock shows nothing over 30 days old.

## Read a snapshot

- **Why:** the analyzer needs "the listings in snapshot N". Only a test has that
  query (`rebuildKind` in `raw_test.go`), and it reads every day of data. It would
  run 30 times an hour on the smallest database.
- **Do:** add it as a sqlc query that only looks at the 72 hours before the
  snapshot. Listings last at most 48. On 10 days of made-up data this read 60%
  less.
- **Done when:** the round-trip tests use it, and a test shows it skips old days.

## Sales inference

- **Why:** the plan in `PLAN.md` §5.5 won't work:
  - It needs the last `time_left`. Since #20 we only store the first.
  - A suspect snapshot closes missing listings and the next one reopens them. That
    looks like a wave of sales.
  - After a missed run, we know less about when a listing vanished.
- **Do:** write new rules, no code. Suggested: estimate expiry from the first
  `time_left` plus age, compare `ok` snapshots only, and lower confidence for
  longer gaps.
- **Done when:** each case has an example, and Analyzer v1 is split into tasks.

## Claude skills

- **Why:** some jobs touch many files, and each session has to work out the steps
  again.
- **Do:** three short skills: add a migration and query, add a run-once job, open a
  PR.
- **Needs:** [make verify](#make-verify), [shared job startup](#shared-job-startup)
  and [Terraform job module](#terraform-job-module).
- **Done when:** each has been used once on real work and corrected.

## Directory rules

- **Why:** CLAUDE.md loads on every prompt, even rules for areas not being touched.
- **Do:** move those to a `CLAUDE.md` in `internal/store`, `deploy/terraform` and
  later `web`. Keep safety, API terms and workflow at the top. Add what "done"
  means, and when to stop and ask: production, spending, retention, new
  dependencies.
- **Done when:** the top file is shorter and no rule was lost.

## Cold-start test

- **Why:** trying it is the only way to know the docs work.
- **Do:** start a new session with only "do the next task in TASKS.md". Note what it
  asked, got wrong or read for nothing.
- **Done when:** the docs that caused each problem are fixed. Repeat before Phase 3.

## Trim cmd/probe

- **Why:** 1,478 lines, mostly finished with. The findings are in
  `docs/discovery.md`.
- **Do:** delete `discover`, `static` and `watch`, and code only they use. Update the
  README.
- **Keep:** `find` (which house is which ruleset) and `reagents` (checks the vendor
  list after a game update).

## Simplify probe find and reagents

- **Why:** they hold the most complex functions we're keeping:
  `buildReagentsReport` (42), `runFind` (31), `allRecipes` (27).
- **Done when:** fetching, deciding and printing are separate, the deciding is
  tested, and the [complexity limit](#complexity-limit) covers `cmd/probe`.

## Ruleset names

- **Why:** the site needs ruleset names, but we store only ruleset 2, with no name.
- **Where:** `discover` in `internal/scraper/scraper.go`. Names come from
  `/data/wow/ruleset/{id}`, not the index.
- **Done when:** all four rulesets are stored with name and status.
