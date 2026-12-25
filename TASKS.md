# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Before the analyzer

- probe: measure listing lifetimes and `time_left` bands from payload files ([brief](docs/briefs.md#measure-listing-lifetimes))
- claude: correct the `add-migration` and `add-job` skills after their first real use

### Analyzer v1

**On hold** until the owner agrees on the [plan](docs/design/analyzer-plan.md): don't start these.

Design: [docs/design/analyzer.md](docs/design/analyzer.md) and [docs/sales-inference.md](docs/sales-inference.md).

- store: migration for the [derived tables](docs/design/data-model.md#derived-layer-rebuildable), their partitions and retention; reuse what fits from PR #58
- analysis: pure price and supply facts for one snapshot
- analyzer: run-once job that rewrites `item_now` and creates and drops partitions
- gcp: analyzer as a Cloud Run job, after each hourly scrape
- analyzer: commodity hours, without sales
- analyzer: finished days from raw, without sales
- analysis: market value with confidence (formula to agree on first)
- analysis: pure sales inference, after the lifetimes are measured ([rules](docs/sales-inference.md))
- analyzer: `reprocess` command ([design](docs/design/analyzer.md#reprocessing))
- analyzer: sales in hours and days, then reprocess all raw data; from about 2027-01-21 the oldest days are lost
- analysis: synthetic market generator for tests
- analysis: flip deals (needs the deposit formula)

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
- Google Cloud hosting ([design](docs/design/hosting.md)): Cloud SQL, jobs + Scheduler, api, Firebase, deploy workflow
- Phase 1 wrap-up: check its acceptance criteria in PLAN.md, list what's missing
- API + web v1 (Phase 3); write `web/CLAUDE.md` first
- Crafting profit (Phase 4)
- Go public (Phase 5): domain on Cloudflare, attribution, privacy policy ([brief](docs/briefs.md#privacy-policy))
- Nightly Blizzard API smoke test in Actions, with its own API client
- Alert when houses stop updating: runs still succeed, so nothing is sent today
- Backtest flip signals (Phase 6)
- EU region (Phase 7): two scrapers starting together can collide creating partitions
