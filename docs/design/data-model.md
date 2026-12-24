# Data model

PostgreSQL 17 only, chosen by `DATABASE_URL` alone: the `db` service in Docker
Compose locally, Cloud SQL in production (`sslmode=require`, private address).
No code changes to switch. Migrations create the per-service roles; on Cloud SQL they
run as an admin user (`cloudsqlsuperuser`), which may create roles. Why Postgres only: [decisions](../decisions.md).

The design relies on these built-in features:

- `FOR UPDATE SKIP LOCKED`: safe command and work claiming across services.
- `COPY`: fast bulk ingest of hundreds of thousands of listings per cycle.
- **Daily partitions** on the time-series tables, so retention is a cheap `DROP TABLE` instead of huge `DELETE`s and vacuum churn. Each job creates and drops the partitions of the data it owns: the scraper for `raw`, the analyzer for `derived`.
- `percentile_cont` / `percentile_disc`, window functions, `FILTER`: stats in SQL where that's simpler than in Go.
- `timestamptz`, `jsonb`, BRIN indexes on append-only time columns.

**No extensions** (no TimescaleDB, pg_partman or pg_cron): hosted providers differ
in which ones they offer.

**Tuning:** `work_mem` modest, small pgxpool per service. On a shared-core Cloud SQL
instance, keep total connections low. Autovacuum defaults are fine because
partitions are dropped, not deleted from.

## Data layers (schemas + roles)

