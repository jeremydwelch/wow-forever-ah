# Task briefs

Context for tasks in [TASKS.md](../TASKS.md) that need more than one line. The PR
that finishes a task deletes its brief. Written 2026-12-24 to
2027-01-01: check against the code before you start.

## Cold-start test

- **Why:** trying it is the only way to know the docs work.
- **Do:** start a new session with only "do the next task in TASKS.md". Note what it
  asked, got wrong or read for nothing.
- **Done when:** the docs that caused each problem are fixed. Repeat before Phase 3.

## Item pages by type

Written 2027-01-01, from the owner's requests.

- **Why:** every item gets the same page, so gear shows advice it doesn't need and hides
  what matters.
- **Templates:** picked by the item's class from the API, one component each. They share
  the title, prices and history.

  | Template | Items | What's special |
  |---|---|---|
  | Gear | weapons, armor | no "What should I do with this item?", a short "How do I get it?" |
  | Recipe | patterns, plans, formulas | what it makes, where to get it |
  | Material (the default) | everything else | keeps "What should I do with this item?" |

- **Gear, prices:** `vendor_pays` isn't among the page's prices today, so add it when the section
  goes. If a recipe uses the gear as a reagent, show one "Used in" line.
- **Gear, how to get it:**
  - Crafted: profession, skill, reagents, trainers, and a link to the item that teaches it, with
    what drops that item. Also list recipes with a reagent that isn't for sale, without a total;
    `Site.sources` leaves them out today.
  - Dropped: the mobs, with how often.
  - Not vendors: we only know the 55 reagents they sell.
