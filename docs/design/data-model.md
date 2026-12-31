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
| `derived` | analyzer only | api | stats, estimated sales, market values, deals, crafts, analyzer progress | rebuildable from `raw` + `catalog` + `app.settings`, except `worth_days`, and `item_days` older than raw |
| `app` | api (admin), services | all | settings, commands, house labels | small operational state |

DB roles: `ah_scraper` (write `raw` only), `ah_catalog` (write `catalog`, read item IDs from `raw.listing_versions`), `ah_analyzer` (read-only on `raw`/`catalog`, write `derived`), `ah_api` (read-only on `derived`/`catalog`, write `app`). A buggy analyzer physically can't damage raw data. With a hosted DB, create the same roles (all providers support plain `CREATE ROLE`/`GRANT`).

## Raw layer: lossless but compact
Storing every listing in every snapshot (`listing_observations`) is wasteful, because most listings are unchanged between polls. Instead, store **listing versions**: a new row only when a listing appears or one of its fields changes (qty on partial commodity buys), and close the previous version's range. **Any snapshot can be reconstructed** as "versions valid at snapshot N", except that `time_left` is the band the listing had when its version started: band changes alone don't make a new version. Measured 2026-12-18, they were 38% of all new versions; listings that vanish are 61%. Versions are about 3× smaller than per-snapshot rows (measured, not the 5–10× first guessed).

- `raw.snapshots` (id, region, house_id, kind regular|commodity, fetched_via_ruleset, fetched_at, last_modified, row_count, payload_sha256, status ok|suspect|empty)
- `raw.listing_versions` (house_id, listing_id, item_id, variant_key, bonus_lists jsonb, qty, unit_price, buyout, time_left, valid_from_snapshot, valid_to_snapshot NULL = still open, observed_from, observed_to). **Partitioned daily by `observed_from`.** A listing that disappears simply has its last version closed. *Why it disappeared* is inference, so it lives in `derived`.
- `raw.houses` (region, house_id, faction, api_name, first_seen). Discovered from the index; houses are region-wide, so no ruleset in the key. The API gives no grouping; which houses belong together comes only from `app.house_rulesets`.
- `raw.rulesets` (region, ruleset_id, name, status). From `/data/wow/ruleset/{id}`.
- **Raw payload files (belt and braces):** the scraper also writes each gzipped API response to `{region}/{house}/{kind}/{fetched_at}.json.gz`, kept 7 days: in a Docker volume locally, in a private Cloud Storage bucket in production. That's enough to replay ingest if a *scraper* parsing bug is found. Never published (API terms §2(e), §2(h)).
- **Retention:** `raw.listing_versions` is **partitioned daily**; a retention job drops partitions older than `app.settings.raw_retention_days` (default **29**, so nothing passes the 30 days in API terms §2(r)). A listing lives at most 24h, so a version's `observed_from` is never far from its close. No long-term archive.

## Derived layer: rebuildable

The tables exist (migrations 00008 to 00018), but the sales columns of `item_hours` are empty so far. All prices are copper per unit. A **variant** is an item's bonus lists,
sorted and joined with commas (`variant_key`, `''` for none). `item.context` and
`item.modifiers` aren't part of it, because we don't know what they mean yet.

| Table | One row per | Kept | Size |
|---|---|---|---|
| `derived.item_now` | house, item, variant | latest hour only, rewritten each run | 165,000 rows, 63 MB |
| `derived.item_hours` | house, commodity, hour | 29 days, daily partitions | 1.4 GB per 10,000 house + commodity pairs |
| `derived.item_days` | house, item, variant, local day | no limit, monthly partitions | at least 14 GB a year |
| `derived.house_hours`, `derived.house_days` | house and hour or day | with the rows they describe | tiny |
| `derived.market_values` | house, item, variant | rewritten when a day is added | small |
| `derived.worth_days` | house, day, item, variant with a worth | no limit | 108 bytes a row; how many items have a worth isn't counted yet |

Sizes are row sizes measured in Postgres 17 with made-up rows, indexes included, times
the counts from one snapshot of every house (2026-12-24). A day sees more items than one
snapshot does, so `item_days` will be larger. How many of the 63,000 house + item pairs
are commodities hasn't been counted.

**Columns**

