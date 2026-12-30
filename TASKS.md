# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Crafting

Do first. One [brief](docs/briefs.md#crafting-profit) covers all of these; the last PR deletes it.

- analysis: a recipe's cost, buying each reagent at the depth needed or from a vendor
- analysis: a recipe's profit for one craft and for a day's sales, after the cut
- analyzer: save every recipe's profit for each house, each run
- api + site: a crafting page per profession, most profit a day first, with the cost of each reagent
- site: remember my professions in the browser, and show only their recipes
- site: the item page lists the recipes that make and use the item

### Item tooltips

- api + site: show an item's tooltip from `catalog.items.preview`, on hover or focus in lists and in full on the item page; say when random bonus stats are missing

### Facts to record

Nothing is lost if these are merged and reprocessed by about 2027-01-20; after that, a day for each day late. [Brief](docs/briefs.md#facts-to-record).

- analyzer: record how deep each day's market was near the lowest price, and how much the hourly low moved
- analyzer: record units listed below the lowest price, and each day in four 6-hour blocks
- analyzer: record how listings ended by price, age and duration, and suspected relists
- analyzer: keep each day's worth as it was shown, for the backtest

### Depth pricing

[Brief](docs/briefs.md#depth-pricing).

- site: on the item page, work out the cost of buying N, the lowest price left, and the units ahead of a price
- api + site: sold a day as a range, and days of supply that count restocking

### Analyzer v1

Design: [docs/design/analyzer.md](docs/design/analyzer.md) and [docs/sales-inference.md](docs/sales-inference.md).

- analyzer: reprocess all raw data, so older days get sales; from about 2027-01-21 the oldest days are lost
- analysis: flip deals (needs the deposit formula)
- analyzer: sales in hours, once a screen shows them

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
- Go public (Phase 5): domain on Cloudflare, attribution, privacy policy ([brief](docs/briefs.md#privacy-policy))
- Nightly Blizzard API smoke test in Actions, with its own API client
- Alert when houses stop updating: runs still succeed, so nothing is sent today
- Backtest flip signals (Phase 6)
- Sell odds: the chance a listing sells at a price within 2, 8 and 24 hours, with our hit rate published ([brief](docs/briefs.md#sell-odds))
- Real size: what buying N does to the price, large blocks at one price, gold a day at a size you can trade ([brief](docs/briefs.md#real-size))
- Price bounds: floors and ceilings from vendor, disenchant and craft prices; craft margins over time ([brief](docs/briefs.md#price-bounds))
- Market timing: weekday and time-of-day cycles with how reliable they are, how fast dips recover, alerts on sudden changes ([brief](docs/briefs.md#market-timing))
- Catch up with Booty Bay Broker: relists, confidence and trend on worth, a public methodology page ([brief](docs/briefs.md#catching-up))
- EU region (Phase 7): two scrapers starting together can collide creating partitions
