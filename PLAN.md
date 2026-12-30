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
| Google Cloud, Compose, CI, deploys | [docs/design/hosting.md](docs/design/hosting.md), [docs/google-cloud-setup.md](docs/google-cloud-setup.md) |
| Blizzard's API: routes, quirks, terms | [docs/discovery.md](docs/discovery.md) |
| Why something is the way it is | [docs/decisions.md](docs/decisions.md) |

## Goal

A public web app for WoW Forever that:

1. Continuously scrapes Auction House (AH) data for **every house** from Blizzard's Game Data API (US first; schema ready for EU) and stores price history.
2. Analyzes it per house to find profitable **flips** and **crafts**, and keeps price/quantity history.
3. Serves a website with: **item price lookup and charts**, **flip deal lists**, and **crafting profit** (if the API has recipe data). Visitors pick their region and house.

Decision support only. **No automation of buying or selling**, and the API is read-only anyway.

Out of scope: per-character inventory, known recipes, own-sales calibration, writing data back into the game.

## Architecture

Production (Google Cloud, one region; all jobs and the API run the same image):
```
Cloud Scheduler ── hourly, :00 ──► scraper job ──► Blizzard API
                                        ├────────► Cloud Storage (payloads, 7 days)
                                        └─ write ─► Cloud SQL (Postgres 17)
                ── hourly, later ─► analyzer job ── raw → derived ─► Cloud SQL

browser ─► Firebase Hosting (React build) ── /api/* ─► api (Cloud Run) ── read ─► Cloud SQL
           (domain and DNS on Cloudflare)
```
Locally, docker compose runs the same image: `db`, `migrate`, `scraper`, `analyzer`, `api`, `web`.

- **Raw vs derived is the core invariant.** The scraper only writes the `raw` schema; the catalog job only writes `catalog` (static game data); the analyzer only reads `raw` and only writes `derived`. Every derived row can be recomputed from raw, except daily stats older than the 29 days raw is kept. Enforced with Postgres schemas and roles ([data model](docs/design/data-model.md)).
- **The database is the contract between services.** No service calls another directly. The scraper writes snapshots. Each analyzer run processes the hours and days not yet recorded in `derived`, and writes results. The API reads. All processing can be repeated safely.
- **One Go module, one Docker image** containing all Go binaries; compose and Cloud Run pick the binary with the container command. The web build is static files: served by Firebase Hosting in production, by the `web` container locally.

## Repo layout

Planned parts included.

```
wow-forever-ah/
  go.mod
  cmd/
    scraper/   catalog/   analyzer/   api/   migrate/   probe/   # probe = Phase 0 discovery CLI
  internal/
    blizzard/   # API client: token cache, conditional GET, backoff, streaming JSON decode. Behind an interface.
    store/      # Postgres access (pgx + sqlc), COPY helpers, partition maintenance
    ingest/     # snapshot normalization, listing lifecycle
    scraper/    # the scraper's poll loop (cmd/scraper)
    catalog/    # static game data types, vendor item list
    catalogsync/ # the catalog job: build check, recipes, items (cmd/catalog)
    analysis/   # pure functions: stats, market value, sales inference, flips, crafts. Heavily unit-tested.
    httpapi/    # REST handlers, admin auth, caching headers
    config/
  migrations/   # goose SQL migrations (embedded; applied by cmd/migrate)
  api/openapi.yaml   # API contract → generates the TS client for the web
  web/          # Vite + React + TS
  deploy/
    compose.yaml        # local dev
    firebase.json       # Hosting config, /api/* rewrite to Cloud Run (or at the repo root)
```

## Phases and acceptance criteria

0. **Discovery spike** (`cmd/probe`)
   - Create a develop.battle.net API client; put the credentials in `.env`.
   - Probe: list rulesets, US house index, fetch each house, record payload sizes, row counts and rate-limit headers.
   - Run for 24h logging `Last-Modified` per house → learn the real cadence.
   - Check the static namespace: item, item media, profession, recipe endpoints. **This decides whether crafting is in scope.**
   - Read the Blizzard API terms for public display. **Done** (docs/discovery.md).
   - Identify the owner's own Horde house (compare against the in-game AH).
   - Save a few scrubbed payloads to `testdata/`.
   - *Done when:* `docs/discovery.md` answers each question above. **Done.**
