# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Crafting

Do first. [Brief](docs/briefs.md#crafting-profit), which the last task in this file also uses.

- catalog: replace the estimated recipe skills with what trainers ask ([what we know](docs/discovery.md#recipe-skill-and-cooldowns))

### Sales a day

[Brief](docs/briefs.md#sell-odds). In this order.

- crafting: rank by the profit on how many sell a day, with what may not sell in a day in a lower group
- item page: the same for "What should I do with this item?", and delete the sales factor
- backtest: how often the promised units sold, and one seller's share, about 2027-01-20

### Depth pricing

[Brief](docs/briefs.md#depth-pricing).

- site: on the item page, work out the cost of buying N, the lowest price left, and the units ahead of a price
- api + site: sold a day as a range, and days of supply that count restocking

### Analyzer v1

Design: [docs/design/analyzer.md](docs/design/analyzer.md) and [docs/sales-inference.md](docs/sales-inference.md).

- analyzer: reprocess 2026-12-23, 12-24 and 12-28 in production by about 2027-01-20, when their raw data starts to go: some houses' days were rebuilt before the release that records depth, undercuts and endings
- analysis: flip deals, with the [deposit](docs/discovery.md#other)
- analyzer: sales in hours, once a screen shows them

### After Analyzer v1

- claude: move area rules into per-directory CLAUDE.md files ([brief](docs/briefs.md#directory-rules))
- claude: try a cold start and fix what it trips on ([brief](docs/briefs.md#cold-start-test))
- probe: delete discover, static and watch ([brief](docs/briefs.md#trim-cmdprobe))
- probe: simplify find and reagents ([brief](docs/briefs.md#simplify-probe-find-and-reagents))
- scraper: store every ruleset's name and status ([brief](docs/briefs.md#ruleset-names))
- store: remove the `snapshot_ingested` notification, which nothing listens to
- go: share the duplicated `sleep` and integer-narrowing helpers
- site: use the professions chosen on the item page on the crafting page too ([brief](docs/briefs.md#crafting-profit)); until then, picking one profession is enough

### Game data the API doesn't have

One [brief](docs/briefs.md#game-data-the-api-doesnt-have) covers all of these. The discovery comes first: it decides which addon tasks are still needed.

- discovery: which data can we get from the game client or community sources such as forever-db, and may we use it
- addon: a small addon the owner runs now and then, with a job that reads its file
- addon: what each profession trainer teaches, with the skill and price
- addon: what vendors sell, with price, stack size and limited stock
- addon: the source the game gives for each recipe, if it's any use

## Plans

Features and ideas. When one is ready, break it into tasks above.

- Phase 1 wrap-up: check its acceptance criteria in PLAN.md, list what's missing
- Rest of the site (Phase 3): flip deals, status page, admin area
- Name item variants ("of the Bear"): the API gives only bonus numbers
- Go public (Phase 5): Firebase Hosting in front, a tested backup restore, uptime check, rate limiting, privacy policy ([brief](docs/briefs.md#privacy-policy)), then drop the password
- Nightly Blizzard API smoke test in Actions, with its own API client
- Alert when houses stop updating: runs still succeed, so nothing is sent today
- Backtest flip signals (Phase 6)
- Price check on the item page: the chance to sell at any price within 2, 8 and 24 hours ([brief](docs/briefs.md#sell-odds))
- Real size: what buying N does to the price, large blocks at one price, gold a day at a size you can trade ([brief](docs/briefs.md#real-size))
- Price bounds: floors and ceilings from vendor, disenchant and craft prices; craft margins over time ([brief](docs/briefs.md#price-bounds))
- Market timing: weekday and time-of-day cycles with how reliable they are, how fast dips recover, alerts on sudden changes ([brief](docs/briefs.md#market-timing))
- Catch up with Booty Bay Broker: relists, confidence and trend on worth, a public methodology page ([brief](docs/briefs.md#catching-up))
- EU region (Phase 7): two scrapers starting together can collide creating partitions