- **Ranking drops:** by the low end of the 95% Wilson interval of `seen` / `looted`, so more loots
  count for more. Copper Vein (297 of 298) then beats Poor Copper Vein (70 of 70).
  `item_drops.json` keeps 5 sources per item, picked the old way, so
  [make it again](discovery.md#what-drops-an-item-2026-12-31) from EG Link. Under 20 loots, still show counts.
- **Gathering and mobs apart:** keep the best few of each in the file, or one can crowd out the
  other. Do it in the same rebuild as the ranking.
- **Which item teaches a recipe:** join the client's tables
  [as for the skill](discovery.md#recipe-skill-and-cooldowns). Tried 2027-01-01 on build 1.60.1.71619: all 1,680
  recipes that an item teaches get one, and 31 get several, so keep a list. 235 of them have
  drops in `item_drops.json`, but only 35 have a source with 20 loots or more.
- **Recipe pages:** `HowToGet` is only drawn when the item has been listed, and an item missing
  from `catalog.items` is a 404. Check how many teaching items are missing before linking to them.
- **Done when:** each template shows the above, and `docs/design/web.md` describes them.

## Privacy policy

- **Why:** API terms §2(o) require one.
- **Do:** write it once the web app exists, so it matches what the site does. Read
  §2(o) and Blizzard's own privacy policy first. Cover what we collect from visitors
  (IP logs, cookies, analytics), how long we keep it, that we store no character or
  account data, and that auction data comes from Blizzard.
- **Done when:** the site links to it from every page, and the owner has approved it.

## Game data the API doesn't have

Written 2026-12-30.

- **Why:** some facts that rarely change aren't in Blizzard's API. We guess them, keep
  them by hand, or do without.

| Missing | Used for | Where it comes from |
|---|---|---|
| Skill to learn trainer recipes | the [skill filter](discovery.md#recipe-skill-and-cooldowns), which estimates it | EG Link (343 of 630, built); the addon for the rest |
| Where a recipe comes from: trainer, vendor, drop or quest | the item page | EG Link's trainers, vendors, quests and loot ([built](discovery.md#where-recipes-come-from-2026-12-31), for 1,289 of 2,310, with names and zones) |
| What vendors sell, with limited stock | reagent costs ([the list](discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)) | EG Link (built, for the 55 reagents sold all year in unlimited stock); the addon to check it |
| What nodes, chests, containers and fishing give | the item page ([built](discovery.md#what-drops-an-item-2026-12-31)); what a clam or lockbox is worth ([built](discovery.md#what-a-container-gives-2026-12-31), with a worth for 5 containers and no lockbox) | EG Link, which is thin on fishing and containers; the owner's own loot |
| What disenchanting gives | [price bounds](#price-bounds) | the addon, which records each item the owner disenchants (built): [54 groups](discovery.md#game-data-sources-2026-12-31) to fill |
| Deposits | [flips](discovery.md#other) | known, except at Blackwater and for some gear; the owner notes those by hand for now |
| Which mobs drop reagents, cloth, meat and gray items | the item page ([built](discovery.md#what-drops-an-item-2026-12-31), for 3,846 items), farming | EG Link's loot, and the owner's own loot over time; rates stay rough |
| Names of bonuses ("of the Bear"); binding, stack size, item level | item variants; leaving out crafts that can't be sold | the game client's tables |

**EG Link**

- **What it is:** [what players' addons recorded](discovery.md#game-data-sources-2026-12-31),
  in a public repository, one folder per client build.
- **Use:** files made from it at a named commit and compiled in, like
  `internal/catalog/recipe_skills.json`. Take the newest build's value for a fact and add up
  counts across builds. No job: it changes slowly.
- **Credit, which its license requires:** every page that shows its data says "Data from
  Efficient Games (https://efficient.games), licensed under CC BY 4.0", with links, and that
  we changed it. Each file made from it names the commit.

**Addon**

- **What it is:** [Forever Harvest](../addon/README.md), a small tool the owner installs, for
  data that rarely changes. It writes a file on `/reload` or logout, which the owner commits
  to `addon/harvest/`: addons can't send anything. It only sees what the owner's character sees.
- **Built:** it records each vendor and profession trainer whose window opens, and adds up
  what the owner loots, by mob, node, container, disenchanted item or fishing map. `internal/harvest` reads the
  file. A test runs the addon against a stand-in for the game. Nothing uses the file yet.
- **Not in it:** auction prices, which the API has, and the owner's own trades, recipes or
  characters.
- **Limits, accepted:** only the owner's faction. In dungeons the game hides which mob was
  killed. A trainer may not list recipes above the character's profession rank.
- **Functions**, all in the [interface code](https://github.com/Gethe/wow-ui-source/tree/forever)
  of client 1.60.1.71619 but not yet tried in game:
  - trainers: `GetTrainerServiceInfo`, `GetTrainerServiceSkillReq`, `GetTrainerServiceCost`,
    and `C_TooltipInfo.GetTrainerService` for the spell; `SetTrainerServiceTypeFilter` shows
    unavailable and known recipes too
  - vendors: `C_MerchantFrame.GetItemInfo`, `GetMerchantItemID`
  - loot: `GetLootSourceInfo`, which the interface code doesn't call but another Forever
    addon does; `C_Item.GetItemIDByGUID` for a container; `IsFishingLoot`;
    `C_Map.GetPlayerMapPosition` for the spot
  - recipe sources, not used yet: `C_TradeSkillUI.GetRecipeSourceText`
- **Check early:** that the file has rows at all, and whether a trainer shows recipes to a
  character without that profession, or above its rank. For loot: that coins add up
  (we take a coin slot's count to be copper), that a clam counts as `item:<its number>`, and
  what one fishing catch looks like. Skin a mob that was looted first: if the game reports
  the skinning spell only after the loot window, the file has no `|spell:` key for it.
  Disenchant an item: it should appear as `item:<its number>|spell:13262`. That relies on
  the item still being in the bags while its loot is open, as it is for a container.
- **Done when:** the vendor list and trainer skills come from what was recorded.

## Sell odds

- **Why:** no site we found says whether a listing will sell. Items that hardly sell also
  look like the best crafts.
- **How:** [sales a day](design/analyzer.md#sales-a-day). It asks how many units sell at a
  confidence, not what the chance is for a quantity, so visitors don't have to say how many
  they have.
- **Built:** saved for each item (`derived.market_values`) and craft (`derived.craft_profits`), and
  used on the crafting page and in "What should I do with this item?".
- **Then:** run the [backtest](design/analyzer.md#backtest) about 2027-01-20, when it has 14 days to
  learn from before every day it tests. Set the 25% share from it, and publish the hit rate.
- **Relists:** the backtest also shows how many sales may be relists. If it's over about 10%, find
  out how many are real: count how often a sale matches new listings from another hour, which
  is chance. Lower sales a day by the rest. Leaving them all out
  [cost more real sales than it saved](sales-inference.md#known-limits) in a made-up market.
- **Later:** the chance to sell at any price for 2, 8 or 24 hours, as a check on the item page.
- **Risks:** sales within one hour are never seen. 2-hour auctions are seen once or twice.

## Real size

- **Why:** the item page already says what buying N costs; this is the rest of pricing by
  depth. It's the easiest idea to copy.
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
- **Needs:** what each disenchant group gives, from
  [the addon](#game-data-the-api-doesnt-have). Not verified: which conversions exist on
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
