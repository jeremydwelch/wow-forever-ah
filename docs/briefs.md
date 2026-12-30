# Task briefs

Context for tasks in [TASKS.md](../TASKS.md) that need more than one line. The PR
that finishes a task deletes its brief. Written 2026-12-24, and from Crafting profit
down 2026-12-30: check against the code before you start.

## Directory rules

- **Why:** CLAUDE.md loads on every prompt, even rules for areas not being touched.
- **Do:** move those to a `CLAUDE.md` in `internal/store`, `deploy/terraform` and
  later `web`. Keep safety, API terms and workflow at the top. Add what "done"
  means, and when to stop and ask: production, spending, retention, new
  dependencies.
- **Done when:** the top file is shorter and no rule was lost.

## Cold-start test

- **Why:** trying it is the only way to know the docs work.
- **Do:** start a new session with only "do the next task in TASKS.md". Note what it
  asked, got wrong or read for nothing.
- **Done when:** the docs that caused each problem are fixed. Repeat before Phase 3.

## Trim cmd/probe

- **Why:** 1,478 lines, mostly finished with. The findings are in
  `docs/discovery.md`.
- **Do:** delete `discover`, `static` and `watch`, and code only they use. Update the
  README.
- **Keep:** `find` (which house is which ruleset) and `reagents` (checks the vendor
  list after a game update).

## Simplify probe find and reagents

- **Why:** they hold the most complex functions we're keeping:
  `buildReagentsReport` (42), `runFind` (31), `allRecipes` (27).
- **Done when:** fetching, deciding and printing are separate, the deciding is
  tested, and the complexity limit (`.golangci.yml`) covers `cmd/probe`.

## Ruleset names

- **Why:** the site needs ruleset names, but we store only ruleset 2, with no name.
- **Where:** `discover` in `internal/scraper/scraper.go`. Names come from
  `/data/wow/ruleset/{id}`, not the index.
- **Done when:** all four rulesets are stored with name and status.

## Privacy policy

- **Why:** API terms §2(o) require one.
- **Do:** write it once the web app exists, so it matches what the site does. Read
  §2(o) and Blizzard's own privacy policy first. Cover what we collect from visitors
  (IP logs, cookies, analytics), how long we keep it, that we store no character or
  account data, and that auction data comes from Blizzard.
- **Done when:** the site links to it from every page, and the owner has approved it.

## Crafting profit

- **Why:** the owner wants to know what to craft and sell. It comes before flips, which
  wait for the deposit formula.
- **Have:** recipes with reagents and crafted quantity (`catalog`), the vendor list, each
  item's 50 cheapest price steps (`derived.item_now`), worth and units sold in 14 days
  (`derived.market_values`).
- **Cost (built, `analysis.BuyReagents`):** for each reagent, the units listed below its
  vendor price (vendor list only), up the price steps, then the rest from the vendor. So
  each further craft can cost a little more. Too few for sale means no cost, not a guess.
- **Sale price:** the lower of worth and the lowest listing now. Without worth, the lowest
  listing, labelled as an asking price. Then take off the cut: 5%, or 15% at Blackwater.
  The deposit is left out until its formula is known, and the page says so.
- **Rank** by profit a day: the profit on the crafts the market buys in a day, at that
  cost. One crafter's share of those sales is a setting. Nothing is measured yet, so it
  starts at 25%, Booty Bay Broker's guess; [sell odds](#sell-odds) replace it.
- **Show** for each recipe: profit for one craft, how many crafts stay profitable, each
  reagent's cost and whether to buy it at auction or a vendor, how many the product sells
  a day, and "rough guess" where worth has under 5 sales.
- **Not known:** cooldowns and the skill a recipe needs aren't in `catalog`; check what
  the API has. A product with random bonus stats has no single worth. 30 recipes have a
  reagent left out ([why](decisions.md)), so their cost is too low.
- **Left out:** crafting a reagent instead of buying it, and which recipes a character
  knows. The site only remembers the visitor's professions, in the browser.
- **Done when:** the crafting page for the owner's professions on house 114 matches a
  hand count for three recipes, one of them with a vendor reagent.

## Facts to record

