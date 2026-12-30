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

- **Why:** the owner wants to know what to craft and sell. It comes before flips.
- **Have:** recipes with reagents and crafted quantity (`catalog`), the vendor list, each
  item's 50 cheapest price steps (`derived.item_now`), worth and units sold in 14 days
  (`derived.market_values`).
- **Cost (built, `analysis.BuyReagents`):** for each reagent, the units listed below its
  vendor price (vendor list only), up the price steps, then the rest from the vendor. So
  each further craft can cost a little more. Too few for sale means no cost, not a guess.
- **Sale price (built, `analysis.ProfitOf`):** the lower of worth and the lowest listing
  now. Without worth, the lowest listing, labelled as an asking price. Then take off the
  cut: 5%, or 15% at Blackwater. The deposit is left out, because a sale gives it back, and
  the page says so.
- **Rank** by profit a day (built, same function): the profit on the crafts the market
  buys in a day, at that cost, leaving out crafts that would lose money. One crafter's
  share of those sales is a setting. A cooldown caps the crafts, for one character. Nothing is measured yet, so it starts at 25%, Booty
  Bay Broker's guess; [sell odds](#sell-odds) replace it.
- **Saved (built, `derived.craft_profits`):** all of the above, for each house, each run.
  Nine recipes make a random number, such as 1 to 5 bombs; they count as the average,
  rounded down.
- **Show (built, the crafting page)** for each recipe: profit for one craft, how many crafts stay profitable, each
  reagent's cost and whether to buy it at auction or a vendor, how many the product sells
  a day, and "rough guess" where worth has under 5 sales.
