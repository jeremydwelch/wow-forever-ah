# Tasks

One line each. A task that needs context links to its brief in
[docs/briefs.md](docs/briefs.md); design lives in [PLAN.md](PLAN.md) and `docs/design/`. Top of a list = do next.
What only the owner can do is in [OWNER_TASKS.md](OWNER_TASKS.md).

## Tasks

One PR each. The PR that finishes a task deletes its line, and its brief.

### Next

Item pages by type, in this order ([brief](docs/briefs.md#item-pages-by-type)):

- web: split the item page into gear, recipe and material templates, with no visible change
- site: gear pages drop "What should I do with this item?" and show what a vendor pays
- catalog: rank what drops an item by rate and confidence together
- catalog: record which item teaches each recipe
- site: gear's "How do I get it?" shows only crafting, with a link to the recipe's item and what drops it, and drops
- site: recipe pages show what the recipe makes, and where to get it even if it was never listed
- site: material pages list gathering and mobs separately

Then:

- claude: try a cold start and fix what it trips on ([brief](docs/briefs.md#cold-start-test))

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
- Rest of the site (Phase 3): status page, admin area
- Name item variants ("of the Bear"): the API gives only bonus numbers
- Go public (Phase 5): Firebase Hosting in front, a tested backup restore, uptime check, rate limiting, privacy policy ([brief](docs/briefs.md#privacy-policy)), then drop the password
- Nightly Blizzard API smoke test in Actions, with its own API client
- Backtest flip signals (Phase 6)
- Price check on the item page: the chance to sell at any price within 2, 8 and 24 hours ([brief](docs/briefs.md#sell-odds))
- Real size: what buying N does to the price, large blocks at one price, gold a day at a size you can trade ([brief](docs/briefs.md#real-size))
- Price bounds: floors and ceilings from vendor, disenchant and craft prices; craft margins over time ([brief](docs/briefs.md#price-bounds))
- Market timing: weekday and time-of-day cycles with how reliable they are, how fast dips recover, alerts on sudden changes ([brief](docs/briefs.md#market-timing))
- Catch up with Booty Bay Broker: relists, confidence and trend on worth, a public methodology page ([brief](docs/briefs.md#catching-up))
- EU region (Phase 7): two scrapers starting together can collide creating partitions