- **Why:** raw data is deleted after 29 days, and none of these can be worked out from
  the daily rows we keep. [Sell odds](#sell-odds), [real size](#real-size) and
  [market timing](#market-timing) need them.
- **Where:** new columns on `derived.item_days`, filled in the day pass. Each PR raises
  `analysis.Version`; the days raw still has are then reprocessed.
- **First:** measure what each adds to a row, with made-up rows as the
  [data model](design/data-model.md#derived-layer-rebuildable) did. `item_days` is already
  at least 14 GB a year. Drop or coarsen a fact that costs too much.

| Fact, per item and day | For |
|---|---|
| Units within 2%, 5%, 25%, 50% and 100% of the lowest price (10% exists), the number of price steps, the units at the largest step | Depth over time, large blocks at one price |
| The 25th and 75th percentile of the day's hourly lows | How much a price moves within a day |
| Units newly listed below the previous hour's lowest price, and in how many hours | How fast undercutters arrive |
| Lowest price and units sold in each 6-hour block of the local day | Time-of-day patterns past 29 days; gear's only view inside a day |
| Units that left, split by outcome, by price above the lowest when first seen (none, up to 5%, 10%, 25%, more), by age (1, 2–4, 5–8, 9–24 hours) and by duration (2, 8, 24 hours) | Sell odds |
| Units counted as sold where the same item and quantity was listed again in the same hour, at the same price or lower | Changing the relist rule later, without raw |
| Each day's worth, as the site showed it | A backtest that can't use hindsight |

- **Not here:** sudden changes (a market bought out, a large block, out of stock) are
  saved with [market timing](#market-timing). Until then they're lost after 29 days with
  the hourly rows.
- **Done when:** all are stored for every day raw still has, and the data model lists
  them with their measured size.

## Depth pricing

- **Why:** the lowest price is true for one unit. What matters is the price at the amount
  you trade. Booty Bay Broker uses the lowest price only.
- **Calculator:** pure functions in `web/src/lib` over the price steps the item page
  already loads. Cost of buying N, the lowest price left afterwards, and the units priced
  below a price you'd list at.
- **Sold a day:** a range over the last 7 finished days, divided by the days that have
  data. Low is `sold_units`; high adds `unknown_units`.
- **Days of supply:** units listed ÷ sold a day, beside the units newly listed a day. A
  market refilled as fast as it sells isn't running out. Hidden when the low end is 0.
- **Done when:** both are on the item page, and the calculator has tests for buying more
  than is listed.

## Sell odds

- **Why:** no site we found says whether a listing at a given price will sell. Booty Bay
  Broker shows one sell-through number per item. This is the clearest gap.
- **Needs:** how listings ended, by price ([facts](#facts-to-record)), for some weeks.
- **Do:** for each price band, the share of listings still unsold after each hour. A
  listing that expired or was cancelled counts as "stopped watching", not "never sells"
  (the Kaplan-Meier method, used for stock limit orders). Items with few sales are
  pooled by class and price, and the page says so.
- **Commodities:** hours to sell ≈ units below my price ÷ (units sold an hour − units
  newly listed below me an hour). Below zero, undercutters arrive faster than buyers.
- **Then:** expected profit = chance to sell × price after the cut − cost at depth −
  deposit × times listed. It ranks flips and replaces the 25% share in crafting.
- **Risks:** a cancel-and-repost looks like a sale near the lowest price. Sales within
  one hour are never seen. 2-hour auctions are seen once or twice.
- **Done when:** fitted on three weeks, it predicts the fourth, and the site shows
  predicted against real ("we said 70%, it was 66%"). Commodities are scored only on
  listings that shrank, which don't depend on our other sale rules.

## Real size

- **Why:** the rest of [depth pricing](#depth-pricing). It's the easiest idea to copy.
- **Do:** "buy everything under X": what it costs and the new lowest price. Flag one
  price step that holds most of the units. Size deals and crafts by a share of daily
  sales that shrinks as sellers crowd the lowest price.
- **Limits:** prices are up to an hour old, and gear can't be bought in part.

## Price bounds

- **Why:** a deal with a second way out is safer than betting a price returns to normal.
- **Do:** floor = the best of vendor sell price, disenchant value and the crafted
  product after the cut. Ceiling = the lower of vendor buy price and craft cost at depth.
  List items outside their bounds; the vendor page is the first case. Save each recipe's
  margin per day and compare it with its own history. Compare Alliance, Horde and
  Blackwater prices.
- **Needs:** a hand-kept disenchant table. Not verified: which conversions exist on
  Forever.
- **Risk:** a margin on paper where the product sells once a week.

## Market timing

- **Why:** when to buy and sell. Booty Bay Broker has "best times to buy and sell", so
  this matches them and adds how reliable each pattern is.
- **Do:** weekday and 6-hour patterns, shown only if larger than the cut and seen in 3 of
  4 weeks. How many days a dip takes to halve, pooled by item group. Save sudden changes
  as they happen: bought out, a large block, out of stock, dumped.
- **Needs:** the 6-hour blocks ([facts](#facts-to-record)) and 8 weeks of history. With
  thousands of items, some patterns appear by chance.

## Catching up

Booty Bay Broker's methodology, read 2026-12-30 through search summaries: their site
blocks automated readers, so details may be off.

- **Relists:** they leave out units listed again within the hour at the same price or
  lower. Ours count as sales ([limits](sales-inference.md#known-limits)). Measure with
  the relist [fact](#facts-to-record), then change the rule.
- **Confidence:** they show high, medium or low with the reason (few sales, few listings,
  old data), and a filter. We show "rough guess" under 5 sales.
- **Trend:** they show the change over 24 hours, 7 and 30 days, and where today's price
  ranks among 90 daily closes.
- **Asking price beside worth:** our worth leans low, because only the cheapest listing
  is ever counted as sold. Theirs is an average of the cheap listings. Show both; a wide
  gap is a signal.
- **A public page on how our numbers are made.**
- **Checking ourselves:** a backtest scored on our own guessed sales only shows the rules
  agree with themselves. Independent checks are commodity listings that shrank, and the
  owner's own trades, which the owner hasn't decided to log.
