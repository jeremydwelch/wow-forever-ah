# Tasks

One line each; details live in PLAN.md, docs/ and PRs. Top of a list = do next.

## Tasks

One PR each. The PR that finishes a task deletes its line.

- deps: merge Dependabot #22 (pgx 5.13) and #23 (client_golang 1.25)
- storage: re-measure hourly raw growth after #20, update the 30-day estimate
- gcp: Artifact Registry, Cloud Run subnet, and migrate as a Cloud Run job (nothing else can reach the private database)
- scraper: run as a job: one pass over every house, then exit (PLAN.md §5.3)
- scraper: payload storage behind an interface: local dir or Cloud Storage

## Plans

Features and ideas. When one is ready, break it into tasks above.

- Google Cloud setup (by hand): project, billing budget + alerts, region
- Google Cloud hosting (PLAN.md §6): Cloud SQL, jobs + Scheduler, api, Firebase, deploy workflow
- Phase 1 wrap-up: check PLAN.md §7 acceptance, list what's missing
- Analyzer v1 (Phase 2), as a run-once job
- API + web v1 (Phase 3)
- Crafting profit (Phase 4)
- Go public (Phase 5): domain on Cloudflare, attribution, privacy policy
- Nightly Blizzard API smoke test in Actions, with its own API client
- Backtest flip signals (Phase 6)
- Open: AH cut/deposit formula (check in game)
- Open: license, site name/domain
- Open: ask Blizzard whether daily aggregates fall under the 30-day limit
