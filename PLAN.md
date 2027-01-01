# WoW Forever Auction House Analyzer: plan

The goal, the overall design, the phases and what's still open. Details live in
one file per topic; read the one you're about to change:

| Working on | Read |
|---|---|
| Tables, roles, retention, backups | [docs/design/data-model.md](docs/design/data-model.md) |
| Scraper | [docs/design/scraper.md](docs/design/scraper.md) |
| Catalog | [docs/design/catalog.md](docs/design/catalog.md) |
| Analyzer, reprocessing | [docs/design/analyzer.md](docs/design/analyzer.md), [docs/sales-inference.md](docs/sales-inference.md) |
| API, admin commands | [docs/design/api.md](docs/design/api.md) |
| Web | [docs/design/web.md](docs/design/web.md) |
| The game addon and its file | [addon/README.md](addon/README.md) |
| Google Cloud, Compose, CI, deploys | [docs/design/hosting.md](docs/design/hosting.md), [docs/google-cloud-setup.md](docs/google-cloud-setup.md) |
| Blizzard's API: routes, quirks, terms | [docs/discovery.md](docs/discovery.md) |
| Why something is the way it is | [docs/decisions.md](docs/decisions.md) |

## Goal

A public web app for WoW Forever that:

1. Continuously scrapes Auction House (AH) data for **every house** from Blizzard's Game Data API (US first; schema ready for EU) and stores price history.
2. Analyzes it per house to find profitable **flips** and **crafts**, and keeps price/quantity history.
3. Serves a website with: **item price lookup and charts**, **flip deal lists**, **crafting profit**, and **items listed below vendor price**. Visitors pick their region and house.

Decision support only. **No automation of buying or selling**, and the API is read-only anyway.

Out of scope: per-character inventory, known recipes, own-sales calibration, writing data back into the game.

## Architecture

Production (Google Cloud, one region; all jobs and the site run the same image):
```
Cloud Scheduler ── hourly, :20 ──► scraper job ──► Blizzard API
                │                       ├────────► Cloud Storage (payloads, 7 days)
                │                       └─ write ─► Cloud SQL (Postgres 17)
                ├─ hourly, :40 ──► analyzer job ── raw → derived ─► Cloud SQL
                └─ weekly ───────► catalog job ──► Blizzard API, writes Cloud SQL

browser ─► site (Cloud Run: React build + /api, behind a password) ── read ─► Cloud SQL
           (auctions.juiceboxapps.com, DNS on Cloudflare)
```
At launch, Firebase Hosting goes in front and forwards `/api/*` to Cloud Run.
Locally, docker compose runs the same image: `db`, `migrate` and `api` (which also serves the site), and `scraper`, `catalog` and `analyzer` on demand.

- **Raw vs derived is the core invariant.** The scraper only writes the `raw` schema; the catalog job only writes `catalog` (static game data); the analyzer only reads `raw` and only writes `derived`. Every derived row can be recomputed from raw, except daily stats older than the 29 days raw is kept, and `worth_days`, which records what the site showed at the time. Enforced with Postgres schemas and roles ([data model](docs/design/data-model.md)).
- **The database is the contract between services.** No service calls another directly. The scraper writes snapshots. Each analyzer run processes the hours and days not yet recorded in `derived`, and writes results. The API reads. All processing can be repeated safely.
- **One Go module, one Docker image** containing all Go binaries; compose and Cloud Run pick the binary with the container command. The image also holds the web build, which `cmd/api` serves.

## Repo layout

