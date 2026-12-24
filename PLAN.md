# WoW Forever Auction House Analyzer: Project Plan (v3)

Handoff doc for Claude Code. "VERIFY" marks unconfirmed facts to check before building on them.

**What changed from v2:** the Lua addon, the SavedVariables file watcher and the Proton path work are **dropped**. The project is now a set of containerized services (scraper, database, analyzer, API, React web UI) that starts on the owner's Linux desktop under docker compose and later becomes a **public website covering every auction house**, hosted on Google Cloud (§6).

## 1. Goal

A public web app for WoW Forever that:

1. Continuously scrapes Auction House (AH) data for **every house** from Blizzard's Game Data API (US first; schema ready for EU) and stores price history.
2. Analyzes it per house to find profitable **flips** and **crafts**, and keeps price/quantity history.
3. Serves a website with: **item price lookup and charts**, **flip deal lists**, and **crafting profit** (if the API has recipe data). Visitors pick their region and house.

Decision support only. **No automation of buying or selling**, and the API is read-only anyway.

Out of scope (dropped with the addon): per-character inventory, known recipes, own-sales calibration, writing data back into the game.

## 2. Decisions made

| Topic | Decision |
|---|---|
| Audience | Public, all rulesets/houses, no user accounts in v1 (design so accounts can be added later) |
| Regions | US first; `region` is on every record and config so EU is a config change |
| Services | `scraper`, `analyzer`, `api` (Go) + `web` (React) + Postgres. Separate containers sharing one DB |
| Database | **PostgreSQL 17 only.** Docker locally, Cloud SQL in production, chosen by `DATABASE_URL` alone. Plain Postgres plus native features only, so any hosted provider works (§5.2) |
| Processing | Analyzer is a **run-once job** that processes every snapshot not yet analyzed, then exits; it runs every ~15 min. Stores precomputed results; the web reads only |
| Frontend | **React + Vite + TypeScript**. Node is only used at build time; the output is static files |
| Data layers | **Raw (scraper-owned, append-only) is strictly separate from derived (analyzer-owned, disposable).** Any analyzer bug is fixed by rerunning over raw data (§5.2) |
| History | Raw data stored losslessly but compactly as listing versions. **Retention is a setting per layer**, because the Blizzard API terms §2(r) set a 30-day maximum on API data (docs/discovery.md). Defaults: raw **29 days** (whole days are deleted, so 30 would overshoot), hourly stats 30 days, daily stats kept (flagged risk, see §9 Q4) until Blizzard clarifies. No long-term raw archive. Derived data within the raw window can be rebuilt from raw |
| Admin | Public pages are read-only; a separate admin area (token-protected) runs commands and changes settings |
| Deploy | **docker compose locally; Google Cloud in production** (Cloud Run, Cloud SQL, Firebase Hosting; §6). Domain and DNS on Cloudflare |
| Budget | ~$20–30/month accepted (2026-12-22) for managed Google Cloud hosting; billing budget alerts on |
| Crafting data | **Confirmed available** in `static-forever-us` (items, vendor sell prices, icons, professions, recipes with reagent quantities). Crafting is in scope (Phase 0, see docs/discovery.md) |

## 3. Blizzard Game Data API for Forever

**Phase 0 results (2026-12-14) are in [docs/discovery.md](docs/discovery.md).** The confirmed points are folded in below; the rest still says VERIFY.

Source: community post (r/wowaddons, "How to access the WoW: Forever Auction House API", Nov 5 2026). Unofficial.

