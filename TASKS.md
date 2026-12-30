# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Analyzer v1

Design: [docs/design/analyzer.md](docs/design/analyzer.md) and [docs/sales-inference.md](docs/sales-inference.md).

- analyzer: reprocess all raw data, so older days get sales; from about 2027-01-21 the oldest days are lost
- analyzer: `market_values`, the median sale price over 14 days
- analysis: flip deals (needs the deposit formula)
- analyzer: sales in hours, once a screen shows them
- api + web: items listed below what a vendor pays ([brief](docs/briefs.md#below-vendor-price))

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
- API + web v1 (Phase 3), after the MVP: deals, status page, admin area
- Name item variants ("of the Bear"): the API gives only bonus numbers
- Crafting profit (Phase 4)
- Go public (Phase 5): domain on Cloudflare, attribution, privacy policy ([brief](docs/briefs.md#privacy-policy))
- Nightly Blizzard API smoke test in Actions, with its own API client
- Alert when houses stop updating: runs still succeed, so nothing is sent today
- Backtest flip signals (Phase 6)
- EU region (Phase 7): two scrapers starting together can collide creating partitions
