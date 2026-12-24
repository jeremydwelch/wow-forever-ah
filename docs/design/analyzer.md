# Analyzer (`cmd/analyzer`)

**Under review:** see the [draft plan](analyzer-plan.md). Not built yet. Tables: [data model](data-model.md#derived-layer-rebuildable).

A run-once job: processes every `raw.snapshots` row with no matching `app.snapshot_progress` row, oldest first, then exits. Cloud Scheduler runs it every ~15 min; locally, compose or `make analyze`. Reads `raw` and `catalog` only; writes `derived` only. Also owns derived maintenance: create upcoming partitions, drop expired derived partitions, daily rollups (from raw). Supports [`reprocess`](#reprocessing). Every function in `internal/analysis` is pure and unit-tested with golden fixtures.
- **Per-snapshot stats:** price percentiles and depth per item/variant per house.
- **Sales inference:** compare each `ok` snapshot with the previous `ok` one and guess whether missing listings sold, expired or were cancelled. Rules, examples and limits: [sales inference](../sales-inference.md).
- **Market value:** trimmed median of recent lows plus 7/14/30-day baselines, volatility, and confidence (thin markets or few snapshots mean low confidence).
- **Flips:** buy price below market value after **AH cut + deposit × (1 − sell probability)**. Output expected profit, ROI, estimated days to sell, and capital needed. Guard against outliers, thin markets and price manipulation. Rank by risk-adjusted profit.
- **Craft profit:** reagent cost = min(AH cost at the depth needed, vendor price). Vendor price applies only to items in the **vendor item list** (`internal/catalog/vendor_items.json`, compiled in; the analyzer will read a replacement from `VENDOR_ITEMS_FILE` without a rebuild, planned) and is `purchase_price / purchase_quantity` from the API (vials are priced per 5, arrows per 200). Output value = max(AH net, vendor sell). Profit per craft, with confidence. Rank per profession per house.
- Writes `derived.*` tagged with `analysis_version` and `run_id`; records progress in `app.snapshot_progress`.
- Economics (cut %, deposit rules, Blackwater differences) live in `settings` (check the values in game).

## Reprocessing
- `analyzer reprocess --house all --from 2027-01-01 --to 2027-02-01` (also an admin command): replays snapshots in order from `raw`, recomputes every derived table for that range, and records an `analysis_runs` row.
- **Small fixes:** delete and recompute per snapshot inside a transaction (the site never shows half-written data for a snapshot).
- **Full rebuilds after a logic change:** write into a new `analysis_version` alongside the old one; the API reads the version named in `app.settings.active_analysis_version`; flip the pointer when the rebuild finishes, then delete the old version. No downtime, and an easy rollback.
- Analysis that depends on settings (cut %, thresholds) is reproducible because the run records the settings it used.