- **Auth:** OAuth client credentials. Create a free API client at develop.battle.net; get tokens from `https://oauth.battle.net/token` (~24h lifetime). Secrets only in env vars or `.env` (git-ignored). Never in git, logs or the DB.
- **Host / namespace:** `https://us.api.blizzard.com`, `?namespace=dynamic-forever-us`, header `Authorization: Bearer <token>`, `Accept-Encoding: gzip`. Prices are in copper.
- **Routes:**
  - `/data/wow/ruleset/index`, `/data/wow/ruleset/{id}`
  - `/data/wow/ruleset/{rulesetId}/auctions/index`: lists house IDs (**keep the `/index` suffix**; don't guess house IDs)
  - `/data/wow/ruleset/{rulesetId}/auctions/{houseId}`: regular listings
  - `/data/wow/ruleset/{rulesetId}/auctions/{houseId}/commodities`: commodity listings
- **IDs:** rulesets 1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP (names only in `/data/wow/ruleset/{id}`, not the index). WoW Forever has no realms, so each group of three houses is most likely one ruleset's AHs, but **the API doesn't say which** (every ruleset's index lists all houses); the mapping is confirmed in game (**group B 111/114/117 = Normal**, confirmed). 15 house IDs in 5 groups (Alliance / Horde / Blackwater): 110/113/116 and 111/114/117 (big, ~250–280k listings per faction house), 119/120/121 and 123/124/125 (small, ~55–70k), 112/115/118 (empty). **Houses are region-wide (confirmed):** every ruleset lists the same houses with the same data, so the ruleset in the URL is *not* a dimension of the data; it's an attribute of the house. Fetch each house once (through ruleset 2) and key by `house_id`. **Discover houses from the index at runtime** and store them in a `houses` table. Don't hard-code them.
- **Shapes:** regular `{id, item:{id, bonus_lists?}, quantity, buyout, time_left}`; commodity `{id, item:{id}, quantity, unit_price, time_left}`. `time_left` ∈ SHORT/MEDIUM/LONG/VERY_LONG. Missing fields ≠ zero. Preserve `bonus_lists`. These are **asking prices, not sales**.
- **Quirks:** an empty house is HTTP 200 with no `auctions` array. `Last-Modified` is present and differs per house. `Cache-Control: public, max-age=86400` even on dynamic data, so stale CDN copies are possible (never let one rewind state). About 140 regular listings are bid-only (no `buyout`); exclude them from pricing. `bonus_lists` is on ~1/3 of regular listings, never on commodities.
- **Scale (confirmed):** one full snapshot of all US houses is **~1.41M listings, 14 MB gzipped, 129 MB raw**; a busy house is ~16 MB raw for regular listings alone. Streaming JSON decoding is mandatory, and per-snapshot raw rows are infeasible (hence listing versions, §5.2).
- **Rate limits:** no rate-limit headers are sent, so use Blizzard's documented 36,000 req/hour and 100 req/s. Polling 15 houses × 2 endpoints per cycle is trivial in request count; bandwidth (~14 MB gzipped per full cycle) is the real cost. An item-metadata backfill of tens of thousands of items is the only heavy job, so throttle it.
- **Static data (confirmed):** `static-forever-us` serves `/data/wow/item/{id}` (name, quality, class, `sell_price`, `purchase_price`), `/data/wow/media/item/{id}` (icons), `/data/wow/item-class/index`, `/data/wow/profession/index` (12 professions plus a "Test Profession [DNT]" to filter out), skill tiers, and `/data/wow/recipe/{id}` (`reagents[{reagent, quantity}]`, `crafted_item`, `crafted_quantity`). Only this namespace has Forever-only items, **but it's missing about half the gear seen on the AH** (classic items like 10256): fall back to `static-classic1x-us` for items, and use a placeholder name for the few found nowhere. Links are **build-versioned** (`static-1.60.1_70399-forever-us`): store the build string and refresh the catalog when it changes. `purchase_price` is set even for items vendors don't sell, so it **doesn't** identify vendor-bought reagents (open question §9).
- **Terms of use (read 2026-12-15, terms dated Oct 1 2019; details in docs/discovery.md):** public website display is allowed for a registered Application that benefits players. Constraints: **30-day max retention of API data (§2(r))**; name Blizzard as the data source without implying affiliation, and **no Blizzard trademarks in the site title or URL (§2(l))**; no paid tiers, no feature-gating ads or donation interstitials, no API data in ads (§2(b), §2(g)); no selling or transferring the data, so **no public data dumps or public re-export API** (§2(e), §2(h)); 36,000 calls/hour (§2(q)); on termination, delete all copies (§11.1); a privacy policy is required (§2(o)).

## 4. Architecture

Production (Google Cloud, one region; all jobs and the API run the same image):
```
Cloud Scheduler ── hourly, :00 ──► scraper job ──► Blizzard API
                                        ├────────► Cloud Storage (payloads, 7 days)
                                        └─ write ─► Cloud SQL (Postgres 17)
                ── every ~15 min ─► analyzer job ── raw → derived ─► Cloud SQL

browser ─► Firebase Hosting (React build) ── /api/* ─► api (Cloud Run) ── read ─► Cloud SQL
           (domain and DNS on Cloudflare)
```
Locally, docker compose runs the same image: `db`, `migrate`, `scraper`, `analyzer`, `api`, `web`.

- **Raw vs derived is the core invariant.** The scraper only writes the `raw` schema; the catalog job only writes `catalog` (static game data); the analyzer only reads `raw` and only writes `derived`. Every derived row can be deleted and recomputed from raw. Enforced with Postgres schemas and roles (§5.2).
- **The database is the contract between services.** No service calls another directly. The scraper writes snapshots. Each analyzer run processes the `raw.snapshots` not yet recorded in `app.snapshot_progress`, and writes results. The API reads. All processing is idempotent per snapshot ID.
- **Admin commands** ("poll now", "reprocess house X for a date range", "refresh item catalog", "apply retention") are rows in a `commands` table. The owning job claims each one on its next run with `SELECT ... FOR UPDATE SKIP LOCKED` and records the result. This gives an audit trail and needs no queue infrastructure.
- **One Go module, one Docker image** containing all Go binaries; compose and Cloud Run pick the binary with the container command. The web build is static files: served by Firebase Hosting in production, by the `web` container locally.

## 5. Components

### 5.1 Repo layout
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
  migrations/   # goose SQL migrations (embedded; applied at startup or by cmd/migrate)
  api/openapi.yaml   # API contract → generates the TS client for the web
  web/          # Vite + React + TS
  deploy/
    compose.yaml        # local dev
    firebase.json       # Hosting config, /api/* rewrite to Cloud Run (or at the repo root)
  testdata/     # golden fixtures, recorded API payloads (scrubbed)
```

### 5.2 Database: PostgreSQL (docker locally, Cloud SQL in production)

**Selection is config only:** every service reads `DATABASE_URL`. Docker: `postgres://ah:...@db:5432/ah?sslmode=disable`. Cloud SQL from Cloud Run: the instance's private address, `sslmode=require`. No code changes to switch.

**Why Postgres only (SQLite dropped):** the design relies on Postgres features SQLite lacks, and supporting both would mean two storage implementations, two migration sets and a conformance suite:
- `FOR UPDATE SKIP LOCKED`: safe command and work claiming across services.
- `COPY`: fast bulk ingest of hundreds of thousands of listings per cycle.
- **Native declarative partitioning:** daily partitions on the time-series tables, so retention is a cheap `DROP TABLE partition` instead of huge `DELETE`s and vacuum churn.
- `percentile_cont` / `percentile_disc`, window functions, `FILTER`: stats in SQL where that's simpler than in Go.
- `timestamptz`, `jsonb` (e.g. raw `bonus_lists`, settings), BRIN indexes on append-only time columns.
- Concurrent readers and writers across separate containers.

**Portability rule: plain Postgres + built-in features only.** No extensions on the critical path (no TimescaleDB, pg_partman or pg_cron), because hosted providers differ in which extensions they offer (e.g. Supabase has deprecated TimescaleDB on PG17; Neon only offers its Apache-licensed subset). Partition creation and dropping, rollups and retention run as Go jobs in the analyzer. Target **Postgres 17**, and make sure the hosted choice supports it.

**Where it runs:**
1. **Docker, local** (default): the `db` service in compose, data on a named volume. Free.
2. **Cloud SQL for PostgreSQL 17, production:** smallest shared-core instance, single zone, storage sized from the Phase 1 measurement (§6). Migrations create the per-service roles as the Cloud SQL admin user (`cloudsqlsuperuser`, which may create roles).

**Tuning:** `work_mem` modest, small pgxpool per service. On a shared-core Cloud SQL instance, keep total connections low. Autovacuum defaults are fine because partitions are dropped, not deleted from.

**Storage note:** plain Postgres doesn't compress table data (TOAST aside), so retention and rollups carry the storage budget. If Phase 1 measurement shows "hourly for 90 days" doesn't fit comfortably, reduce it (e.g. 30 days) rather than adding infrastructure.

#### Data layers (schemas + roles)

| Schema | Written by | Read by | Contents | Rule |
|---|---|---|---|---|
| `raw` | scraper only | analyzer, admin tools | exactly what the API returned, normalized but uninterpreted | append-only (the only update is closing a listing version's validity range); **no inference, no stats** |
| `catalog` | catalog job only | all | items, media, professions, recipes | re-fetchable from the API at any time |
| `derived` | analyzer only | api | sales inference, stats, rollups, market values, deals, crafts | **disposable**: can be truncated and rebuilt from `raw` + `catalog` + `app.settings` |
| `app` | api (admin), services | all | settings, commands, house labels, analysis runs | small operational state |

DB roles: `ah_scraper` (write `raw` only), `ah_catalog` (write `catalog`, read item IDs from `raw.listing_versions`), `ah_analyzer` (read-only on `raw`/`catalog`, write `derived`), `ah_api` (read-only on `derived`/`catalog`, write `app`). A buggy analyzer physically can't damage raw data. With a hosted DB, create the same roles (all providers support plain `CREATE ROLE`/`GRANT`).

#### Raw layer: lossless but compact
Storing every listing in every snapshot (`listing_observations`) is wasteful, because most listings are unchanged between polls. Instead, store **listing versions**: a new row only when a listing appears or one of its fields changes (qty on partial commodity buys), and close the previous version's range. **Any snapshot can be reconstructed** as "versions valid at snapshot N", except that `time_left` is the band the listing had when its version started: band changes alone don't make a new version. Measured 2026-12-18, they were 38% of all new versions; listings that vanish are 61%. Versions are about 3× smaller than per-snapshot rows (measured, not the 5–10× first guessed).

- `raw.snapshots` (id, region, house_id, kind regular|commodity, fetched_via_ruleset, fetched_at, last_modified, row_count, payload_sha256, status ok|suspect|empty)
- `raw.listing_versions` (house_id, listing_id, item_id, variant_key, bonus_lists jsonb, qty, unit_price, buyout, time_left, valid_from_snapshot, valid_to_snapshot NULL = still open, observed_from, observed_to). **Partitioned daily by `observed_from`.** A listing that disappears simply has its last version closed. *Why it disappeared* is inference, so it lives in `derived`.
- `raw.houses` (region, house_id, faction, api_name, first_seen). Discovered from the index; houses are region-wide, so no ruleset in the key. The API gives no grouping; which houses belong together comes only from `app.house_rulesets`.
- `raw.rulesets` (region, ruleset_id, name, status). From `/data/wow/ruleset/{id}`.
- **Raw payload files (belt and braces):** the scraper also writes each gzipped API response to `data/payloads/{region}/{house}/{kind}/{fetched_at}.json.gz`, kept ~7 days locally. That's enough to replay ingest if a *scraper* parsing bug is found. Never copied off the box (API terms §2(r)).
- **Retention:** `raw.listing_versions` is **partitioned daily**; a retention job drops partitions older than `app.settings.raw_retention_days` (default **29**, so nothing passes the 30 days in API terms §2(r)). A listing lives at most 48h, so a version's `observed_from` is never far from its close. No long-term archive.

#### Derived layer: rebuildable
Every derived row carries `analysis_version` (a code-defined constant, bumped whenever logic changes) and `run_id`.
- `derived.listing_outcomes` (house_id, kind, listing_id, snapshot_id, outcome sold|expired|cancelled|unknown, est_sold_qty, confidence low|medium|high). One row per listing that went away or was partly bought, keyed to the snapshot that showed it
- `derived.item_stats_snapshot` (snapshot_id, observed_at, house_id, item_id, variant_key, min, p10, p25, median, total_qty, listing_count, est_sold_qty). **Partitioned daily; retention 30 days** (setting).
- `derived.item_stats_daily`. Built from raw, not from the hourly stats. Retention is a setting (`daily_stats_retention_days`, default unlimited) **pending Blizzard's answer on whether aggregates count as Data under §2(r)**; if they do, set it to 30. Days older than raw retention can't be rebuilt, so a full reprocess only rewrites the raw window and leaves older daily rows untouched.
- `derived.market_values` (house_id, item_id, variant_key, value, baseline_7/14/30d, volatility, confidence, computed_at)
- `derived.flip_deals`, `derived.craft_profits` (house_id, …, computed_at, snapshot_id). Replaced on each analysis run.
- `app.analysis_runs` (run_id, analysis_version, scope house/time range, started, finished, status)

Catalog and app:
- `catalog.items` (id, name, quality, class, subclass, icon_url, vendor_sell_price, purchase_price, purchase_quantity, is_commodity, source_namespace, static_build, fetched_at), `catalog.professions`, `catalog.skill_tiers`, `catalog.recipes` (id, name, profession, skill tier, crafted_item_id, crafted_quantity), `catalog.recipe_reagents` (recipe_id, item_id, quantity); all tagged with the `static_build` they came from
- `app.house_rulesets` (house_id, ruleset_id, confirmed_by, confirmed_at). Admin-editable, because the API doesn't say which ruleset a house belongs to; confirmed in game. The UI shows "Normal · Horde" instead of "house 113"; an unmapped house shows "House 114 · Horde" (faction from the API name).
- `app.settings` (AH cut %, deposit rules, thresholds; per-house overrides), `app.commands`, `app.snapshot_progress` (snapshot_id, analyzed_at, analysis_version). Analyzer bookkeeping lives here, not in `raw`.

#### Reprocessing
- `analyzer reprocess --house all --from 2027-01-01 --to 2027-02-01` (also an admin command): replays snapshots in order from `raw`, recomputes every derived table for that range, and records an `analysis_runs` row.
- **Small fixes:** delete and recompute per snapshot inside a transaction (the site never shows half-written data for a snapshot).
- **Full rebuilds after a logic change:** write into a new `analysis_version` alongside the old one; the API reads the version named in `app.settings.active_analysis_version`; flip the pointer when the rebuild finishes, then delete the old version. No downtime, and an easy rollback.
- Analysis that depends on settings (cut %, thresholds) is reproducible because the run records the settings it used.

**Storage sanity check (do in Phase 1):** measure real rows per snapshot and the poll cadence, project 1-year size, and tune retention before going public.

Backups: Cloud SQL automated daily backups, kept **7 days**. A backup also holds up to 30 days of raw data, so the oldest copy can reach about 37 days. **Accepted (owner, 2026-12-24):** we read the 30-day limit as covering the live database; the risk is that Blizzard reads it as covering backups too. Test a restore once, to a scratch instance, including a full derived rebuild.

### 5.3 Scraper (`cmd/scraper`)
- Token manager (refresh before expiry; one shared token).
- Every cycle: fetch `ruleset/2/auctions/index` → upsert `houses` (re-check the other rulesets daily in case that ever changes). Then, for each house, GET regular + commodities **once** through ruleset 2, with `If-Modified-Since`. Skip on 304.
- Stream-decode the JSON (never hold the full payload as maps), diff against the house's open listing versions, then `COPY` new versions and close changed or vanished ones in one transaction. Set snapshot status. The scraper records facts only: no sold/expired guesses, no stats.
- Save the gzipped payload before parsing: a local directory in compose, in production a private Cloud Storage bucket mounted at the same path (lifecycle rule deletes after 7 days).
- **Runs as a job:** one pass over every house, then exit. Cloud Scheduler starts it on the hour; the minute the houses update drifts, so the schedule doesn't follow it. `Last-Modified` per house comes from `raw.snapshots`, so nothing is lost between runs. Partitions are created at the start of each pass, retention runs at the end. An advisory lock makes an overlapping run exit at once.
- Validation: flag a snapshot as `suspect` if its row count drops sharply vs that house's recent median. The analyzer ignores suspect snapshots. The median covers the last 7 snapshots, suspect ones included, so a drop that lasts is normal after 4 hours.
- Backoff on 429/5xx with jitter. Bounded concurrency (e.g. 3 houses at once).
- Cadence (measured, see [discovery](docs/discovery.md#update-cadence-probe-watch-24h)): every house updates exactly hourly, all within ~30 s. Within a run, a house that answers 304 is retried every 1–2 min; after ~15 min the run logs a warning for it and exits. The schedule minute is a setting, not code; it has drifted (:30 → :32). Keep logging `Last-Modified` deltas so a cadence change is noticed.
- Health: the job's exit status and structured logs (per house: changed, 304, rows, errors). Cloud Monitoring alerts on a failed run and on stale data (`/status`).

### 5.4 Catalog (`cmd/catalog`)
A **run-once job** (not a long-running service) that owns **all static game data**, so the scraper only does auction snapshots. It's the only writer of the `catalog` schema (role `ah_catalog`), and other kinds of static data go here later (e.g. more static endpoints) without touching the scraper. Static data barely changes, so a run does only what's needed and exits; `make catalog` runs it on demand, and scheduling (cron, systemd timer, k8s CronJob) is left to the deployment. A Postgres advisory lock makes an overlapping run exit at once. In production it's a Cloud Run Job, started by hand or by a weekly Cloud Scheduler trigger. No metrics or `/healthz`: it logs a JSON summary (build, recipes, items by namespace/missing/invalid, time taken) and exits non-zero on failure.

Each run, in order:
1. **Build:** reads the static build string from the profession index's links and records it in `catalog.builds`. A new build is a game update.
2. **Professions and recipes:** walks professions → skill tiers → recipes, only if this build has had no complete walk in the last 15 days (`catalog.builds.recipes_synced_at`); a failed walk is retried by the next run. A complete walk deletes the rows it didn't save, because the API no longer has them; a walk that finds no recipes is an error and deletes nothing.
3. **Items:** fetches every item that is (a) on the AH (`raw.listing_versions`, read-only) or in a recipe but not in `catalog.items`, (b) found nowhere before and due its weekly retry, or (c) fetched before the current build or more than 15 days ago. The API terms allow 30 days, so weekly runs can miss one. It tries `static-forever-us` first, then `static-classic1x-us`; found in neither, it's parked in `catalog.missing_items`. One item at a time with a 250 ms pause; the run continues until nothing is due. A run with nothing to do costs one API call.

A 404 or out-of-range document is logged and skipped (an item like that is parked, so it can't block the queue); any other error stops the run, and the next run picks up from there. A build change also calls for re-checking the vendor item list (`probe reagents` shows every reagent and flags list problems): the run logs a warning, and once the admin area exists it becomes an admin notice, and the job claims the "refresh item catalog" admin command (Phase 3).

### 5.5 Analyzer (`cmd/analyzer`)
A run-once job: processes every `raw.snapshots` row with no matching `app.snapshot_progress` row, oldest first, then exits. Cloud Scheduler runs it every ~15 min; locally, compose or `make analyze`. Reads `raw` and `catalog` only; writes `derived` only. Also owns derived maintenance: create upcoming partitions, drop expired derived partitions, daily rollups (from raw). Supports `reprocess` (§5.2). Every function in `internal/analysis` is pure and unit-tested with golden fixtures.
- **Per-snapshot stats:** price percentiles and depth per item/variant per house.
- **Sales inference:** compare each `ok` snapshot with the previous `ok` one and guess whether missing listings sold, expired or were cancelled. Rules, examples and limits: [docs/sales-inference.md](docs/sales-inference.md).
- **Market value:** trimmed median of recent lows plus 7/14/30-day baselines, volatility, and confidence (thin markets or few snapshots mean low confidence).
- **Flips:** buy price below market value after **AH cut + deposit × (1 − sell probability)**. Output expected profit, ROI, estimated days to sell, and capital needed. Guard against outliers, thin markets and price manipulation. Rank by risk-adjusted profit.
- **Craft profit:** reagent cost = min(AH cost at the depth needed, vendor price). Vendor price applies only to items in the **vendor item list** (`internal/catalog/vendor_items.json`, compiled in; the analyzer will read a replacement from `VENDOR_ITEMS_FILE` without a rebuild, planned) and is `purchase_price / purchase_quantity` from the API (vials are priced per 5, arrows per 200). Output value = max(AH net, vendor sell). Profit per craft, with confidence. Rank per profession per house.
- Writes `derived.*` tagged with `analysis_version` and `run_id`; records progress in `app.snapshot_progress`.
- Economics (cut %, deposit rules, Blackwater differences) live in `settings` (VERIFY the values in game).

### 5.6 API (`cmd/api`)
- Go `net/http` (1.22+ pattern routing) or `chi`. JSON only. Contract in `api/openapi.yaml`, with the TypeScript client generated by `openapi-typescript` so frontend types can't drift.
- Public read endpoints (examples): `GET /api/v1/{region}/houses`, `/houses/{id}/items?search=`, `/houses/{id}/items/{itemId}/history?range=`, `/houses/{id}/deals?minProfit=&minConfidence=&maxCapital=`, `/houses/{id}/crafts?profession=`, `/status` (data freshness per house).
- Admin endpoints `/api/v1/admin/*`: commands, settings, house labels. Protected by a bearer token from Secret Manager.
- Runs on Cloud Run behind a Firebase Hosting rewrite, so site and API share one domain (no CORS).
- `Cache-Control` headers keyed to the snapshot cadence, so Firebase Hosting's CDN caches public responses. Add per-IP rate limiting.

### 5.7 Web (`web/`, React + Vite + TypeScript)
Recommended stack, chosen for someone new to frontend work: lots of documentation, few moving parts.
- **React Router** for pages, **TanStack Query** for data fetching and caching, **TanStack Table** for sortable/filterable deal tables.
- **Tailwind CSS + shadcn/ui** for decent-looking components without writing much CSS.
- **Apache ECharts** (`echarts-for-react`) for price/quantity history, zoomable over time.
- Pages: house picker (remembered in localStorage) → **Item search + item detail** (price/qty charts, current listing depth, market value with explanation) → **Deals** (filters: min profit, confidence, capital, item class) → **Crafting** (by profession, with cost breakdown) → **Status** (freshness per house) → **Admin** (token login, commands, settings, house labels).
- Dev: `npm run dev` (Vite dev server, proxies `/api` to the Go API in compose). Prod: `npm run build` → static files deployed to Firebase Hosting, which also forwards `/api/*` to the Cloud Run API.

### 5.8 Docker / compose (local)
- `compose.yaml` services: `db` (`postgres:17`, named volume, healthcheck), `migrate` (one-shot goose, `depends_on: db healthy`), `scraper`, `catalog` (run-once job in the `jobs` profile: `make catalog`), `analyzer`, `api`, `web` (static build served locally).
- Secrets and `DATABASE_URL` in `.env` (git-ignored), with a committed `.env.example`.
- Local: `docker compose up` gives the site at `http://localhost:8080`. Hot reload for web dev with `npm run dev` outside compose.
- Production doesn't use compose: see §6.

### 5.9 Source control and CI/CD (GitHub + GitHub Actions)
- **Repo:** `github.com/jeremydwelch/wow-forever-ah`, **public**. On public repos, GitHub Actions minutes on standard Linux runners are free and unlimited. Nothing secret lives in the repo: Blizzard credentials, DB passwords and the admin token go in `.env` locally and in Google Secret Manager in production. GitHub Actions logs in to Google Cloud with Workload Identity Federation (no stored keys).
- **`ci.yml`** (every PR and push to `main`), already committed:
  - A `detect` job, so Go and web jobs skip themselves until `go.mod` / `web/package.json` exist.
  - **Go:** `gofmt` check, `go vet`, golangci-lint, `go test -race` with a `postgres:17` service container (`TEST_DATABASE_URL`) for store, migration, round-trip and role-permission tests, `go build`.
  - **Web:** `npm ci`, typecheck, lint, Vitest, `vite build`.
  - To add: a migration up/down check, and an "OpenAPI → generated TS client is up to date" check (regenerate and fail on `git diff`).
- **Tests never call Blizzard.** They use the scrubbed recorded payloads in `testdata/` and the synthetic market generator. Optional later: a nightly scheduled "API smoke test" workflow that uses repo secrets to confirm the endpoints still answer (secrets aren't exposed to fork PRs).
- **`images.yml`** (Phase 3+): on push to `main` and on version tags, build the Go image (`linux/amd64`, what Cloud Run runs) and push it to Artifact Registry, tagged with the commit SHA.
- **`release.yml`:** on push to `main`, applies Terraform (`terraform.yml`), then deploys (`deploy.yml`), each after approval in the GitHub `production` environment and only if something changed. By Phase 5, `deploy.yml` runs the `migrate` job, updates the Cloud Run service and jobs to the new image, deploys the web build with `firebase deploy`, then checks `/api/v1/status`.
- **Dependabot:** GitHub Actions now; add `gomod`, `npm` (`/web`) and `docker` once those manifests exist. **CodeQL** (free on public repos) for Go and TypeScript once there's code.
- **Branch protection on `main`** once CI has real jobs: require PRs and passing CI; no force pushes.
- License: not chosen yet (open question §9).

## 6. Hosting (Google Cloud)

Decided 2026-12-22: everything on Google Cloud, one region (`us-west1`), except the domain. Over the old $5 target, accepted for managed services and one console.

| Need | Service |
|---|---|
| Web (static files) | **Firebase Hosting**: CDN, free TLS on the custom domain, `/api/*` rewrite to Cloud Run |
| API | **Cloud Run** service, scales to zero |
| Scraper, analyzer, catalog, migrate | **Cloud Run Jobs** |
| Schedules | **Cloud Scheduler**: scraper on the hour, analyzer every ~15 min, catalog weekly |
| Database | **Cloud SQL for PostgreSQL 17**, smallest shared-core, single zone, automated backups (7 days). Private address only, reached from Cloud Run through Direct VPC egress |
| Payload files | **Cloud Storage**, private bucket, 7-day lifecycle delete |
| Secrets | **Secret Manager**: Blizzard credentials, DB role passwords, admin token |
| Images | **Artifact Registry** |
| Deploys | **GitHub Actions** + Workload Identity Federation |
| Access | **IAM**: one service account per service, like the DB roles |
| Logs, alerts | **Cloud Logging / Monitoring**: failed job, stale data |
| Cost | **Billing budget** with alerts, set up first |

- **No load balancer.** Firebase Hosting serves the site and forwards `/api/*` to Cloud Run. Add the global load balancer (~$18/month) only for Cloud Armor, multi-region, or IAP in front of `/admin`.
- **Cloudflare:** registrar and DNS only. Records are **DNS only (grey cloud)**: Firebase issues and renews its own certificates, and the Cloudflare proxy can break that. Domain ~$10/year.
- **No NAT gateway:** Cloud Run sends only private addresses through the VPC (`private-ranges-only`), so jobs still reach the Blizzard API directly.
- **No bastion:** migrations run as a Cloud Run job. Add one (IAP tunnel, no public address) only if access from a laptop turns out to be needed.
- **Rough cost:** Cloud SQL ~$20/month (instance + ~60 GB storage); everything else ~$0–5 within free tiers. Storage is the variable: size it from the Phase 1 measurement.
- New accounts get $300 of credit for 90 days: use it to measure real cost before the bill starts.

## 7. Phases and acceptance criteria

0. **Discovery spike** (`cmd/probe`)
   - Create a develop.battle.net API client; put the credentials in `.env`.
   - Probe: list rulesets, US house index, fetch each house, record payload sizes, row counts and rate-limit headers.
   - Run for 24h logging `Last-Modified` per house → learn the real cadence.
   - Check the static namespace: item, item media, profession, recipe endpoints (§3). **This decides whether crafting is in scope.**
   - Read the Blizzard API terms for public display. **Done** (docs/discovery.md).
   - Identify the owner's own Horde house (compare against the in-game AH).
   - Save a few scrubbed payloads to `testdata/`.
   - *Done when:* a short findings note in `docs/discovery.md` answers each VERIFY above.
1. **Skeleton + scraper + DB:** repo, compose, migrations, `raw`/`catalog`/`derived`/`app` schemas with per-service DB roles, partitioned tables, token handling, all US houses ingested as listing versions, payload files, partition maintenance, health and metrics. Store tests run against real Postgres (testcontainers-go). *Acceptance:* **round-trip test: every snapshot reconstructed from `raw.listing_versions` matches the original payload exactly**; the analyzer role can't write to `raw` (test it); 24h of consecutive snapshots with no duplicates; restarts resume cleanly; the stack runs against both the docker DB and Cloud SQL by changing only `DATABASE_URL`; projected storage at the configured retention is documented and used to size Cloud SQL.
2. **Analyzer v1:** per-snapshot stats, sales inference, market value, flips; run-once job over unanalyzed snapshots, rollups; synthetic market generator; golden-fixture tests. `reprocess` command and versioned rebuild with pointer flip. *Acceptance:* deterministic outputs on fixtures; reprocessing a snapshot is idempotent; **truncating `derived` and running a full reprocess gives identical results** to the live run.
3. **API + Web v1:** OpenAPI contract, generated TS client, house picker, item search/detail charts, deals table, status page, admin area with commands. *Acceptance:* runs fully under `docker compose up` locally.
4. **Catalog + crafting:** the `cmd/catalog` job: item metadata and icons; professions, skill tiers and recipes from `static-forever-us` (confirmed available); craft profit, using the vendor item list.
5. **Go public:** Google Cloud setup (§6), domain on Cloudflare, CI image builds and deploys, a tested backup restore, uptime monitoring, API rate limiting, attribution ("Data from the Blizzard API; not affiliated with or endorsed by Blizzard"), privacy policy, registered Application on develop.battle.net, and a site name/domain with no Blizzard trademarks.
6. **Backtest + tuning:** replay history and check whether past flip signals realized their estimated profit; tune thresholds and confidence.
7. **Later:** EU region, cross-house / Blackwater arbitrage views, alerts (Discord webhook), user accounts (watchlists, saved filters), disenchant/vendor-flip analysis.

## 8. Risks
- **Unofficial, launch-day-documented API:** routes, namespaces and limits may change. Keep API access behind an interface, run health checks, and alert if a house goes stale.
- **API terms:** read (see §3). The 30-day TTL (§2(r)) caps history; whether long-lived daily aggregates are allowed is unconfirmed. Blizzard can revoke access at any time and require deletion of all data (§11.1), so the site must degrade gracefully and never be the only copy of anything the owner cares about.
- **Vendor-sold reagents aren't identifiable from the API** (`purchase_price` is set on non-vendor items too). Mitigation: a hand-kept vendor item list, starting from Classic's vendor reagents and checked against the API; Forever-only reagents checked in game so far (Cerulean/Magenta/Viridian Dye, Sandpaper, Sulfuric Acid) are not vendor-sold and are priced from the AH.
- **Sell-through is inferred only** (no own-sales calibration now). Always show confidence; the backtest is the check.
- **Thin markets and outliers** dominate naive "buy below average" logic.
- **Storage growth drives the Cloud SQL bill:** partition-based retention and rollups are mandatory, not optional (no compression). Keeping raw longer is the biggest consumer. Measured ~2.8 GB/day before PR #20; re-measure.
- **Cost overrun:** Google Cloud bills by use. Billing budget alerts from day one; check the bill after the first month.
- **Scraper bugs corrupt raw.** Raw is only as good as ingest. Mitigated by the round-trip reconstruction test, the 7-day payload files (replay ingest after a fix), and keeping the scraper's logic minimal (no interpretation).
- **Long reprocess runs** over months of raw data could load a shared-core Cloud SQL instance. Run them with low priority, in chunks by house and month, and rebuild into a new `analysis_version` so the live site is unaffected.
- **Hosted-provider drift:** an extension or setting that only exists in the docker DB sneaks in. Mitigated by the "built-in features only" rule (§5.2) and the Phase 1 check against Cloud SQL.
- **House↔ruleset mapping isn't in the API:** admin-confirmed `app.house_rulesets`, plus a "which ruleset is this?" note for visitors until all four are confirmed.
- **Single-zone Cloud SQL:** no HA. Accepted at this budget; backups are the safety net.
- **Credential safety:** `.env` git-ignored, secrets never logged, admin token rotated if leaked.

## 9. Open questions
1. Which group is which ruleset? **B = Normal (confirmed).** A, C and D need players on PvP, Roleplay and Roleplay PvP. Needed for UI labels, not for scraping.
2. AH cut, deposit rules and Blackwater differences on Forever? (verify in game)
3. ~~Does `static-forever-us` serve items, media, professions and recipes?~~ **Yes** (Phase 0). Vendor-sold reagents: **decided**, a configurable list that starts from Classic's (see docs/discovery.md). The Forever-only dyes, Sandpaper and Sulfuric Acid were checked in game: not vendor-sold.
4. ~~What do Blizzard's API terms say?~~ **Read** (docs/discovery.md). Still open: do long-lived **aggregates** (daily median/volume per item) count as "Data" under the §2(r) 30-day limit? Ask Blizzard (API forum or legal contact) before Phase 5; until then `daily_stats_retention_days` stays configurable.
5. Project / site name and domain? (before Phase 5; **no Blizzard trademarks** such as WoW, Warcraft or Blizzard in the title or URL, §2(l))
6. Should any ads or donation link exist? Terms forbid paid tiers, donation interstitials before features, video ads before features and API data in ads. A plain, non-gating donation link isn't addressed; ads are risky. Default: none.
7. Which license for the repo (e.g. MIT, Apache-2.0, AGPL-3.0 to keep hosted forks open, or none = all rights reserved)?
