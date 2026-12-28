# Analyzer (`cmd/analyzer`)

Built so far: steps 1 to 3 below, without sales or `market_values`, and the partitions. Background: [plan](analyzer-plan.md). Tables: [data model](data-model.md#derived-layer-rebuildable).

A run-once job, started at 20 past each hour, after the scrape, by Cloud Scheduler; locally, compose or `make analyze`. Reads `raw`, `catalog` and `app.settings`; writes `derived` only. Every function in `internal/analysis` is pure and unit-tested with golden fixtures. Each run, for each house:

1. **Now:** rewrite `item_now` from the latest snapshot of each kind that isn't `suspect`. A house whose raw data is gone gets no rows, so prices never outlive the 29 days. Measured with 1.33 million made-up listings in 12 houses, in a cloud session: about 10 seconds and 90 MB of memory. The production database is much smaller, so expect longer.
2. **Hours:** add `item_hours` for each `ok` commodity snapshot not in `house_hours`, oldest first.
   - Each is compared with the `ok` one before it, so the oldest snapshot gets no row. An item that ran out gets a row with 0 units.
   - Up to 24 hours of a house are built from one read of its listing versions, because reading even one old snapshot goes through three days of history. The house furthest behind goes first.
   - It goes back 28 days, not 29: the oldest day raw keeps can lack listings posted the day before.
3. **Days:** build `item_days` from raw for each finished local day not in `house_days`, then refresh `market_values`. A day is finished once the house has an `ok` snapshot from a later day, because the first scrape after midnight still returns the hour before it.
   - It reads each day's listing versions once and replays the snapshots in memory. Days go back 28 days, like hours.
   - Prices, units and listings are medians of the hours the item was listed. Of two middle values it takes the lower. An item never listed that day gets no row.
   - Measured with made-up data, in a cloud session: about 3 seconds per day for a house with 110,000 listings.

Days are built before hours: there are few of them, while hours can use up every run's time. History (steps 2 and 3) stops starting new work 15 minutes into a run. Then the job stops, logs `hours_left` and `days_left`, and the next run carries on.

Each house's now, hour or day is one transaction, so a stopped run resumes cleanly and the site never shows half of one. The job also creates and drops the partitions.

- **Sales inference:** compare each `ok` snapshot with the previous `ok` one and guess whether missing listings sold. Rules, examples and limits: [sales inference](../sales-inference.md).
- **Market value:** the median sale price over [14 days](data-model.md#derived-layer-rebuildable). The site shows it beside the current price from `item_now`.
- **Flips:** buy price below market value after **AH cut + deposit × (1 − sell probability)**. Output expected profit, ROI, estimated days to sell, and capital needed. Guard against outliers, thin markets and price manipulation. Rank by risk-adjusted profit.
- **Craft profit:** reagent cost = min(AH cost at the depth needed, vendor price). Vendor price applies only to items in the **vendor item list** (`internal/catalog/vendor_items.json`, compiled in; the analyzer will read a replacement from `VENDOR_ITEMS_FILE` without a rebuild, planned) and is `purchase_price / purchase_quantity` from the API (vials are priced per 5, arrows per 200). Output value = max(AH net, vendor sell). Profit per craft, with confidence. Rank per profession per house.
- Economics (cut %, deposit rules, Blackwater differences) live in `settings`.

## Reprocessing
- `analyzer -reprocess-from 2027-01-01 [-reprocess-to 2027-01-07] [-house 114]` (later also an admin command) marks those hours and days and exits. The next runs rebuild them from `raw`, after any new data, so a long rebuild doesn't hold up current prices.
- A mark is `analysis_version` 0. Old rows stay until their replacement is saved, in one transaction per house and hour or day.
- Days whose raw data is incomplete or gone are refused. A marked day that gets too old before its turn keeps its old rows.
- `analysis_version` is a constant in the code, raised when the logic changes. It says which logic built a day. During a long reprocess the site shows old and new days side by side.
- There is no second copy to switch to: a new version could only cover the 29 days raw has, so switching would lose older history.