```
wow-forever-ah/
  cmd/
    scraper/   catalog/   analyzer/   api/   migrate/   probe/   # probe = hand-run API checks
  internal/
    auction/     # domain types: listings, houses, kinds
    blizzard/    # API client: token cache, conditional GET, backoff, streaming JSON decode
    store/       # Postgres access (pgx + sqlc), COPY helpers, partition maintenance
    ingest/      # snapshot normalization, listing lifecycle
    scraper/     # one pass over every house (cmd/scraper)
    catalog/     # static game data types, vendor item list
    catalogsync/ # the catalog job: build check, recipes, items (cmd/catalog)
    analysis/    # pure functions: stats, sales inference, worth, crafts
    analyzer/    # the analyzer job: current prices, hours, days, worth, craft profits (cmd/analyzer)
    httpapi/     # REST handlers, password, the built site
    job/         # startup shared by every command
    harvest/     # reads the addon's saved file; nothing uses it yet
    money/   config/
    markettest/  # made-up market, for tests only
  migrations/    # goose SQL migrations (embedded; applied by cmd/migrate)
  web/           # the site: Vite + React + TS
  addon/         # Forever Harvest, our game addon
  deploy/
    compose.yaml # local
    terraform/   # Google Cloud
```

## Phases and acceptance criteria

Where each stands on 2026-12-31. The next steps are in [TASKS.md](TASKS.md).

0. **Discovery spike** (`cmd/probe`). **Done.**
   - Create a develop.battle.net API client; put the credentials in `.env`.
   - Probe: list rulesets, US house index, fetch each house, record payload sizes, row counts and rate-limit headers.
   - Run for 24h logging `Last-Modified` per house → learn the real cadence.
   - Check the static namespace: item, item media, profession, recipe endpoints. **This decides whether crafting is in scope.**
   - Read the Blizzard API terms for public display.
   - Identify the owner's own Horde house (compare against the in-game AH).
   - Save a few scrubbed payloads to `testdata/`.
   - *Done when:* `docs/discovery.md` answers each question above.
