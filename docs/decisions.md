# Decisions

What was decided, when and why. Newest first. Add a row when a choice would be
hard to guess from the code.

| Date | Decision | Reason |
|---|---|---|
| 2026-12-31 | A container's worth is shown only if players opened 20 or more; under that the site lists what was in it | Three or four opens, as lockboxes have, would price one on a single lucky item. The same line as for drop rates |
| 2026-12-31 | Where to learn a recipe and what drops an item are shown only on the item page; the crafting page links each name to it (owner) | The crafting page already has a lot |
| 2026-12-31 | How often an item drops is the share of recorded loots that had it, group loots included, shown as a percentage only from 20 loots | One plain number for every kind of source. EG Link's chance per kill needs kill counts, which nodes, chests and containers don't have and group loots overcount, and dungeon mobs are only looted in groups. A source's loots have a median of 5, so under 20 a percentage would mislead |
| 2026-12-31 | The vendor list is the reagents EG Link saw sold in unlimited stock, Coal and Simple Flour included; those sold only in limited stock are left out | Its prices equal the game client's for all 58, and it agrees with the owner's in-game check on five items. For Coal and Simple Flour it has dozens of vendors of both factions against one earlier check. A craft can't count on a vendor that holds a few. This replaces 2026-12-15's hand-kept list from Classic's |
| 2026-12-31 | A recipe that both an item and a trainer teach shows the lower skill | The filter answers "can I learn it yet", and either way of learning will do. 8 of the 29 such recipes differ |
| 2026-12-31 | Game data the API lacks comes from EG Link, credited on the site, and from our own addon for what EG Link lacks | EG Link has trainers, vendors and quests now, under CC BY 4.0, which asks only for credit. It has no disenchanting or deposits, and few high-skill recipes, so the addon fills those. This replaces 2026-12-30's "not from EG Link". Forever Drop Tables is share-alike and not decided ([what each holds](discovery.md#game-data-sources-2026-12-31)) |
| 2026-12-31 | The item page recommends only what sells in a day, and mentions a slower option that earns more | Recommending the slow one could leave the item unsold for days. Leaving it out would tell someone with a rare item to sell it to a vendor |
| 2026-12-31 | Sell odds answer "how many sell in a day at this confidence", counted from past days that sold at that price or more | The first plan measured listings by how far above the lowest price they were, but our rules never call a whole listing sold while a cheaper one remains, so it would measure our own rule. The visitor's quantity isn't needed either. High is 80% of days for what stacks, medium 60% for the rest, chosen by the owner and not verified |
| 2026-12-31 | Sales that may be relists still count as sales | Leaving them out lost far more real sales than it removed wrong ones, in a made-up market ([numbers](sales-inference.md#known-limits)) |
| 2026-12-30 | Scrape about 5 minutes after the houses update, set by one number, `scrape_minute` | Starting on the hour, the scraper often gave up seconds before the :15 update, so prices reached the site an hour later than needed. When the minute drifts, someone has to change the number |
| 2026-12-30 | Skills to learn recipes come from the game client's tables only, in a file, not from the API or EG Link | The client has every scroll, so it covers 1,680 recipes where the API's items covered 680, and agrees with all 737 of them. EG Link has trainers' skills too, but the owner doesn't want to use it for now |
| 2026-12-30 | The crafting page estimates the skill for recipes no item teaches, marked "about" | Only trainers know the real one. A filter that is often 5 to 25 off is still useful, and real numbers can replace the list later |
| 2026-12-30 | Recipe cooldowns are a hand-kept list, taken from the game client's tables | Blizzard's API doesn't have them, and only 15 recipes do. A game update can change them: check the list against a new client build ([how](discovery.md#recipe-skill-and-cooldowns)) |
| 2026-12-30 | "What should I do with this item?" greys out options with no sales behind their price, lists them last and never recommends them | One silly listing would win. A confidence rating for everything sold at auction comes later |
| 2026-12-30 | Crafting profit is built before flips and the other new features | The owner wants to know what to craft and sell. Flips waited for the deposit formula |
| 2026-12-30 | Each day's worth is kept in its own table, not on `item_days` | A reprocess rewrites `item_days`, which would replace what the site showed with hindsight. Cost: about 90 bytes more per item and day |
| 2026-12-30 | Record the facts for sell odds, depth and timing before building what uses them | Raw data is gone after 29 days, and the daily rows we keep can't give them. Cost: at most about 200 bytes more on a 280-byte `item_days` row, 13 GB a year ([measured](design/data-model.md#derived-layer-rebuildable)) |
| 2026-12-30 | An addon may come back, but only to collect game data that rarely changes, run by hand | The API lacks deposits, trainers' skills and vendor stock. Prices and the owner's own trades stay out of it, unlike the addon dropped on 2026-12-14. Community sources are checked first ([brief](briefs.md#game-data-the-api-doesnt-have)) |
| 2026-12-29 | Claude reviews each PR once, when it leaves draft, and only comments | Reviews use the owner's Claude subscription limits, and reviewing every push would repeat them for each rebase of a stack. Risk: fixes made after the review aren't reviewed |
| 2026-12-29 | Vendor deals trust the item's vendor price for gear with bonus stats too | In real listings such gear stops just under that price, like plain items: half of the deals are within 1% of it |
| 2026-12-29 | The site lives at `auctions.juiceboxapps.com`, through a Cloud Run domain mapping until launch | One domain serves later projects too, and has no Blizzard trademark. The mapping is free but a preview feature. Firebase Hosting replaces it at launch, at the same address |
| 2026-12-29 | The analyzer builds a day for several houses in one read of the whole partitions, with indexes turned off | Vacuum scatters each house's rows, so an index read most of the partition anyway, in small reads, once per house. Production added no hourly history that way. Cost: 3 GB of memory instead of 1 |
| 2026-12-29 | Until launch, one Cloud Run service serves the site and the API, behind a shared password. Firebase Hosting comes at launch | One thing to deploy. The password lets the Blizzard question, privacy policy and domain wait |
| 2026-12-29 | Build the site as an MVP first: item search and an item page, without "worth" | Prices and history are ready and useful alone. Worth needs sales |
| 2026-12-29 | The API has only the endpoints the screens use, with hand-written TypeScript types. No OpenAPI or flexible query endpoint yet | Three endpoints with one caller don't need a generated client |
| 2026-12-29 | Plain CSS instead of Tailwind and shadcn/ui | Two screens need about 300 lines, and there's less to learn |
| 2026-12-28 | A failed analyzer run is not retried | Its retry ran into the next scrape and slowed it from 1 minute to 15 or more. Hours the scraper misses are lost; the analyzer catches up an hour later |
| 2026-12-25 | An item's worth is its median sale price over 14 days, not a listing price or an average | Overpriced listings would raise a listing price once the cheap ones sell. One cancelled 50g listing mistaken for a sale moves ten sales at 50s to an average of 5g; the median stays 50s |
| 2026-12-25 | Daily rows store units sold at each price | Medians of days can't be combined, and this can't be filled in once raw data is gone |
| 2026-12-25 | Hourly history for commodities only; gear gets daily rows and the latest hour | Hourly rows for every variant take about 22 GB, and most gear barely trades |
| 2026-12-25 | No table of single sales; each day is computed from raw in one pass | It would be the largest derived table, and nothing on the site reads it |
| 2026-12-25 | Redo days in place instead of building a second version and switching to it | A new version could only cover the 29 days raw has, so switching would lose older days |
| 2026-12-25 | Analyzer progress lives in `derived`, not `app` | Emptying `derived` then also resets progress, so the two can't disagree |
| 2026-12-25 | A listing that vanishes when it would expire counts as not sold, even if it was the cheapest | A rare item's only listing is always the cheapest, so price alone would count every expiry as a sale. Risk: some real sales are missed ([rules](sales-inference.md)) |
| 2026-12-25 | Daily stats use local days: Pacific for US, Paris for EU | UTC midnight splits the US evening peak in two. Days can't be recut once their raw data is deleted |
| 2026-12-25 | Item variants ("of the Bear") get separate stats | Mixing them blurs prices and breaks the "was it the cheapest?" test. Cost: about 2.6 times the rows |
| 2026-12-24 | Keep scraped data under 30 days, and daily price stats without a limit | The stats are our own analysis, not copies of API data, and identify no player. Risk: §2(r) says "all Data" with no exception for anonymous data, and §9 says Blizzard owns derivatives. We still [ask Blizzard](../PLAN.md#open-questions) before going public |
| 2026-12-24 | Leave out recipe reagents that Blizzard lists with quantity 0, with a warning | One such reagent stopped the whole catalog run. 30 recipes have one, always item 11082 or 11175 (an enchanting essence). If a 0 is wrong, that recipe's cost is too low |
| 2026-12-24 | When a payload has a listing twice, keep the last entry | Rejecting the payload lost the house's whole hour. In the payloads checked, only the bid differed, and the later one was higher |
| 2026-12-24 | Accept that backups can hold data up to about 37 days old | We read the 30-day limit as covering the live database. Risk: Blizzard reads it as covering backups too |
| 2026-12-24 | Keep raw data 29 days, not 30 | Retention deletes whole days, so 30 would overshoot the limit |
| 2026-12-24 | The suspect check counts suspect snapshots in its median | A drop that lasts becomes normal after 4 hours instead of being ignored forever |
| 2026-12-23 | The scraper and analyzer are run-once jobs started by Cloud Scheduler, not services | Nothing to keep alive between runs, and Cloud Run bills only while a job runs |
| 2026-12-22 | Host everything on Google Cloud except the domain, for about $20–30 a month | Managed services and one console. Over the old $5 target. Billing alerts are on |
| 2026-12-17 | The catalog is its own job, separate from the scraper | The scraper only does auction snapshots; static data barely changes |
| 2026-12-17 | A change in `time_left` alone doesn't make a new listing version | It was 38% of all new versions |
| 2026-12-15 | Retention is a setting per layer, with no long-term raw archive | API terms §2(r) allow at most 30 days of API data ([terms](discovery.md#blizzard-developer-api-terms-read-2026-12-15)) |
| 2026-12-15 | Vendor reagents are a hand-kept list that starts from Classic's | The API can't tell which items vendors sell ([list](discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)) |
| 2026-12-14 | Crafting is in scope | `static-forever-us` has recipes, reagents and vendor prices |
| 2026-12-14 | Fetch each house once, through ruleset 2, and key by `house_id` | Every ruleset lists the same houses with the same data |
| 2026-12-14 | Drop the Lua addon, SavedVariables watcher and Proton work from plan v2 | The API gives every house's data. Per-character inventory, known recipes, own-sales calibration and writing back into the game went with them |
| 2026-12-14 | Public site for all rulesets and houses, with no user accounts in v1 | Accounts can be added later |
| 2026-12-14 | US first, with `region` on every record and setting | EU becomes a config change |
| 2026-12-14 | PostgreSQL 17 only, no SQLite | The design needs Postgres features, and two databases would mean two storage layers, two sets of migrations and tests that they agree |
| 2026-12-14 | No Postgres extensions | Any host works. Supabase deprecated TimescaleDB on 17; Neon has only part of it |
| 2026-12-14 | Raw data is strictly separate from derived data | Any analyzer bug is fixed by rerunning over raw |
| 2026-12-14 | Store listing versions, not a row per listing per snapshot | Most listings don't change between polls: about 3 times fewer rows |
| 2026-12-14 | React + Vite + TypeScript, built to static files | Node is only needed at build time |
| 2026-12-14 | Public pages are read-only; a token-protected admin area runs commands | Keeps the public site simple and safe |