| Facts | `item_now` | `item_hours` | `item_days` |
|---|---|---|---|
| `low`, `p10`, `p25`, `median` | yes | yes | median of the hours it was listed, plus `low_min` and `low_max`, the range of the hourly lows |
| Price of many | `ladder_price[]`, `ladder_units[]`: the 50 cheapest price steps | `cost_10`, `cost_100`, `cost_1000`: average price per unit when buying that many, NULL if fewer are listed | same as hours, median; NULL for gear |
| `units`, `listings`, `units_near_low` (within 10% of `low`) | yes | yes | median of the hours it was listed |
| `low_p25`, `low_p75`: how much the hourly low moved | no | no | the hourly lows a quarter and three quarters of the way up |
| `units_2pct`, `_5pct`, `_25pct`, `_50pct`, `_100pct` (within that much of the lowest price), `units_largest` (at the price with the most units), `price_steps` (different prices) | no | no | median of the hours it was listed |
| `units_new` | no | yes | total |
| `units_undercut`: newly listed below the previous hour's lowest price; `hours_undercut`: in how many hours | no | no | total |
| `low_00`, `low_06`, `low_12`, `low_18` and `sold_00` to `sold_18`: the lowest price and units sold in each 6 hours of the local day, by starting hour | no | no | median of the block's hourly lows; total, NULL if none sold |
| `sold_units`, `unsold_units`, `unknown_units` | no | yes, plus `sold_value` | total, plus `unsold_value` |
| `sold_prices[]`, `sold_at_price[]`: units sold at each price | no | no | yes |
| `sold_sure_units` (a commodity listing shrank), `sell_hours_median` | no | no | yes |
| `ending_codes[]`, `ending_units[]`: units that left, by [how](#ending-codes); `relisted_units`: of `sold_units`, those that may be relists | no | no | total |
| `hours_listed` | no | no | yes |

- **Percentiles** count units, not listings, and are always a price someone asks. Prices per
  unit round up, so a stack never looks cheaper than it is. Bid-only listings count as
  supply but have no price.
- **Sales by price** give the exact median, average, spread and gold total over any number
  of days. Daily medians couldn't be combined. Measured size per row with sales, against
  the three totals they replaced: about 40 bytes more for one price, 110 for five, 850
  for 50.
- **Depth is NULL for items with one price** in every hour, 60% of them (2026-12-18): each
  value would equal `units_near_low`. `price_steps` is still set; it's NULL only where depth
  wasn't computed (`analysis_version` under 3).
- **Size of each day's facts**, measured per `item_days` row in Postgres 17 with made-up
  rows (2026-12-30). A row was 280 bytes before, index included. 100 bytes more is about
  6.5 GB a year, at the 177,000 items listed at once on 2026-12-18.

  | Fact | Bytes a row |
  |---|---|
  | Depth and spread of the lows | 74, or 24 for an item with one price |
  | Undercuts | 15 |
  | 6-hour blocks | 63, or 42 for an item that sold in one block |
  | Endings | 63 for one code, 75 for three, 150 for ten; none if nothing left |
  | Relists | 7 |
- **Hours out of stock** is the house's hours of data that day minus `hours_listed`.
- **`house_hours`** (house_key, observed_at, snapshot_id, analysis_version) and
  **`house_days`** (house_key, day, regular_hours, commodity_hours, analysis_version,
  built_at) record what's done, and tell "no data" from "none listed". They live here, not
  in `app`, so emptying `derived` also resets progress.
- **`market_values`** (house_key, item_id, variant_key, sale_median, units_sold,
  low_median, days_listed, sales_days, buyer_prices, buyer_units, buyer_days, computed_at) sums up the last 14 finished days.
  - `sale_median` is what the item is **worth**: the median price of the units sold. Under
    5 `units_sold` means low confidence. NULL `units_sold` means no day has sales worked out. NULL
    `sale_median` alone means nothing sold, so the site says "no
    recent sales" and shows the lowest listing as an asking price.
  - `buyer_prices[]`, `buyer_units[]`, `buyer_days[]`: [buyers on a dependable day](analyzer.md#sales-a-day),
    at `sale_median` and lower prices, highest first. `buyer_days` is on how many days any sold at that
    price or more, out of the house's `sales_days`. For a price in between, use the next higher one. Prices that add under a
    tenth to the units are left out, which keeps the arrays short. NULL if nothing sold or there are under 7 `sales_days`.
  - `low_median` is what it's usually listed at. It isn't worth: once the cheap listings
    sell, only the overpriced ones are left.
- **`worth_days`** keeps `sale_median` and `units_sold` as they were when they first included
  each day, so a backtest sees what the site showed. A reprocess doesn't change it. It can't
  be rebuilt, starts with the first day after its release, and has no row for a day whose
  worth was never shown, such as one of several built in the same run.
- **No table of single sales.** A house's day is computed from raw in one pass. Any
  outcome can be worked out again while its raw data exists.
- **`item_days` can't be fully rebuilt.** Days older than raw retention exist only here
  and in the 7 days of backups. The analyzer may delete rows, to redo a day, but not
  `TRUNCATE` it. `daily_stats_retention_days` limits it if Blizzard
  [says so](../../PLAN.md#open-questions).
- **`sell_hours_median`** is the median time from first seen to sold, one count per
  listing. A listing whose age is unknown is left out.
- **Sales columns are NULL** where sales weren't computed (`analysis_version` 1), so "not computed" never
  looks like "none sold".
- <a id="ending-codes"></a>**Ending codes** have four digits. 1322 is: sold, listed 5 to 10%
  above the lowest price, gone after 2 to 4 hours, from an 8-hour auction. An unknown age
  makes the last three digits 0.

  | Digit | 0 | 1 | 2 | 3 | 4 | 5 |
  |---|---|---|---|---|---|---|
  | Outcome | | sold | not sold | unknown | | |
  | Price above the lowest when first seen | unknown | none, or a new lowest | up to 5% | up to 10% | up to 25% | more |
  | Age, in hours | unknown | 1 | 2–4 | 5–8 | 9 or more | |
  | Duration, in hours | unknown | 2 | 8 | 24 | | |
- **`relisted_units`** still count as sold. They're whole listings for which the same item and
  quantity was newly listed in the same hour, at the same price or lower.
- **Partitions:** the analyzer calls `derived.ensure_partitions` and
  `derived.apply_retention`, which run as the owner, as for raw.
- **`craft_profits`** (house_key, recipe_id, observed_at, sale_price, asking, per_craft,
  crafts, per_day, sells, sold_days, sales_days) is what each recipe earns now, about 2,300 recipes a house at most.
  - No row means the cost or the product's price isn't known, or the recipe makes no item.
  - Only listings without bonus stats count. Crafted gear that always has random ones
    (8 items on 2026-12-29) has no single price, so it gets no row.
  - `sells` is how many units [one seller sells in a day](analyzer.md#sales-a-day); `sold_days` of `sales_days` had
    any sold for `sale_price` or more. All three and `per_day` are NULL under 7 `sales_days`.
  - `asking` means nothing sold: `sale_price` is only the lowest listing.
- `derived.flip_deals` comes with that feature.

Catalog and app:
- `catalog.items` (id, name, quality, class, subclass, icon_url, sell_price, vendor_pays, purchase_price, purchase_quantity, is_commodity, preview, source_namespace, static_build, fetched_at), `catalog.professions`, `catalog.skill_tiers`, `catalog.recipes` (id, name, profession, skill tier, crafted_item_id, crafted_quantity), `catalog.recipe_reagents` (recipe_id, item_id, quantity); all tagged with the `static_build` they came from
- `app.house_rulesets` (house_id, ruleset_id, confirmed_by, confirmed_at). Admin-editable, because the API doesn't say which ruleset a house belongs to; confirmed in game. Holds only Normal; the site's picker uses `web/src/lib/house.ts` instead.
- `app.settings` (AH cut %, deposit rules, thresholds; per-house overrides), `app.commands`

## Storage and backups

Plain Postgres doesn't compress table data (TOAST aside), so retention and rollups
carry the storage budget. Before going public, measure rows per snapshot, project a
year, and tune retention. If hourly stats don't fit, keep them for less time rather
than adding infrastructure.

**Backups:** Cloud SQL automated daily backups, kept **7 days**. A backup also holds up to 30 days of raw data, so the oldest copy can reach about 37 days. **Accepted (owner, 2026-12-24):** we read the 30-day limit as covering the live database; the risk is that Blizzard reads it as covering backups too. Test a restore once, to a scratch instance, including a full derived rebuild.
