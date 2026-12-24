# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in PLAN.md. Top of a list = do next.

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Before the analyzer

- raw: measure listing lifetimes and `time_left` bands in production, by hand ([brief](docs/briefs.md#measure-listing-lifetimes))
- auction: move domain types out of the API client ([brief](docs/briefs.md#domain-types))
- jobs: share startup code between run-once jobs ([brief](docs/briefs.md#shared-job-startup))
- store: query for the listings in one snapshot ([brief](docs/briefs.md#read-a-snapshot))
- catalog: refresh rows before they are 30 days old ([brief](docs/briefs.md#catalog-refresh))
- gcp: Terraform module for Cloud Run jobs ([brief](docs/briefs.md#terraform-job-module))
- gcp: catalog as a weekly Cloud Run job
- storage: re-measure hourly raw growth after #20, update the 30-day estimate
- make: one `verify` command that matches CI ([brief](docs/briefs.md#make-verify))
- docs: fix statements that contradict the code ([brief](docs/briefs.md#docs-that-contradict-the-code))
- docs: split PLAN.md by component ([brief](docs/briefs.md#split-planmd))
- claude: block reading `.env`, format Go on edit ([brief](docs/briefs.md#claude-guardrails))
- blizzard: retry token requests, cap `Retry-After`, split `Client.do` ([brief](docs/briefs.md#api-client-retries))
- ci: fail on complex functions, after splitting migrate's `run` ([brief](docs/briefs.md#complexity-limit))
- claude: skills for migrations, jobs and PRs ([brief](docs/briefs.md#claude-skills))

### Analyzer v1

Design: PLAN.md §5.5 and [docs/sales-inference.md](docs/sales-inference.md).

- store: migration for the outcome, stats and progress tables, with daily partitions
- analysis: pure price stats per item and snapshot
- analysis: pure sales inference ([rules](docs/sales-inference.md))
- store: query for the earlier versions of listings that went away
- analyzer: run-once job over unprocessed snapshots, oldest first
- analyzer: create and drop derived partitions
- analyzer: daily rollups, built from raw
- gcp: analyzer as a Cloud Run job, every 15 minutes
- analysis: synthetic market generator for tests
- analysis: market value with confidence
- analysis: flip deals (needs the AH cut and deposit formula)
- analyzer: `reprocess` command and versioned rebuilds (PLAN.md §5.2)

### After Analyzer v1

- claude: move area rules into per-directory CLAUDE.md files ([brief](docs/briefs.md#directory-rules))
- claude: try a cold start and fix what it trips on ([brief](docs/briefs.md#cold-start-test))
- probe: delete discover, static and watch ([brief](docs/briefs.md#trim-cmdprobe))
- probe: simplify find and reagents ([brief](docs/briefs.md#simplify-probe-find-and-reagents))
- scraper: store every ruleset's name and status ([brief](docs/briefs.md#ruleset-names))
- store: remove the `snapshot_ingested` notification, which nothing listens to
- go: share the duplicated `sleep` and integer-narrowing helpers

## Plans

Features and ideas. When one is ready, break it into tasks above.

- Google Cloud setup (by hand): project, billing budget + alerts, region
- Google Cloud hosting (PLAN.md §6): Cloud SQL, jobs + Scheduler, api, Firebase, deploy workflow
- Phase 1 wrap-up: check PLAN.md §7 acceptance, list what's missing
- API + web v1 (Phase 3); write `web/CLAUDE.md` first
- Crafting profit (Phase 4)
- Go public (Phase 5): domain on Cloudflare, attribution, privacy policy
- Nightly Blizzard API smoke test in Actions, with its own API client
- Alert when houses stop updating: runs still succeed, so nothing is sent today
- Backtest flip signals (Phase 6)
- EU region (Phase 7): two scrapers starting together can collide creating partitions
- Open: AH cut/deposit formula (check in game)
- Open: license, site name/domain
- Open: ask Blizzard whether daily aggregates fall under the 30-day limit