1. **Skeleton + scraper + DB** (running in production; the acceptance check isn't finished)**:** repo, compose, migrations, `raw`/`catalog`/`derived`/`app` schemas with per-service DB roles, partitioned tables, token handling, all US houses ingested as listing versions, payload files, partition maintenance, alerts. Store tests run against real Postgres. *Acceptance:* **round-trip test: every snapshot reconstructed from `raw.listing_versions` matches the original payload, except `time_left`** ([why](docs/design/data-model.md#raw-layer-lossless-but-compact)); the analyzer role can't write to `raw` (test it); 24h of consecutive snapshots with no duplicates; restarts resume cleanly; the stack runs against both the docker DB and Cloud SQL by changing only `DATABASE_URL`; projected storage at the configured retention is documented (Risks, below) and used to size Cloud SQL.
2. **Analyzer v1** (built; flips are worked out but not shown yet)**:** per-snapshot stats, sales inference, market value, flips; run-once job over unanalyzed snapshots, rollups; synthetic market generator; golden-fixture tests. `reprocess` command. *Acceptance:* deterministic outputs on fixtures; reprocessing a snapshot is idempotent; **emptying `derived` and reprocessing gives identical results** for the days raw still has, except `worth_days`.
3. **API + Web v1:** house picker, item search and item page with charts (built); flip deals table, status page, admin area with commands (not built). *Acceptance:* runs fully under `docker compose up` locally.
4. **Catalog + crafting:** the `cmd/catalog` job: item metadata and icons; professions, skill tiers and recipes from `static-forever-us` (confirmed available); craft profit, using the vendor item list. Built, with crafts ranked by what sells in a day, and where recipes and items come from (EG Link). Not done: remembering a visitor's professions, the owner's check against the game, and the facts [our addon](addon/README.md) is for, which hasn't run in game yet.
5. **Go public:** [hosting](docs/design/hosting.md), domain, CI builds and deploys, and attribution in the footer (done); Firebase Hosting, a tested backup restore, uptime monitoring, API rate limiting, privacy policy, registered Application on develop.battle.net, and a site name with no Blizzard trademarks (not done).
6. **Backtest + tuning:** replay history and check whether past flip signals realized their estimated profit; tune thresholds and confidence. The backtest of [sales a day](docs/design/analyzer.md#backtest) is built and runs about 2027-01-20, and the one for flips isn't built.
7. **Later:** EU region, cross-house / Blackwater arbitrage views, alerts (Discord webhook), user accounts (watchlists, saved filters), disenchant/vendor-flip analysis, price bounds and market timing ([plans](TASKS.md#plans)).

## Risks

- **Unofficial, launch-day-documented API:** routes, namespaces and limits may change. Keep API access behind an interface. Failed and missing scrapes send an alert; a house that stops updating doesn't yet ([plans](TASKS.md#plans)).
- **API terms:** [read](docs/discovery.md#blizzard-developer-api-terms-read-2026-12-15). The 30-day TTL (§2(r)) caps scraped data. We keep daily price stats longer as our own analysis ([decision](docs/decisions.md)); Blizzard hasn't confirmed that's allowed. Blizzard can revoke access at any time and require deletion of all data (§11.1), so the site must degrade gracefully and never be the only copy of anything the owner cares about.
- **Vendor-sold reagents aren't identifiable from the API** (`purchase_price` is set on non-vendor items too). Mitigation: a vendor item list made from what EG Link's players saw vendors sell ([how](docs/discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)). A reagent nobody has seen at a vendor is priced from the AH.
- **Sell-through is inferred only** (no own-sales calibration now). Always show confidence; the backtest is the check.
- **Thin markets and outliers** dominate naive "buy below average" logic.
- **Storage growth drives the Cloud SQL bill:** partition-based retention and rollups are mandatory, not optional (no compression). Keeping raw longer is the biggest consumer. The whole database grew about 1.4 GB a day from 2026-12-26 to 12-30, to 11 GB. At that rate it reaches about 42 GB when raw has its full 29 days, about 2027-01-21. After that only the daily stats keep growing, at least 14 GB a year. The disk grows by itself up to 100 GB.
- **Cost overrun:** Google Cloud bills by use. Billing budget alerts are on; check the bill after the first month.
- **Scraper bugs corrupt raw.** Raw is only as good as ingest. Mitigated by the round-trip reconstruction test, the 7-day payload files (replay ingest after a fix), and keeping the scraper's logic minimal (no interpretation).
- **Long reprocess runs** compete with the hourly work on a shared-core Cloud SQL instance. The hourly runs rebuild marked days last, in the time left over, so it's slow: 68 days (one per house) took about 12 hours on 2026-12-30.
- **Hosted-provider drift:** an extension or setting that only exists in the docker DB sneaks in. Mitigated by the no-extensions rule.
- **House↔ruleset mapping isn't in the API:** the owner's table is in `web/src/lib/house.ts`. A new ruleset needs adding by hand.
- **Single-zone Cloud SQL:** no HA. Accepted at this budget; backups are the safety net.
- **Credential safety:** `.env` git-ignored, secrets never logged, admin token rotated if leaked.

## Open questions

The numbers are referred to elsewhere: don't renumber.

1. ~~Which group is which ruleset?~~ **Answered by the owner** (2026-12-29): the table is in `web/src/lib/house.ts`.
2. Are our [deposit rates](docs/discovery.md#other) right at Blackwater? The normal ones are.
3. ~~Does `static-forever-us` serve items, media, professions and recipes?~~ **Yes** (Phase 0). Vendor-sold reagents: **decided**, a list made from EG Link (see [discovery](docs/discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)).
4. ~~What do Blizzard's API terms say?~~ **[Read](docs/discovery.md#blizzard-developer-api-terms-read-2026-12-15).** Still open: does the §2(r) 30-day limit cover anonymous auction data, and **aggregates** made from it (daily median/volume per item)? We keep daily stats without a limit meanwhile ([decision](docs/decisions.md)). Ask Blizzard (API forum or legal contact) before Phase 5.
5. Site name? The address is **decided**: `auctions.juiceboxapps.com`. (before Phase 5; **no Blizzard trademarks** such as WoW, Warcraft or Blizzard in the title or URL, §2(l))
6. Should any ads or donation link exist? Terms forbid paid tiers, donation interstitials before features, video ads before features and API data in ads. A plain, non-gating donation link isn't addressed; ads are risky. Default: none.
7. Which license for the repo (e.g. MIT, Apache-2.0, AGPL-3.0 to keep hosted forks open, or none = all rights reserved)?
