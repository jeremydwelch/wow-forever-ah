# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Depth pricing

[Brief](docs/briefs.md#depth-pricing).

- site: on the item page, work out the cost of buying N, the lowest price left, and the units ahead of a price
- api + site: sold a day as a range, and days of supply that count restocking

### Analyzer v1

Design: [docs/design/analyzer.md](docs/design/analyzer.md) and [docs/sales-inference.md](docs/sales-inference.md).

- analysis: flip deals, with the [deposit](docs/discovery.md#other)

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

[Brief](docs/briefs.md#game-data-the-api-doesnt-have). What EG Link has is built; the rest waits for the addon's first harvest (below).

- catalog: stop using a vendor price where no vendor sells the reagent: Winter Veil's three after the event, and the two Alliance-only ones in Horde houses ([list](docs/discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15))
- addon: the deposit of each auction the owner posts

### Waiting

Skip these until what they wait for is done. The owner's part is in [OWNER_TASKS.md](OWNER_TASKS.md).

- After the owner's first harvest ([brief](docs/briefs.md#game-data-the-api-doesnt-have)):
  - catalog: trainer skills from the addon's file, for the recipes EG Link lacks
  - catalog: check EG Link's vendor list against the addon's file
  - catalog: add the owner's loot to what drops an item and what containers give (needs loot in the harvest)
  - catalog: what each disenchant group gives (needs disenchants in the harvest)
- After the backtest, about 2027-01-20: analysis: set one seller's share from it, and correct for relists if they're common ([brief](docs/briefs.md#sell-odds))
- Once a screen shows them: analyzer: sales in hours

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
