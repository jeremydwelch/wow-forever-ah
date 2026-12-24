# Task briefs

Context for tasks in [TASKS.md](../TASKS.md) that need more than one line: why,
where, and when it's done. The PR that finishes a task deletes its line there
and its section here. Findings are from the 2026-12-24 review; check them
against the code before you start.

## Swallowed error

- **Why:** `Raw.LatestLastModified` tests `t == nil` before `err`, and `t` is
  also nil when the query fails. A database error comes back as "never
  fetched", so the scraper polls unconditionally instead of reporting it.
  Confirmed with a cancelled context: zero time, nil error.
- **Where:** `internal/store/raw.go`.
- **Done when:** only `pgx.ErrNoRows` means "none", and a test covers the
  failing query.

## Stuck suspect

- **Why:** a snapshot is suspect below half the median of recent `ok` snapshots,
  and suspect ones never join that history. A house that shrinks for good is
  therefore suspect every hour until retention removes the old snapshots.
  Simulated: a drop to 45% stayed suspect for all 696 hours of 29 days. The
  analyzer would ignore that house throughout.
- **Where:** `internal/ingest/validate.go`, `RecentRowCounts` in
  `internal/store/queries/raw.sql`.
- **Done when:** a drop that holds for a few snapshots in a row becomes the new
  normal, a one-hour glitch is still suspect, and both have tests.

## Docs that contradict the code

- **Why:** a session trusts what it reads, so a wrong statement is worse than a
  missing one.
- **Fix:**
  - `README.md`: says "Phase 0"; the scraper is deployed by a release workflow.
  - `PLAN.md` §5.5: infers expiry from the last `time_left`, which isn't stored
    since PR #20 (see [Sales inference](#sales-inference)).
  - `PLAN.md` §7 Phase 1: the round trip is exact except for `time_left`.
  - `PLAN.md` §5.4: leaves catalog scheduling to cron or Kubernetes, then to
    Cloud Scheduler.
  - `PLAN.md` §5.9: plans an `images.yml`, but `deploy.yml` builds the image.
  - "Never copied off the box" (`PLAN.md` §5.2, `compose.yaml`, `payloads.go`):
    production writes payloads to a Cloud Storage bucket.
  - `docs/discovery.md`: its recommended poll interval was superseded by hourly
    runs.
  - `internal/blizzard/client.go`: calls `static-forever` unverified.
  - `deploy/terraform/prod/database.tf`: says backups stay inside the 30-day
    limit. See the backups note in `PLAN.md` §5.2.
- **Done when:** each is corrected or removed. No restructuring here.

## Split PLAN.md

- **Why:** 40 KB in one file, with paragraphs of up to 900 characters. CLAUDE.md
  says to read the relevant section, but finding it means loading most of the
  file, and design, decisions and finished work are mixed.
- **Shape:**
  - `PLAN.md`: goal, architecture diagram, phases, open questions, and an index
    that says when to read each file.
  - `docs/design/`: `data-model.md`, `scraper.md`, `catalog.md`, `analyzer.md`,
    `api.md`, `web.md`, `hosting.md`.
  - `docs/decisions.md`: dated, one short entry each: decision, reason, what
    would change it.
- **Done when:** nothing is stated in two files, finished phases are one line
  each, and every `PLAN.md §` reference in code, SQL, Terraform and CLAUDE.md
  points to the new place. Move text here; don't redesign.

## Claude guardrails

- **Why:** "never print `.env`" and "run gofmt" are only prose today.
- **Do, in `.claude/settings.json`:**
  - Deny reading `.env`, but not `.env.example`. `make` still loads it. This
    stops accidental reads, not a script that opens the file.
  - A PostToolUse hook that runs `gofmt -w` on an edited `.go` file.
- **Done when:** a session is refused when it tries to read a dummy `.env`, and a
  badly formatted edit ends up formatted.

## make verify

- **Why:** `make check` needs `.env` and skips golangci-lint, so cloud sessions
  can't use it and lint failures first show up in CI. CI also takes whatever
  golangci-lint is newest, against our pinned-versions rule.
- **Do:** `make verify` runs gofmt, vet, `sqlc diff`, lint, race tests and build.
  It uses `TEST_DATABASE_URL` if set, and otherwise starts the compose database.
  Pin golangci-lint in one place. Remove `make check`.
- **Done when:** it passes in a cloud session and on the laptop, CI runs the same
  steps, and CLAUDE.md names it as the check before every push.

## API client retries

- **Why:** `Client.do` mixes tokens, retries and waiting (cognitive complexity
  17), and hides two gaps:
  - a failed token request is never retried, so one blip at
    `oauth.battle.net` ends a catalog run;
  - `Retry-After` has no upper limit, so a long one can outlast the job's
    25-minute timeout.
- **Where:** `internal/blizzard/client.go`. Also split `once` into building the
  request, reading the body and building the response.
- **Done when:** both gaps have tests, and "retry, and after how long?" is a pure
  function.

## Complexity limit

- **Why:** simple functions are a house rule that nothing checks.
- **Do:** split `run` in `cmd/migrate/main.go` (complexity 26) into one function
  per command. Then enable `gocognit` with a limit of 15 in `.golangci.yml`,
  excluding tests, `internal/store/db` and, for now, `cmd/probe`.