- **Skill (built):** a "My skill" filter. The skill is exact for the 1,680 recipes an
  item teaches; the other 630 are estimates ([how good](discovery.md#recipe-skill-and-cooldowns)).
  Still to do: replace those with what trainers ask (`internal/catalog/recipe_skills.json`).
- **Not known:** a product with random bonus stats has no single worth. 30 recipes have a
  reagent left out ([why](decisions.md)), so their cost is too low.
- **Left out:** crafting a reagent instead of buying it, and which recipes a character
  knows. Visitors pick one profession at a time; remembering theirs, in the browser, comes later.
- **Done when:** the crafting page for the owner's professions on house 114 matches a
  hand count for three recipes, one of them with a vendor reagent.

## Crafting page is empty

- **Seen:** 2026-12-30, about 15:15 UTC, on every profession.
- **Means:** the API sent no crafts, so `derived.craft_profits` has no usable rows for the
  house.
- **Likely cause:** no analyzer run had saved profits yet. The code that saves them
  (#105) was released at 14:40 UTC, after that hour's run started at 14:20.
- **Check first:** the page after the 15:20 UTC run, and `profits` in the analyzer's
  `run finished` log. If `profits` is 0, look at `craftProfits` in
  `internal/analyzer/crafts.go`. If it isn't, look at `Crafts` in
  `internal/store/sitecrafts.go`, which drops recipes with a reagent it can't price.
- **Fix either way:** the page says the same thing when profits were never worked out and
  when no recipe has one. Tell them apart.
- **Done when:** the owner's professions on house 114 list recipes, and the two cases have
  different messages.

## What to do with an item

- **Why:** the owner wants each item page to say what to do with the item: sell it to a
  vendor, sell it at auction, or craft it into something else.
- **Show:** a "What should I do with this item?" section on the item page. It recommends the
  option with the most profit and lists all of them, most profit first.
- **Compare per unit of the item.** A Linen Bag uses 3 bolts, so 6 Linen Cloth: divide its
  profit by 6. The item itself counts as free in every option.
- **Vendor:** `sell_price`. It's 0 for about 1 item in 18, which vendors don't buy.
  Otherwise there is always at least this option.
- **Auction:** the sale price after the cut, by the rules in
  [crafting profit](#crafting-profit). None if the item has no price.
- **No sales in 14 days:** the price is only what sellers ask. List the option greyed out,
  below all the others, and never recommend it. The same goes for a chain that ends in such a
  sale; when picking a product's best option, use one with real sales or the vendor first.
- **Craft:** the best option for the product (vendor, auction or a further craft), times the
  units made, less the other reagents. Show the whole chain: Linen Cloth → Bolt of Linen
  Cloth → Linen Bag, with each step's profession.
- **Other reagents:** bought the cheapest way, from a vendor or at auction
  (`analysis.Reagent.Buy`). Too few for sale and not ticked means no option, not a guess.
- **"I have this":** a list of ticks at the top of the section, one for each reagent vendors
  don't sell. A ticked reagent costs 0 in every option, and the order and recommendation
  update.
- **Where the sums go (built, `analysis.Market.Options` and the
  [`options` endpoint](design/api.md)):** in Go, with the ticked items sent in the request. One option for each recipe that uses the item, with the best use of
  what it makes. Each step's reagents are priced for one craft. Then the site and the crafting page share one set of rules.
- **Size** (local catalog, 2026-12-30): half of the 582 reagents lead to 5 recipes or fewer,
  but some products are 8 steps away. Linen Cloth is used in 14 recipes and leads to 101, with 49
  other reagents to tick. Light Leather leads to 779, with 257. So show the best options
  first with the rest behind "show more", and give the tick list a filter box.
- **Loops:** transmutes go in circles (Essence of Water → Air → Fire → Earth → Water), and one
  recipe turns a Goblin Mortar into a Goblin Mortar. An item can't appear twice in a chain.
- **Later:** a confidence rating on everything sold at auction ([catching up](#catching-up)).
- **Known limits:** the deposit, lost if nothing sells, is left out until
  there are [sell odds](#sell-odds). A ticked reagent
  counts as free even if selling it would earn more. The most profit may be on something that
  rarely sells, so show units sold a day. That doesn't change the order until there's a
  confidence rating. Recipes [missing a reagent](decisions.md) look too
  cheap.
- **Beside it (built):** "How do I get it?" compares buying the item with making it. This
  section is the only list of the recipes that use it.
- **Overlaps:** the floor in
  [price bounds](#price-bounds), which needs the same number. Disenchanting gear is a fourth
  option once price bounds has its table.
- **Done when:** on house 114, Linen Cloth's options match a hand count for the vendor, the
  auction house, the bolt and the bag; ticking a reagent changes the order as expected; and
  tests cover a loop, a chain and a missing reagent.

## Game data the API doesn't have

Written 2026-12-30.

- **Why:** some facts that rarely change aren't in Blizzard's API. We guess them, keep
  them by hand, or do without.

| Missing | Used for | Where it might be |
|---|---|---|
| Exact deposit formula ([approximate one](discovery.md#other)) | flips | addon; [by hand](../OWNER_TASKS.md#in-game) for a first look |
| Skill to learn trainer recipes | the [skill filter](discovery.md#recipe-skill-and-cooldowns), which estimates it | addon, community |
| What vendors sell | reagent costs ([hand-kept list](discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)) | addon, community |
| Drop rates and where things drop | not planned yet | [community](discovery.md#possible-drop-rate-sources-not-evaluated-2026-12-24) |
| What disenchanting gives | [price bounds](#price-bounds) | community |
| Names of bonuses ("of the Bear") | item variants | game client |

**Discovery (first)**

- **Do:** for each row, look in the game client's tables, then in community sources:
  [forever-db](https://www.curseforge.com/projects/1807282),
  [Forever Drop Tables](https://github.com/valcheffnet/DropTables) and, for trainers,
  [EG Link](https://github.com/JIVESCORP/eg-link-output-wowf), which the owner doesn't want
  to use for now. Record the license and what credit it needs, whether the values are
  Forever's or Classic's, how much it covers, and how often it's right against something
  we already know.
- **Watch for:** Classic values. An old Classic server database had the right skill for only
  46% of the trainer recipes we compared.
- **Done when:** `docs/discovery.md` says which source to use for each row, and the addon
  tasks it makes pointless are deleted.

**Addon (after the discovery)**

- **What it is:** a small tool the owner installs, for data that rarely changes. It writes
  a file on `/reload` or logout, which the owner hands over: addons can't send anything.
  It only sees what the owner's character sees.
- **Not in it:** auction prices, which the API has, and the owner's own trades, recipes or
  characters.
- **Functions**, all in the interface code of client 1.60.1.71619 but not yet tried in game:
  - deposit: `C_AuctionHouse.CalculateItemDeposit` and `CalculateCommodityDeposit`
  - trainers: `GetTrainerServiceInfo`, `GetTrainerServiceSkillReq`, `GetTrainerServiceCost`;
    set `SetTrainerServiceTypeFilter` to show unavailable recipes too
  - vendors: `C_MerchantFrame.GetItemInfo`, `GetMerchantItemLink`
  - recipe sources: `C_TradeSkillUI.GetRecipeSourceText`
- **Check early:** whether a trainer shows recipes to a character without that profession.
- **Done when:** the deposit formula matches every recorded deposit, and the vendor list
  and trainer skills come from what was recorded.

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
- **Needs:** how listings ended, by price ([data model](design/data-model.md#derived-layer-rebuildable)), for some weeks.
- **Do:** for each price band, the share of listings still unsold after each hour. A
  listing that expired or was cancelled counts as "stopped watching", not "never sells"
  (the Kaplan-Meier method, used for stock limit orders). Items with few sales are
  pooled by class and price, and the page says so.
- **Commodities:** hours to sell ≈ units below my price ÷ (units sold an hour − units
  newly listed below me an hour). Below zero, undercutters arrive faster than buyers.
- **Then:** expected profit = chance to sell × price after the cut − cost at depth −
  deposit (`analysis.Deposit`) × times it doesn't sell. It ranks flips and replaces the 25% share in crafting.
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
  as they happen: bought out, a large block, out of stock, dumped. Until then
  they're lost after 29 days, with the hourly rows.
- **Needs:** the 6-hour blocks ([data model](design/data-model.md#derived-layer-rebuildable)) and 8 weeks of history. With
  thousands of items, some patterns appear by chance.

## Catching up

Booty Bay Broker's methodology, read 2026-12-30 through search summaries: their site
blocks automated readers, so details may be off.

- **Relists:** they leave out units listed again within the hour at the same price or
  lower. Ours count as sales ([limits](sales-inference.md#known-limits)). Measure with
  `relisted_units` in the [data model](design/data-model.md#derived-layer-rebuildable), then change the rule.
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