1. **Skeleton + scraper + DB:** repo, compose, migrations, `raw`/`catalog`/`derived`/`app` schemas with per-service DB roles, partitioned tables, token handling, all US houses ingested as listing versions, payload files, partition maintenance, alerts. Store tests run against real Postgres. *Acceptance:* **round-trip test: every snapshot reconstructed from `raw.listing_versions` matches the original payload, except `time_left`** ([why](docs/design/data-model.md#raw-layer-lossless-but-compact)); the analyzer role can't write to `raw` (test it); 24h of consecutive snapshots with no duplicates; restarts resume cleanly; the stack runs against both the docker DB and Cloud SQL by changing only `DATABASE_URL`; projected storage at the configured retention is documented and used to size Cloud SQL.
2. **Analyzer v1:** per-snapshot stats, sales inference, market value, flips; run-once job over unanalyzed snapshots, rollups; synthetic market generator; golden-fixture tests. `reprocess` command. *Acceptance:* deterministic outputs on fixtures; reprocessing a snapshot is idempotent; **emptying `derived` and reprocessing gives identical results** for the days raw still has.
3. **API + Web v1:** OpenAPI contract, generated TS client, house picker, item search/detail charts, deals table, status page, admin area with commands. *Acceptance:* runs fully under `docker compose up` locally.
4. **Catalog + crafting:** the `cmd/catalog` job: item metadata and icons; professions, skill tiers and recipes from `static-forever-us` (confirmed available); craft profit, using the vendor item list. Craft profit is built next, before the rest of Phase 3 ([tasks](TASKS.md#crafting)).
5. **Go public:** Google Cloud setup ([hosting](docs/design/hosting.md)), domain on Cloudflare, CI image builds and deploys, a tested backup restore, uptime monitoring, API rate limiting, attribution ("Data from the Blizzard API; not affiliated with or endorsed by Blizzard"), privacy policy, registered Application on develop.battle.net, and a site name/domain with no Blizzard trademarks.
6. **Backtest + tuning:** replay history and check whether past flip signals realized their estimated profit; tune thresholds and confidence.
7. **Later:** EU region, cross-house / Blackwater arbitrage views, alerts (Discord webhook), user accounts (watchlists, saved filters), disenchant/vendor-flip analysis, sell odds, price bounds and market timing ([plans](TASKS.md#plans)).

## Risks

- **Unofficial, launch-day-documented API:** routes, namespaces and limits may change. Keep API access behind an interface, run health checks, and alert if a house goes stale.
- **API terms:** [read](docs/discovery.md#blizzard-developer-api-terms-read-2026-12-15). The 30-day TTL (§2(r)) caps scraped data. We keep daily price stats longer as our own analysis ([decision](docs/decisions.md)); Blizzard hasn't confirmed that's allowed. Blizzard can revoke access at any time and require deletion of all data (§11.1), so the site must degrade gracefully and never be the only copy of anything the owner cares about.
- **Vendor-sold reagents aren't identifiable from the API** (`purchase_price` is set on non-vendor items too). Mitigation: a hand-kept vendor item list, starting from Classic's vendor reagents and checked against the API; Forever-only reagents checked in game so far (Cerulean/Magenta/Viridian Dye, Sandpaper, Sulfuric Acid) are not vendor-sold and are priced from the AH.
- **Sell-through is inferred only** (no own-sales calibration now). Always show confidence; the backtest is the check.
- **Thin markets and outliers** dominate naive "buy below average" logic.
- **Storage growth drives the Cloud SQL bill:** partition-based retention and rollups are mandatory, not optional (no compression). Keeping raw longer is the biggest consumer. Measured ~2.8 GB/day before PR #20; re-measure.
- **Cost overrun:** Google Cloud bills by use. Billing budget alerts from day one; check the bill after the first month.
- **Scraper bugs corrupt raw.** Raw is only as good as ingest. Mitigated by the round-trip reconstruction test, the 7-day payload files (replay ingest after a fix), and keeping the scraper's logic minimal (no interpretation).
- **Long reprocess runs** over months of raw data could load a shared-core Cloud SQL instance. Run them with low priority, in chunks by house and month.
- **Hosted-provider drift:** an extension or setting that only exists in the docker DB sneaks in. Mitigated by the no-extensions rule and the Phase 1 check against Cloud SQL.
- **House↔ruleset mapping isn't in the API:** the owner's table is in `web/src/lib/house.ts`. A new ruleset needs adding by hand.
- **Single-zone Cloud SQL:** no HA. Accepted at this budget; backups are the safety net.
- **Credential safety:** `.env` git-ignored, secrets never logged, admin token rotated if leaked.

## Open questions

The numbers are referred to elsewhere: don't renumber.

1. ~~Which group is which ruleset?~~ **Answered by the owner** (2026-12-29): the table is in `web/src/lib/house.ts`.
2. Deposit formula on Forever? (verify in game) Known from the owner: the cut is 5%, or 15% at Blackwater, where the deposit is 5 times higher.
3. ~~Does `static-forever-us` serve items, media, professions and recipes?~~ **Yes** (Phase 0). Vendor-sold reagents: **decided**, a configurable list that starts from Classic's (see [discovery](docs/discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)). The Forever-only dyes, Sandpaper and Sulfuric Acid were checked in game: not vendor-sold.
4. ~~What do Blizzard's API terms say?~~ **[Read](docs/discovery.md#blizzard-developer-api-terms-read-2026-12-15).** Still open: does the §2(r) 30-day limit cover anonymous auction data, and **aggregates** made from it (daily median/volume per item)? We keep daily stats without a limit meanwhile ([decision](docs/decisions.md)). Ask Blizzard (API forum or legal contact) before Phase 5.
5. Site name? The address is **decided**: `auctions.juiceboxapps.com`. (before Phase 5; **no Blizzard trademarks** such as WoW, Warcraft or Blizzard in the title or URL, §2(l))
6. Should any ads or donation link exist? Terms forbid paid tiers, donation interstitials before features, video ads before features and API data in ads. A plain, non-gating donation link isn't addressed; ads are risky. Default: none.
7. Which license for the repo (e.g. MIT, Apache-2.0, AGPL-3.0 to keep hosted forks open, or none = all rights reserved)?