- **Needs:** [API client retries](#api-client-retries), the only other function
  over the limit.
- **Done when:** CI fails on a function over 15, and CLAUDE.md gives the limit.

## Shared job startup

- **Why:** `cmd/scraper` and `cmd/catalog` repeat the same code for flags, `.env`,
  signals, the database, credentials, the API client and the lock. The analyzer
  would be the third copy. None of it is tested.
- **Do:** one small package that starts a run-once job and hands it what it needs.
  The analyzer needs no Blizzard credentials, so keep those separate. Every job
  logs JSON with a "run finished" summary, as the dashboard expects; the catalog
  prints text today.
- **Done when:** each `main.go` is little more than its own wiring, and "already
  running" and "missing `DATABASE_URL`" are tested once.

## Domain types

- **Why:** `Kind` and `House` live in `internal/blizzard`, the HTTP client, and
  `Listing` in `internal/ingest`. The store and its generated code import them,
  so the analyzer and API would depend on the scraper's packages too.
- **Do:** move `Kind`, the factions, `Listing` and the snapshot statuses to
  `internal/auction`, which imports nothing of ours. `blizzard` keeps only what
  the API sends. Update the `Kind` overrides in `sqlc.yaml`.
- **Done when:** `internal/store` no longer imports `internal/blizzard` or
  `internal/ingest`, and behavior is unchanged.

## Terraform job module

- **Why:** `migrate.tf` and `scraper.tf` repeat about 60 lines per job: service
  account, secrets, network, ignored image. The catalog and analyzer would make
  four copies.
- **Do:** a module in `deploy/terraform/modules/job`, with `moved` blocks. Have
  `deploy.yml` loop over the job names.
- **Done when:** the plan shows no job destroyed or recreated.

## Catalog refresh

- **Why:** the API terms cap data at 30 days, but items are refetched only when
  the game build changes, and recipes only once per build. Between patches, rows
  get older than that.
- **Where:** `StaleItemIDs` in `internal/store/queries/catalog.sql`,
  `syncRecipesFor` in `internal/catalogsync/recipes.go`.
- **Do:** also refresh anything that would pass 30 days before the next weekly
  run, with a margin for one missed run. Delete rows the API no longer has.
- **Done when:** tests with a fake clock show nothing older than 30 days after
  weekly runs with no build change.

## Read a snapshot

- **Why:** the analyzer needs "the listings in snapshot N", and that query exists
  only in a test (`rebuildKind` in `raw_test.go`). Without a time limit it reads
  every daily partition. On 10 days of synthetic data, limiting `observed_from`
  to the 72 hours before the snapshot read 60% fewer blocks; at 30 days the gap
  is wider. It runs 30 times an hour on the smallest Cloud SQL tier.
- **Do:** a sqlc query with that limit, and a store type for `ah_analyzer`. A
  listing lasts at most 48 hours, so 72 leaves a margin.
- **Done when:** the round-trip tests use the production query, and a test shows
  that old partitions are skipped.

## Sales inference

- **Why:** the design in `PLAN.md` §5.5 can't be built as written:
  - **Expired or sold?** It uses the last `time_left` band, but since PR #20 only
    the band a listing started with is stored.
  - **Suspect snapshots** still close every missing listing, and the next good one
    reopens them. Read naively, that looks like a wave of sales.
  - **Missed runs** widen the gap in which a listing vanished.
- **Do:** write the new rules, no code:
  - estimate expiry from the starting band plus the listing's age;
  - compare each `ok` snapshot with the previous `ok` one;
  - lower the confidence as the gap grows.
- **Done when:** the analyzer design has the rules with a worked example of each
  case, and Analyzer v1 is split into tasks.

## Claude skills

- **Why:** some work follows the same steps across many files, and each session
  rediscovers them. A new job touches `cmd/`, `compose.yaml`, the `Makefile`,
  Terraform and `deploy.yml`.
- **Do:** three short skills in `.claude/skills/`: add a migration and query, add
  a run-once job, and open a PR. The last one covers `make verify`, the
  description's headings and deleting the task's line and brief.
- **Needs:** [make verify](#make-verify), [shared job startup](#shared-job-startup)
  and [Terraform job module](#terraform-job-module), so the skills describe the
  final steps.
- **Done when:** each has been used once on real work and corrected.

## Directory rules

- **Why:** CLAUDE.md loads on every prompt, so Terraform rules cost context in a
  SQL task. The web app will add many more.
- **Do:** move rules that apply to one area into a `CLAUDE.md` in that directory
  (`internal/store`, `deploy/terraform`, later `web`), which loads only when a
  session works there. Keep safety rules, API terms and workflow at the top
  level, and add:
  - what "done" means: tests, `make verify`, docs, task line;
  - when to stop and ask: production, spending, retention, new dependencies.
- **Done when:** the top-level file is shorter and no rule was lost.

## Cold-start test

- **Why:** we can't tell whether the context works except by trying it.
- **Do:** start a new cloud session with only "do the next task in TASKS.md". Note
  what it asked, guessed wrong or read without needing.
- **Done when:** each problem is fixed in the file that should have prevented it.
  Repeat before Phase 3.

## Trim cmd/probe

- **Why:** 1,478 lines of discovery code, most of it finished with. The findings
  are in `docs/discovery.md`.
- **Do:** delete `discover`, `static` and `watch`, and what only they use, such as
  `blizzard.ParseAuctions` if `find` can use `DecodeAuctions`. Update the README.
- **Keep:** `find` (maps houses to rulesets) and `reagents` (checks the vendor
  list after a game update).

## Simplify probe find and reagents

- **Why:** `buildReagentsReport` (42), `runFind` (31) and `allRecipes` (27) are the
  most complex functions we're keeping.
- **Done when:** fetching, deciding and printing are separate, the decisions are
  tested, and `cmd/probe` is no longer exempt from the
  [complexity limit](#complexity-limit).

## Ruleset names

- **Why:** the site labels houses by ruleset, but the scraper stores only ruleset 2
  and never a name or status, so `raw.rulesets.name` is always null.
- **Where:** `discover` in `internal/scraper/scraper.go`. Names come from
  `/data/wow/ruleset/{id}`; the index has only IDs.
- **Done when:** all four rulesets are stored with name and status.