| Schema | Written by | Read by | Contents | Rule |
|---|---|---|---|---|
| `raw` | scraper only | analyzer, admin tools | exactly what the API returned, normalized but uninterpreted | append-only (the only update is closing a listing version's validity range); **no inference, no stats** |
| `catalog` | catalog job only | all | items, media, professions, recipes | re-fetchable from the API at any time |
| `derived` | analyzer only | api | sales inference, stats, rollups, market values, deals, crafts | **disposable**: can be truncated and rebuilt from `raw` + `catalog` + `app.settings` |
| `app` | api (admin), services | all | settings, commands, house labels, analysis runs | small operational state |

DB roles: `ah_scraper` (write `raw` only), `ah_catalog` (write `catalog`, read item IDs from `raw.listing_versions`), `ah_analyzer` (read-only on `raw`/`catalog`, write `derived` and its own progress in `app`), `ah_api` (read-only on `derived`/`catalog`, write `app`). A buggy analyzer physically can't damage raw data. With a hosted DB, create the same roles (all providers support plain `CREATE ROLE`/`GRANT`).

## Raw layer: lossless but compact
Storing every listing in every snapshot (`listing_observations`) is wasteful, because most listings are unchanged between polls. Instead, store **listing versions**: a new row only when a listing appears or one of its fields changes (qty on partial commodity buys), and close the previous version's range. **Any snapshot can be reconstructed** as "versions valid at snapshot N", except that `time_left` is the band the listing had when its version started: band changes alone don't make a new version. Measured 2026-12-18, they were 38% of all new versions; listings that vanish are 61%. Versions are about 3× smaller than per-snapshot rows (measured, not the 5–10× first guessed).

- `raw.snapshots` (id, region, house_id, kind regular|commodity, fetched_via_ruleset, fetched_at, last_modified, row_count, payload_sha256, status ok|suspect|empty)
- `raw.listing_versions` (house_id, listing_id, item_id, variant_key, bonus_lists jsonb, qty, unit_price, buyout, time_left, valid_from_snapshot, valid_to_snapshot NULL = still open, observed_from, observed_to). **Partitioned daily by `observed_from`.** A listing that disappears simply has its last version closed. *Why it disappeared* is inference, so it lives in `derived`.
- `raw.houses` (region, house_id, faction, api_name, first_seen). Discovered from the index; houses are region-wide, so no ruleset in the key. The API gives no grouping; which houses belong together comes only from `app.house_rulesets`.
- `raw.rulesets` (region, ruleset_id, name, status). From `/data/wow/ruleset/{id}`.
- **Raw payload files (belt and braces):** the scraper also writes each gzipped API response to `{region}/{house}/{kind}/{fetched_at}.json.gz`, kept 7 days: in a Docker volume locally, in a private Cloud Storage bucket in production. That's enough to replay ingest if a *scraper* parsing bug is found. Never published (API terms §2(e), §2(h)).
- **Retention:** `raw.listing_versions` is **partitioned daily**; a retention job drops partitions older than `app.settings.raw_retention_days` (default **29**, so nothing passes the 30 days in API terms §2(r)). A listing lives at most 48h, so a version's `observed_from` is never far from its close. No long-term archive.

## Derived layer: rebuildable
Every derived row carries `analysis_version` (a code-defined constant, bumped whenever logic changes). A snapshot's results come from one run, so its `run_id` is only in `app.snapshot_progress`.
- `derived.listing_outcomes` (snapshot_id, listing_id, observed_at, house_key, kind, outcome sold|expired|cancelled|unknown, est_sold_qty, confidence low|medium|high). One row per listing that went away or was partly bought, keyed to the snapshot that showed it.
- `derived.item_stats_snapshot` (snapshot_id, observed_at, house_key, item_id, variant_key, min, p10, p25, median, total_qty, listing_count, est_sold_qty). Prices are per unit.
- Both are **partitioned daily by `observed_at`** (the snapshot's `last_modified`, or `fetched_at` without one) and dropped after `app.settings.hourly_stats_retention_days` (default **29**, like raw). The analyzer calls `derived.ensure_partitions` and `derived.apply_retention`, which run as the owner.
- `derived.item_stats_daily` (planned). Built from raw, not from the hourly stats. Retention is a setting (`daily_stats_retention_days`, default unlimited) **pending Blizzard's answer on aggregates** ([open question 4](../../PLAN.md#open-questions)); if they count as Data, set it to 30. Days older than raw retention can't be rebuilt, so a full reprocess only rewrites the raw window and leaves older daily rows untouched.
- `derived.market_values` (planned; house_id, item_id, variant_key, value, baseline_7/14/30d, volatility, confidence, computed_at)
- `derived.flip_deals`, `derived.craft_profits` (planned; house_id, …, computed_at, snapshot_id). Replaced on each analysis run.
- `app.analysis_runs` (run_id, analysis_version, started_at, finished_at, status running|ok|failed). Reprocessing will add its scope, and flips the settings used.

Catalog and app:
- `catalog.items` (id, name, quality, class, subclass, icon_url, vendor_sell_price, purchase_price, purchase_quantity, is_commodity, source_namespace, static_build, fetched_at), `catalog.professions`, `catalog.skill_tiers`, `catalog.recipes` (id, name, profession, skill tier, crafted_item_id, crafted_quantity), `catalog.recipe_reagents` (recipe_id, item_id, quantity); all tagged with the `static_build` they came from
- `app.house_rulesets` (house_id, ruleset_id, confirmed_by, confirmed_at). Admin-editable, because the API doesn't say which ruleset a house belongs to; confirmed in game. The UI shows "Normal · Horde" instead of "house 113"; an unmapped house shows "House 114 · Horde" (faction from the API name).
- `app.settings` (AH cut %, deposit rules, thresholds; per-house overrides), `app.commands`, `app.snapshot_progress` (snapshot_id, analysis_version, run_id, analyzed_at), deleted with its snapshot. Analyzer bookkeeping lives here, not in `raw`.

## Storage and backups

Plain Postgres doesn't compress table data (TOAST aside), so retention and rollups
carry the storage budget. Before going public, measure rows per snapshot, project a
year, and tune retention. If hourly stats don't fit, keep them for less time rather
than adding infrastructure.

**Backups:** Cloud SQL automated daily backups, kept **7 days**. A backup also holds up to 30 days of raw data, so the oldest copy can reach about 37 days. **Accepted (owner, 2026-12-24):** we read the 30-day limit as covering the live database; the risk is that Blizzard reads it as covering backups too. Test a restore once, to a scratch instance, including a full derived rebuild.
