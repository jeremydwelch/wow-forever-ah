# Analyzer (`cmd/analyzer`)

Built so far: steps 1 to 5 below, without hourly sales, and the partitions. Background: [plan](analyzer-plan.md). Tables: [data model](data-model.md#derived-layer-rebuildable).

A run-once job, started by Cloud Scheduler every hour, 20 minutes after the scraper; locally, compose or `make analyze`. Reads `raw`, `catalog` and `app.settings`; writes `derived` only. Every function in `internal/analysis` is pure and unit-tested with golden fixtures. Each run, for each house:

1. **Now:** rewrite `item_now` from the latest snapshot of each kind that isn't `suspect`. A house whose raw data is gone gets no rows, so prices never outlive the 29 days. One read covers all houses, in the same way as history below. `now_seconds` in the log is how long this step took; history only gets what's left of the 12 minutes.
2. **Hours:** add `item_hours` for each `ok` commodity snapshot not in `house_hours`. Each is compared with the `ok` one before it, so the oldest snapshot gets no row. An item that ran out gets a row with 0 units.
3. **Days:** build `item_days` for each finished local day not in `house_days`. A day is finished once the house has an `ok` snapshot from a later day, because the first scrape after midnight still returns the hour before it. Prices, units and listings are medians of the hours the item was listed. Of two middle values it takes the lower. An item neither listed that day nor sold in its first hour gets no row. It also holds the day's [guessed sales](../sales-inference.md).
4. **Worth:** redo `market_values` for each house with a day built after its values were: the median price of the units sold in its last 14 finished days. The first values to include a day are also kept in `worth_days`.
5. **Craft profits:** rewrite `craft_profits` for every recipe. This runs right after step 1, so profits match the prices beside them. Worth is from the run before.

**Hours and days are built together**, one local day at a time, for as many houses as fit in memory (`passListings`). Each pass reads the day's listing versions once and replays the snapshots.

- **It reads whole partitions from start to end.** Vacuum spreads each house's rows over most of a day's partition. Through an index, one large house's day took about 13 minutes in production: 2.6 GB in 8 KB reads, and the same pages again for the next house.
- **Hours look back 30 hours** before the first snapshot. No listing lasts longer than about [24.8 hours](../discovery.md#how-long-listings-last-2026-12-29).
- **A day looks back 50 hours,** and also reads versions that ended before it. That tells when each listing was first seen, up to 25 hours before, and the lowest price then, which could be a listing 25 hours older still.
- **A big house's day is read in two parts,** gear and commodities, because three days of both don't fit in the job's 3 GB. With made-up listings, the largest read took a third less memory than before days looked back 50 hours.
- **Today comes first,** so current graphs don't wait for a backlog. Then the oldest day.
- History goes back 28 days, not 29: the oldest day raw keeps can lack listings posted the day before.
- It stops starting new passes 12 minutes into a run, because Cloud Run stops the job at 25 and the last pass and step 4 come after. Then the job logs `hours_left` and `days_left`, and the next run carries on.

Each house's now, hour or day is one transaction, so a stopped run resumes cleanly and the site never shows half of one. The job also creates and drops the partitions.

- **Sales inference:** compare each `ok` snapshot with the previous `ok` one and guess whether missing listings sold. Rules, examples and limits: [sales inference](../sales-inference.md).
- **Flips** (`analysis.FlipOf`, worked out by the [API](api.md) on each request): buy an item's cheapest units and sell them again for more.
  - **Buy** every unit below the price you'll sell for, because any left would sell first. Of all the prices to stop at, it takes the one that earns the most.
  - **Sell** for worth, or for the lowest listing left if that's less. Only as many units as [one seller sells in a day](#sales-a-day) at that price.
  - **Profit** = sales after the cut − what the units cost − lost deposits. A day's units sell on 80% of days (60% for what doesn't stack), so each sale comes with 0.25 (0.67) failed 24-hour listings, and those lose their deposit.
  - **Guards:** worth is a median of real sales, so a few odd prices don't move it, and it takes 7 days of sales. If the price has dropped for good, there are usually too many cheap units to sell in a day. A slow drop in a thin market can still look like a flip.
  - **Limits:** it assumes a stack can be bought in part, and it knows the 50 cheapest price steps.
- **Craft profit:** reagent cost = the units listed below the vendor price, then the rest from the vendor. Vendor price applies only to items in the **vendor item list** (`internal/catalog/vendor_items.json`, compiled in; the analyzer will read a replacement from `VENDOR_ITEMS_FILE` without a rebuild, planned) and is `purchase_price / purchase_quantity` from the API (vials are priced per 5, arrows per 200). Output value = the lower of worth and the lowest listing, after the cut; selling the product to a vendor comes with [price bounds](../briefs.md#price-bounds). Profit a day is capped by the recipe's cooldown (`internal/catalog/cooldowns.json`, compiled in), for one character. Profit per craft, with confidence. Rank per profession per house. Nine recipes make a random number, such as 1 to 5 bombs; they count as the average, rounded down. Left out: a product with random bonus stats, which has no single worth, and crafting a reagent instead of buying it.
- Economics (cut %, deposit rules, Blackwater differences) live in `settings`.

## Sales a day

How many units one seller can expect to sell in a day at the price the site uses: worth, or the lowest listing if that's less. Step 1 is saved with worth (`analysis.Buyers`) and step 2 with each craft (`analysis.Demand`). Not verified yet ([backtest](#backtest)).

1. **Buyers on a dependable day.** Whoever paid your price or more would have bought yours first. So count the units sold at that price or more on each of the last 14 days, and take the number that enough days reached: 80% of them (12 of 14) for what stacks, called **high** confidence, and 60% (9 of 14) for the rest, called **medium**. Days when undercutters held the price below yours count as 0, so usual competition is included. Under 7 days of data gives no answer.
2. **One seller's share:** 25% of those, rounded down, but at least 1 if there were any. Rivals undercut during the day. The 25% is a guess.
3. **Ranking.** The crafting page: profit on that many sales a day, within the cooldown and what reagents allow. "What should I do with this item?": profit per unit of the item, beside how many sell a day. So the top option is for your first units, and the next one for what's left.
4. **Below 1 a day,** an item goes in a lower group, "May not sell in a day", with the number of days it did sell. There, both pages rank by profit × those days. The item page mentions one if it earns more than what it recommends.

- **Example:** a sword that sold 3, 5, 4, 0, 6, 8, 5, 2, 7, 5, 6, 1, 9 and 5 units on 14 days sold 5 or more on 9 of them. A quarter of 5 is 1 a day.
- **Duration:** everything is ranked by the day. What stacks is best posted for 8 hours, about a third of the day's units each time, because the deposit is a third and you can match a new price. The rest: 24 hours.
- **Not verified:** that 80% and 60% come true, and the 25%. The [backtest](#backtest) measures both.
- **Known errors:** a listing cancelled and posted again looks like a sale ([why it isn't corrected](../sales-inference.md#known-limits)). After a lasting price rise, the number is too low for some days.

### Backtest

`analyzer -backtest -house 114` works out sales a day for each of the house's last 7 days from the days before it, checks it against what then sold, and logs the result ([how to run it](../google-cloud-setup.md#from-now-on)). It writes nothing. A day needs 7 days with sales before it and one finished day after it. Results are apart for `stackable` items and the `other`, each with how many were tested (`of`) and percentages:

| Result | Question | What we want |
|---|---|---|
| `reached` | Did an item's buyers on a dependable day come? | 80% for stackable, 60% for the rest |
| `sure_reached` | The same at any price, counting only units that sold for sure (a commodity listing shrank) | Also 80%. If only this one is off, our sale rules are the likely cause |
| `slow_sold_any` | Did any sell of an item that "may not sell in a day"? | Under 80% and 60% |
| `listings_as_shown` | Did listings no bigger than the number we show sell out in a day? | 80% and 60% |
| `listings_to_25_percent` and so on | The same by size, in percent of the item's buyers (more than 10, up to 25) | The biggest size that reaches 80% and 60% is the share to use instead of 25% |
| `listings_slow` | The same for items that "may not sell in a day" | Under 80% and 60% |
| `units_maybe_relists` | How many of the units sold may be [relists](../sales-inference.md#known-limits)? | Under about 10% |

- **Listings** are 24-hour ones at the lowest price when first seen, and not above worth. `pulled_percent` left early without selling out, mostly cancelled, so we can't know if they'd have sold: the truth is between `sold_percent` and that plus `pulled_percent`.
- **Limits:** a listing stands for a seller, but some post several. Except for `sure_reached`, sales are our own guesses. In the made-up market they were right about 94% of gear listings and 97% of commodity ones.
- **Cost:** 20 seconds a day tested and 1.2 GB, measured on 4 cores with 250,000 made-up listings at once. It starts no new day after 12 minutes.

## Reprocessing
- `analyzer -reprocess-from 2027-01-01 [-reprocess-to 2027-01-07] [-house 114]` (later also an admin command) marks those hours and days and exits. The next runs rebuild them from `raw`, after any new data, so a long rebuild doesn't hold up current prices.
- A mark is `analysis_version` 0. Old rows stay until their replacement is saved, in one transaction per house and hour or day.
- Days whose raw data is incomplete or gone are refused. A marked day that gets too old before its turn keeps its old rows.
- `analysis_version` is a constant in the code, raised when the logic changes. It says which logic built a day. During a long reprocess the site shows old and new days side by side.
- There is no second copy to switch to: a new version could only cover the 29 days raw has, so switching would lose older history.
