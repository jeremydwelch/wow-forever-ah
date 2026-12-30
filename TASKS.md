# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Crafting

Do first. [Brief](docs/briefs.md#crafting-profit), which the last task in this file also uses.

- fix: every profession on the crafting page says "We can't work out a profit for any of these recipes here right now" ([what we know](docs/briefs.md#crafting-page-is-empty))
- catalog: replace the estimated recipe skills with what trainers ask ([what we know](docs/discovery.md#recipe-skill-and-cooldowns))
- site: the item page lists the recipes that make and use the item

### Depth pricing

[Brief](docs/briefs.md#depth-pricing).

- site: on the item page, work out the cost of buying N, the lowest price left, and the units ahead of a price
- api + site: sold a day as a range, and days of supply that count restocking

### Analyzer v1

Design: [docs/design/analyzer.md](docs/design/analyzer.md) and [docs/sales-inference.md](docs/sales-inference.md).

- analyzer: reprocess 2026-12-23, 12-24 and 12-28 in production by about 2027-01-20, when their raw data starts to go: some houses' days were rebuilt before the release that records depth, undercuts and endings
- analysis: flip deals (needs the deposit formula)
- analyzer: sales in hours, once a screen shows them

### What to do with an item

[Brief](docs/briefs.md#what-to-do-with-an-item).

- analysis: what one unit of an item earns by vendor, auction or crafting, following recipes that lead to other recipes
- api: an item's options, most profit first, with the reagents the visitor already has counted as free
- site: "What should I do with this item?" on the item page: a recommendation, every option, and ticks for reagents I have

### After Analyzer v1

- claude: move area rules into per-directory CLAUDE.md files ([brief](docs/briefs.md#directory-rules))
- claude: try a cold start and fix what it trips on ([brief](docs/briefs.md#cold-start-test))
- probe: delete discover, static and watch ([brief](docs/briefs.md#trim-cmdprobe))
- probe: simplify find and reagents ([brief](docs/briefs.md#simplify-probe-find-and-reagents))
- scraper: store every ruleset's name and status ([brief](docs/briefs.md#ruleset-names))
- store: remove the `snapshot_ingested` notification, which nothing listens to
- go: share the duplicated `sleep` and integer-narrowing helpers
- site: remember my professions in the browser, and show only their recipes ([brief](docs/briefs.md#crafting-profit)); until then, picking one profession is enough

### Game data the API doesn't have

One [brief](docs/briefs.md#game-data-the-api-doesnt-have) covers all of these. The discovery comes first: it decides which addon tasks are still needed.

- discovery: which data can we get from the game client or community sources such as forever-db, and may we use it
- addon: a small addon the owner runs now and then, with a job that reads its file; first the auction deposit by item, amount and duration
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
- Sell odds: the chance a listing sells at a price within 2, 8 and 24 hours, with our hit rate published ([brief](docs/briefs.md#sell-odds))
- Real size: what buying N does to the price, large blocks at one price, gold a day at a size you can trade ([brief](docs/briefs.md#real-size))
- Price bounds: floors and ceilings from vendor, disenchant and craft prices; craft margins over time ([brief](docs/briefs.md#price-bounds))
- Market timing: weekday and time-of-day cycles with how reliable they are, how fast dips recover, alerts on sudden changes ([brief](docs/briefs.md#market-timing))
- Catch up with Booty Bay Broker: relists, confidence and trend on worth, a public methodology page ([brief](docs/briefs.md#catching-up))
- EU region (Phase 7): two scrapers starting together can collide creating partitions
