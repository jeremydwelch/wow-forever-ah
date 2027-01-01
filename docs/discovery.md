# API findings

How Blizzard's Game Data API behaves for Forever, measured with `cmd/probe`.
Its `discover`, `static` and `watch` commands have done their job and are deleted.
Reports land in `data/probe/` (git-ignored); copy the useful bits here.

## Calling the API

Source: community post (r/wowaddons, "How to access the WoW: Forever Auction House API", Nov 5 2026), unofficial, then confirmed by the runs below.

- **Auth:** OAuth client credentials. Create a free API client at develop.battle.net; get tokens from `https://oauth.battle.net/token` (~24h lifetime).
- **Request:** `https://us.api.blizzard.com`, `?namespace=dynamic-forever-us`, headers `Authorization: Bearer <token>` and `Accept-Encoding: gzip`. Prices are in copper.
- **Routes:**
  - `/data/wow/ruleset/index`, `/data/wow/ruleset/{id}`
  - `/data/wow/ruleset/{rulesetId}/auctions/index`: lists house IDs. **Keep the `/index` suffix**, and don't hard-code or guess house IDs
  - `/data/wow/ruleset/{rulesetId}/auctions/{houseId}`: regular listings
  - `/data/wow/ruleset/{rulesetId}/auctions/{houseId}/commodities`: commodity listings
- **Prices are asking prices, not sales.** A missing field doesn't mean zero.
- **Cost of a poll:** 15 houses × 2 endpoints is few requests; the ~14 MB gzipped per cycle is what counts. Filling the item catalog is the only job with many requests, so it's throttled.

## Auction data (`probe discover`, 2026-12-14 23:34 UTC, US)

**Houses are region-wide; the ruleset in the URL doesn't matter.** All four rulesets (1, 2, 3, 15) list the same 15 house IDs, and each house returns the same data whichever ruleset it's fetched through. Most responses were byte-identical; the rest differed by 1–2 listings, which is just data changing between requests a few seconds apart. → Fetch each house **once** (through ruleset 2) and key everything by `house_id`.

**Each group of three houses is most likely one ruleset's auction houses.** WoW Forever has no realms, only rulesets, and there are 4 live rulesets and 4 non-empty groups. The API doesn't say which group belongs to which ruleset (every ruleset's index lists all 15 houses), so the mapping has to be confirmed in game with `probe find`. **Group B (111/114/117) is Normal (confirmed in game, see "My house").** From the owner (2026-12-29): A is PvP, C is Roleplay, D is Roleplay PvP and E is Hardcore.

- **Rulesets:** the index has IDs only; `/data/wow/ruleset/{id}` has the names: **1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP**, all status UP. The detail doc links to that ruleset's auctions but doesn't list its houses either.
- **Houses** (groups probably = rulesets, see above; names are only "Alliance / Horde / Blackwater Auction House"):

  | Group (label used in these notes only; the API has no grouping) | Alliance | Horde | Blackwater | Size (regular + commodities listings, per faction house) |
  |---|---|---|---|---|
  | A | 110 | 113 | 116 | ~250–270k (Blackwater ~35k) |
  | B | 111 | 114 | 117 | ~265–280k (Blackwater ~44k) |
  | C | 119 | 120 | 121 | ~53–72k (Blackwater ~2.5k) |
  | D | 123 | 124 | 125 | ~67–70k (Blackwater ~3k) |
  | E | 112 | 115 | 118 | **empty** (HTTP 200, no `auctions` key) |

- **Scale (one full snapshot of all houses): ~1.41M listings, 14 MB gzipped, 129 MB raw.** A busy house is ~16 MB raw / ~1.7 MB gzipped for regular listings alone. That's 3–4× bigger than the launch-day post suggested. Streaming JSON decoding in the scraper is required, and per-snapshot raw rows would be far too big, which confirms the listing-versions design.
- **Listing fields:**
  - regular: `id`, `item{id, bonus_lists?}`, `quantity`, `buyout`, `time_left`, and `bid` (~1% of listings). **About 140 listings have no `buyout` (bid-only)**; exclude them from pricing.
  - commodities: `id`, `item{id}`, `quantity`, `unit_price`, `time_left`. Never any `bonus_lists`.
  - **`bonus_lists` on ~1/3 of regular listings**, usually a single ID (e.g. `[12734]`, likely random "of the X" suffixes), so `variant_key` matters for gear.
  - **The `item` object has two more fields Phase 0 missed** (the probe only counted top-level fields). Found 2026-12-17 by `blizzard.DecodeAuctions` on house 114, regular listings (150,136): `item.context` on 44,547 (30%) and `item.modifiers` on 32,489 (22%), e.g. `{"id":16723,"context":1,"modifiers":[{"type":28,"value":5251}]}`. Commodities have neither. Their meaning on Forever is unknown. Until they're understood, the scraper keeps the whole item object in `raw.listing_versions.extra`, so nothing is lost. **VERIFY** whether they change the item's identity (then they belong in `variant_key`).
  - Forever-specific item IDs exist alongside classic ones (e.g. 262890 Sealed Artisan's Writ, 264159).
  - `time_left` mix is similar everywhere: ~60% LONG, ~20% VERY_LONG, ~17% MEDIUM, ~5% SHORT.
- **Headers:** `Cache-Control: public, max-age=86400` (even on dynamic data, so stale CDN copies are possible; `watch` counts them, and one must never rewind stored state), plus trace IDs. **No rate-limit headers**, so go by Blizzard's documented limits (36,000 req/hour, 100 req/s).
- **Timing:** `Last-Modified` differs per house (23:29:38–23:30:02), about 4 minutes before the fetch. Requests take 50–650 ms.

## Update cadence (`probe watch`, ~24h)
- **Run:** `probe watch -rulesets 2` (one ruleset is enough; see above), 2026-12-16 21:54 UTC → 2026-12-17 21:54 UTC: 30 endpoints (15 houses × regular + commodities), polled every 5 min, 289 rounds. Output: `data/probe/watch-20261216T215444Z.{log,jsonl}`. An earlier run (`watch-20261216T042253Z`) stopped after ~45 min when the machine crashed (not caused by the probe). It saw one update, also exactly hourly.
- **Every house updates exactly hourly.** Every endpoint changed 24 times in 24h. Gap between `Last-Modified` changes: median 1h0m0s, min 59m49s, max 1h0m6s, on every endpoint.
- **All houses update together**, within ~30 s of each other: every `Last-Modified` in the run fell between :32:12 and :32:40 past the hour. Regular and commodities for a house update together. The minute isn't fixed for good, though: the 2026-12-14 `discover` run saw :29:38–:30:02. On 2026-12-23 it was :15:45–:16:00. On 2026-12-30 it was :15:19–:15:35.
- **Updates are visible within ~2.5 min.** Each change was first seen on the next 5-min poll, never later.
- **Conditional requests work.** 7,920 × 304 Not Modified, 750 × 200 (30 initial fetches + 720 real changes). There were 0 "200 unchanged" responses, 0 stale CDN copies (despite `max-age=86400`) and 0 errors.
- **What the scraper does with this:** one fetch per house per hour, started about 5 minutes after the update. When the minute drifts, [move the start](design/scraper.md#moving-the-start-time).

## Static data (`probe static`, 2026-12-14)
- **`static-forever-us` exists and has everything crafting needs.** → **Crafting is in scope.**
- **Items** `/data/wow/item/{id}`: name, quality, item class, `sell_price` (vendor sell), `purchase_price`. Works for Forever-only items too (262890), which 404 in every other namespace.
  - **But many listed items are missing from it.** In a sample of 150 item IDs from house 114's regular listings (5,952 distinct items), **76 returned 404** in `static-forever-us`. 68 of those (mostly classic gear, e.g. 10256 Adventurer's Bracers) resolve in `static-classic1x-us`; 8 Forever-era IDs (283462–287028) resolve nowhere. Commodities are nearly complete: 1 of 150 missing (217716, nowhere).
  - **What a vendor pays is `preview_item.sell_price.value`, not `sell_price`** (2026-12-30).
    Centaur Hoofwarmers say 71s 10c in `sell_price` and 40s 82c in the preview, and the game
    pays 40s 82c. They differ on 77 of 700 pieces of gear, all with IDs over 200000.
  - **No price in the preview means vendors don't buy it**, whatever `sell_price` says: Blinding
    Powder, most enchanting materials and Craftsman's Writs. The owner checked Blinding Powder
    and Strange Dust in game. On 350 items it always
    agreed with bit 0x1000 of `ItemSparse.Flags_1` in the game client.
  - In our database, `catalog.items.vendor_pays` has the right one.
  - `purchase_price` = what a vendor would charge, *if* a vendor sells it (Coarse Thread: 10c / 2c).
  - Caveat: `purchase_price` is set on every item, including ones no vendor sells (Linen Cloth: 55c, Shadow Silk: 40s). **It doesn't mean "buyable from a vendor"**, so it can't be used as a reagent source by itself (see the vendor item list below).
  - `purchase_price` is for a stack of `purchase_quantity`: vials, spices and drinks sell in 5s, Razor Arrow in 200s. **Unit vendor price = `purchase_price / purchase_quantity`** (Leaded Vial: 2s / 5 = 40c, matching Classic).
- **Icons** `/data/wow/media/item/{id}`: `https://render.worldofwarcraft.com/forever-us/icons/56/<id>.jpg`.
- **Item classes:** 13 (classic set).
- **Professions** `/data/wow/profession/index`: Tailoring, Cooking, Leatherworking, Skinning, Enchanting, Mining, Blacksmithing, Engineering, Fishing, Alchemy, Herbalism, First Aid, plus **"Test Profession [DNT]" (filter it out)**.
- **Skill tiers → recipes:** e.g. First Aid has 1 tier (skill 1–75) with 4 categories and 32 recipes. A recipe has `reagents[{reagent{id,name}, quantity}]`, `crafted_item{id,name}` and `crafted_quantity{value}`. **`crafted_quantity.value` is a decimal on the wire (`1.0`)**, so decode it as a float (found 2026-12-17 by the catalog service's live smoke test; First Aid + Alchemy = 228 recipes, 18 make more than one item, none a range).
- **The static namespace is versioned by build:** links point at `static-1.60.1_70399-forever-us`. The catalog must record this build string and refresh everything when it changes (a new patch).
- Other namespaces: `static-classic1x-us` / `static-classic-us` have the classic items but no professions and no Forever-only items. `static-us` is retail (wrong recipes). **Use `static-forever-us` first and fall back to `static-classic1x-us` for items it doesn't have.** Recipes and professions come only from `static-forever-us`. Items found nowhere get a placeholder name ("Item #287028") but are still priced.

## My house (`probe find -item <id>`)
- Run e.g. `go run ./cmd/probe find -item 2589 -rulesets 2` (Linen Cloth) or pick something rarer you can see in-game, then compare cheapest prices and quantities.
- Ruleset / faction: **Normal (ruleset 2), Horde**
- House ID: **114**, so group B (111 Alliance / 114 Horde / 117 Blackwater) is Normal.
- How it was confirmed (2026-12-15 ~04:35 UTC): in game, Adventurer's Bracers of Agility had 4 listings, three at 2g 45s and one at 3g 73s 63c. Scanning all 12 non-empty houses for that exact price pattern matched only house 114 (item 10256, bonus list 12728 = "of Agility").

## Vendor-sold reagents (`probe reagents`, 2026-12-15)
- The API can't tell which items vendors sell: every item has a `purchase_price`. So there's a list, `internal/catalog/vendor_items.json` (compiled in). `probe reagents -vendor-items <file>` checks a replacement file; the analyzer will take one from `VENDOR_ITEMS_FILE` (planned, not built yet).
- **Where it comes from (2026-12-31):** [EG Link](#game-data-sources-2026-12-31)'s vendors. The recipes that make an item use 580 reagents, and a vendor sells 58 of them for money in unlimited stock: those are the list, without the three sold only during Winter Veil (Holiday Spices 17194, Holiday Spirits 17196 and Snowball 17202). To make it again: in `data/wowf/*/vendors.json` take each vendor's newest entry for an item, leave out entries that are `limited` or cost items, and keep our recipes' reagents (`SpellReagents` for each recipe's spell). The file names the commit; the site's footer has the credit.
- **Checks:** for all 58, what EG Link's players paid at full price equals the client's `ItemSparse.BuyPrice` for `VendorStackCount`. And it has none of the five the owner found unsold in game on 2026-12-15: Cerulean Dye 249409 (130 recipes), Magenta Dye 249430 (64), Viridian Dye 249431 (15), Sandpaper 249432 (27) and Sulfuric Acid 249410 (45).
- **Against the list of Classic's vendor reagents we had (53):** 49 are on it. Added: Coal 3857, Simple Flour 10284, Demonic Figurine 16583, Thick Logs 272941, Elemental Flux 18567 and Mote of Magic 247786. Dropped: Flask of Oil 814 and Light Feather 17056, at none of its 665 vendors, and Holiday Spices and Holiday Spirits.
- **Coal and Simple Flour** are sold, though the owner's check of 2026-12-15 found neither. The [first harvest](#first-harvest-2027-01-01) has Coal at Felika (5s) and Simple Flour at Xen'to (2s), both in Orgrimmar, in unlimited stock. EG Link has them at 48 and 20 vendors.
- **Left out, sold only in limited stock (27):** six raw fish, seven herbs, eight engineering parts, Strange Dust, Lesser Magic Essence, three potions and Scroll of Protection. A craft can't count on them.
- **One side only:** Thunder Ale and Rhapsody Malt were seen only at Alliance vendors, so Horde houses don't count them as sold; Blackwater does, since both sides trade there. Each has a `faction` in the file.
- **Known limits:** the three Winter Veil reagents are priced from the AH even during the event, which makes their crafts look dearer then. A reagent no EG Link player has seen at a vendor is priced from the AH.

## Recipe skill and cooldowns
Checked 2026-12-30, on every recipe.
- **A recipe in the API has neither.** Of the 2,312 that make an item, only three descriptions mention a cooldown.
- **The game client's tables** ([wago.tools](https://wago.tools/llms.txt) exports them as CSV; product `wowf`) cover every recipe: `SkillLineAbility.ID` is the API's recipe ID, and `Spell` is what it crafts with. For cooldowns, look the spell up in `SpellCooldowns`: `RecoveryTime` is the recipe's own, `CategoryRecoveryTime` is shared by its `SpellCategories.Category`.
- **Skill, from the item that teaches the recipe:** 1,680 of 2,312 recipes, in `internal/catalog/recipe_skills.json`. To make the file again, for each recipe's spell:
  1. In `ItemEffect`, find rows with that `SpellID` and `TriggerType` 6, or whose spell teaches it (`SpellEffect` with `Effect` 36 and that `EffectTriggerSpell`).
  2. `ItemXItemEffect` gives their items. Keep those with `Item.ClassID` 9 (recipes).
  3. `ItemSparse.RequiredSkillRank` is the skill, if `RequiredSkill` is the profession or its skill tier (First Aid's books). Take the lowest: 4 recipes have items that differ.
- **The items themselves** are in `internal/catalog/recipe_items.json`, from steps 1 and 2: 1,686 items for 1,679 recipes. 27 leftovers are left out: 24 with no name in `ItemSparse`, and 3 marked OLD, UNUSED or Deprecated.
- **Checks:** all 737 items we have from both the client and the API (`preview_item.requirements.skill`) agree. 133 recipes are only taught by items 200000 to 239999, which look like Season of Discovery leftovers, so they may not be in the game.
- **Skill, from trainers:** not in the API or any client table we found (`MinSkillLineRank` is nearly always 1). [EG Link](#game-data-sources-2026-12-31) has it for 372 recipes, 343 of them taught by no item, in `internal/catalog/trainer_skills.json`. To make the file again: in `data/wowf/*/trainers.json`, take the trainers with `trainerType` 2 and each service's `skillRank`, the newest client build's for each spell, and turn the spell into a recipe with `SkillLineAbility`. The file names the commit it came from; the site's footer has the credit its license requires.
- **Taught by both:** 29 recipes, and for 8 the trainer asks a different skill than the item. We show the lower.
- **The rest, 287, are estimates:** where the recipe turns yellow (`TrivialSkillLineRankLow`) minus 20, the median gap. Against EG Link's 343 that is exact for 19%, within 5 for 47%, within 10 for 63% and up to 45 off. Most of the 287 are high: half turn yellow at 300 or more. Our addon is to record their trainers (`GetTrainerServiceSkillReq`). Two recipes have neither.
- **Cooldowns:** 15 recipes, listed in `internal/catalog/cooldowns.json`. Arcanite and Legionite 47 hours, the essences 23, Mooncloth 95; Truesilver and Iron to Gold are one hour in Forever.

## Where recipes come from (2026-12-31)
- **The file:** `internal/catalog/recipe_sources.json` lists the ways to learn each recipe, for 1,289 of the 2,310 that make an item, and who or what to go to. A recipe that's missing is not known, which isn't the same as found nowhere.
- **How it's made**, from [EG Link](#game-data-sources-2026-12-31) and the client's tables. For each recipe's spell and the items that teach it ([found as for the skill](#recipe-skill-and-cooldowns)):
  - `profession` (31): `SkillLineAbility.AcquireMethod` is 1, so it's known as soon as the profession is learned.
  - `trainer` (372): a profession trainer lists the spell. Three trainers are from [our own addon](#first-harvest-2027-01-01).
  - `vendor` (591): a vendor sells a teaching item. `limited` (3) if every vendor has it in limited stock.
  - `quest` (115): a quest's reward or choice is a teaching item, or its reward spell teaches the recipe.
  - `drop` (236): a teaching item was looted from a corpse, a chest or a container, or a dungeon boss's went to a roll.
- **Many recipes aren't sold for money.** For 350 of the 591, every vendor asks for something else, kept as `cost`: Merchant's Favor, a currency (264), Malleable Essence of Nature (72), Carved Centaur Totem (10), Deadwood Tribal Beads (3) or Darkmoon Prize Ticket (1).
- **Faction** is set only when EG Link knows the side of every vendor seen selling the item and it's the same: Horde 154, Alliance 61. It means "seen there". The other side's vendor may just not be recorded: EG Link knows the side of 501 of its 665 vendors.
- **Places:** each trainer, vendor, quest and drop source lists who or what to go to, 755 in all, with a zone and a side where known.
  - **Names** are English: NPCs from EG Link's `creature_details.enUS`, bosses from the client's `DungeonEncounter`. Its other datasets keep the name in the uploader's language.
  - **Zone** is the map most of its recorded positions are on, named by the client's `UiMap`, or `Map` for a dungeon. Every trainer and vendor has one.
  - **Mobs and bosses:** all 82 bosses have a dungeon. A mob's zone comes from where it was looted or fought; 519 of the 523 NPCs have one. A container, such as a lockbox, has none.
  - **Quests:** the zone is where the NPC who gives the quest stands, or else who takes it, or else the quest's own zone. 93 of the 139 have one; most of the rest are Camping and profession quests.
  - **Side** is the NPC's, or the quest giver's. We know it for 255 of the 523 NPCs and 42 of the 139 quests. The site leaves out the other side's places, so one with no side shows for both.
- **Not in it:** coordinates, and drops that only Forever Drop Tables has. How often a recipe drops is [with the item](#what-drops-an-item-2026-12-31).

## What drops an item (2026-12-31)
- **The file:** `internal/catalog/item_drops.json` lists what 3,846 items were looted from, made from [EG Link](#game-data-sources-2026-12-31)'s `loot` dataset. An item that's missing is not known.
- **Sources:** a mob's corpse, a mob skinned, mined or pick-pocketed, a node or chest, a container such as a clam, fishing in a zone, and a dungeon boss's rolls. 2,610 places: 2,127 NPCs, 227 bosses, 163 nodes and chests, 75 containers, 18 fishing zones. 2,487 have a zone: the map most positions are on, where it was looted or fought, or the dungeon for one inside an instance.
- **How often** is `seen` / `looted`: the loots that had the item, of all the loots recorded from that source, with or without the item. Counts are added up across client builds, solo and group loots, skill ranks, and places with the same name and zone, such as a node with several IDs.
  - It's per loot, not per kill: a corpse with nothing on it isn't counted, so it reads high for mobs that are often empty.
  - In a group, an item that went to a roll isn't in the loot window, so uncommon gear from dungeon mobs reads low.
  - For a boss, `looted` is the kills where the item would have gone to a roll: those at a loot threshold at or under its quality. The boss's corpse is left out when its rolls list the item.
- **It's thin.** A source's loots have a median of 7. Only 1,970 items have a source with 20 or more, which is where the site shows a percentage; under that it shows the counts.
- **Order:** by the low end of the 99.9% Wilson interval of `seen` / `looted`, the rate we can be that confident it is at least. So 297 of 298 beats 70 of 70, and 13 of 13 beats 2 of 36. At 95%, mobs looted twice reached the top 5 for Linen Cloth: among hundreds of mobs, some are lucky.
- **Each item keeps its 5 best mobs** (corpses, pick pocket, bosses) **and its 5 best other sources** (nodes, chests, containers, fishing, skinning, mining), in one list. `more` counts the 8,936 left out.
- **Gathering, mobs or other** is worked out in `internal/catalog/itemdrops.go`. EG Link doesn't say which objects are herbs, so they're a list there: add any new ones.
- **To make the file again:** in each build's `loot.json`, add up each source's `windows` and its items' `drops`, and its `rolls` for bosses. Count a source's windows even where the item is missing, or rates read too high. Names are from `creature_details.enUS` and `object_details.enUS`, and the client's `DungeonEncounter`, `ItemSparse`, `UiMap` and `Map`. Positions are in `loot.json` and `creatures.json`, whose `combatLog` has those inside dungeons. `encounters.json` says which NPCs are a boss.
- **The owner's loot** is added when the file is read, from [our addon's file](../addon/README.md): each source an item already lists gets the owner's loots too (`internal/catalog/ownloot.go`). `item_drops.json` stays as made from EG Link, so a new harvest only replaces the addon's file.
  - A source an item doesn't list stays out. It may be one of those left out, whose counts we don't have.
  - The order isn't worked out again, and a node with several IDs matches only by the one listed. Neither matters while the owner's loots are few.
- **Left out:** quest items; loot under a Legacy talent (Bountiful Harvest, Luremaster), which changes what drops; NPCs opened with a spell other than skinning, mining or pick pocket; 26 sources with no English name.
- **Fishing** has 18 zones, so it says little yet about where to fish.

## What a container gives (2026-12-31)
- **The file:** `internal/catalog/container_loot.json` lists what players found in 77 items that open, such as clams, trunks and lockboxes, made from [EG Link](#game-data-sources-2026-12-31)'s `loot` dataset (its `item:<id>` sources). For each: how many were opened, how many had each item, how many of the item in all, and the copper in an average one.
- **Coins:** EG Link records the amount for only some loots, so it's their average, times the share of containers that had coins. 17 containers have coins.
- **It's thin.** Half were opened twice or less, and 57 fewer than 5 times. Only 5 were opened 20 times or more, which is where the site says what one is worth: Big-mouth Clam (325), Thick-shelled Clam (309), Small Barnacled Clam (191), Iron Bound Trunk (50) and Bundle of Scrolls (34). **No lockbox has more than 4**, so the site lists what was in them without a worth. The owner's own loot is the way to fill this.
- **Worth** is worked out on each request: for each item, the units in an average container times its best sale now, at auction after the cut or to a vendor, plus the coins. An item with no price adds nothing.
- **To make the file again:** in each build's `loot.json`, take the sources whose key starts with `item:`, leave out keys with `bountifulHarvest` or `luremaster` and items marked `quest`, and add up `windows` (opened), each item's `drops` (seen) and `quantity` (units). Coins are `copper / copperWindows × coins / windows`.
- **Left out:** quest items, and loot under a Legacy talent.

## Blizzard Developer API terms (read 2026-12-15)
Source: [Blizzard Developer API Terms of Use](https://www.blizzard.com/en-us/legal/a2989b50-5f16-43b1-abec-2ae17cc09dd6/blizzard-developer-api-terms-of-use), "Last updated October 1, 2019" (newest found). Section letters are inferred from the page's list order. This is a reading of the text, not legal advice and not an official Blizzard ruling.
- **Public website: allowed.** §2 licenses use with registered Applications, including "websites and web services", distributing Data "to end users for their personal use via Your Application". §2(e): Applications must benefit the player community. **Register the site as an Application on develop.battle.net before going public.**
- **Retention: 30 days max.** §2(r): "You must implement a maximum 30-day TTL (time-to-live) policy for all Data obtained through our APIs" and "retain data … for no longer than 30 days." §9: Blizzard owns derivatives of the Data. **Decision (owner, 2026-12-15):** retention is a setting per layer; raw defaults to 29 days; no long-term archive; daily price stats are kept without a limit, as our own analysis ([decision and risk](decisions.md)).
- **Attribution:** §2(l): clearly identify Blizzard as the source of the Data without implying endorsement or affiliation; **no Blizzard trademarks in the Application's title or URL**. §4: no public claims of a relationship with Blizzard. §2(o): a privacy policy is required.
- **Money:** §2(b): no premium/paid features, no charging for services related to the Application, no donation interstitials or video ads before features. §2(g): Data can't be shown in or used to target advertising. A plain non-gating donation link isn't addressed.
- **Redistribution:** §2(h): no selling, licensing or transferring the Data; §2(e): no distributing Data outside the authorized Application. **So no public data dumps and no public API for third parties.** The site's own `/api` serving its own web UI is fine.
- **Rate limit:** §2(q): 36,000 calls/hour; no third-party services making extra requests on our behalf.
- **Termination:** §1, §2(j): access can be revoked at any time without notice. §11.1: then stop using and delete all copies of the Data.
- Other: keep the API key confidential (§2(k)); report data leaks within 24h (§2(n)); no under-13 targeting (§2(f)).
- Forum threads ("Clarification on Section 2(b) No Premiums", "API data licensing") have no Blizzard staff answers; community opinions only.

## Other
- From the owner (2026-12-25): auctions last 2, 8 or 24 hours. The cut is 5%, or 15% at the neutral house (Blackwater), where the deposit is 5 times higher.
- Deposit, from the owner (2026-12-30): a share of `sell_price` for the whole stack,
  rounded down, at least 1c. In code: `analysis.Deposit`. The seller gets it
  back if the item sells, and loses it if not.

  | House | 2 hours | 8 hours | 24 hours |
  |---|---|---|---|
  | Alliance, Horde | 5% | 20% | 60% |
  | Blackwater | 25% | 100% | 300% |

  The normal rates match seven real deposits (2026-12-30):

  | Listed | `sell_price` | 2 hours | 8 hours | 24 hours |
  |---|---|---|---|---|
  | 1 Linen Cloth | 13c | 1c | 2c | 7c |
  | 19 Wool Cloth | 6s 27c | 31c | 1s 25c | 3s 76c |
  | 1 Blinding Powder | 1s 25c | | | 75c |

  Vendors refuse Blinding Powder, so the deposit doesn't use
  [what they really pay](#static-data-probe-static-2026-12-14).
  Not checked: Blackwater, and gear whose two prices differ.

## Game data sources (2026-12-31)
Blizzard's API has no trainers, vendors, drops or disenchant results. What else has them, checked for [this brief](briefs.md#game-data-the-api-doesnt-have). Counts are from each source's files on 2026-12-31.

**[EG Link](https://github.com/JIVESCORP/eg-link-output-wowf)**: what players' addons recorded on Forever, one folder per client build, updated daily. CC BY 4.0: credit "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0" and say we changed it. At most 13 players' files, so facts are good and rates are thin.
- **Trainers:** 175 profession trainers, 457 spells with the skill and price. Only one spell has two values. See [recipe skill](#recipe-skill-and-cooldowns).
- **Vendors:** 665 vendors, 1,842 items, with price by standing, stack, limited stock and where they stand. They match the owner's check on 5 of 7 items ([the other two](#vendor-sold-reagents-probe-reagents-2026-12-15)).
- **Loot other than corpses:** nodes and chests (7,202 opened), containers such as clams and lockboxes (1,160), skinning and pick pocket, and fishing: 1,885 catches on 18 maps, 7 of them with 100 or more. Too few for fishing rates by place.
- **Quests:** 5,815, with reward items. **Objects:** where herbs and veins are.
- No disenchanting.

**[Forever Drop Tables](https://github.com/valcheffnet/DropTables)** (`data/shared.json`): kills and loot per mob, with level, zone and map spots, rebuilt after every share. It already includes EG Link's and Everloot's solo corpses. CC BY-SA 4.0: credit "Forever Drop Tables contributors, https://github.com/valcheffnet/DropTables", and what we make from it must be shared under the same license. `LICENSE-DATA` lists the credits of what it imports, which have to stay with the data.
- 4,196 mobs, 455,544 kills, 536 installs. 2,915 mobs have 10 or more looted corpses, 2,030 have 30, 979 have 100. It had 46,768 kills on 2026-11-27, so it's growing fast.
- Skinning for 766 mobs. No fishing, nodes, chests, containers or disenchanting.
- A dungeon mob's chance comes out a little high: empty corpses aren't counted there.

**The game client** ([wago.tools](https://wago.tools/llms.txt), product `wowf`, build 1.60.1.71619): `ItemDisenchantLoot` has 54 rows, weapons and armor by quality (2 to 4) and level band (5-15, 16-20, then fives to 60, and 61-99), all with skill 0. It says what can be disenchanted and how items group, not what comes out. `ItemSparse` has quality, item level, vendor price, stack size and binding for every item.

**Not checked:** [Everloot](https://everloot.app/database) (CC BY-SA 4.0 by Drop Tables' account, which says it records disenchanting, fishing and gathering; copying it takes a free API key), [forever-db](https://www.curseforge.com/projects/1807282) and Wowhead. All three refuse automated requests.

**What they cover, of what we need:**

| Need | Seen | Source |
|---|---|---|
| Skill at the trainer | 343 of 630 recipes | EG Link |
| Where a recipe comes from | of the 1,680 an item teaches: vendor 591, drop 507, quest reward 94, nothing 528 (about 120 of those are the leftover items) | EG Link, Drop Tables |
| Where a reagent comes from | 493 of 580: vendor 85, mob 228, skinning 51, node or chest 106, container 71, fishing 22, crafted 183. The 87 others are mostly raid and endgame items | both |
| Gray items to vendor | 583 of the client's 1,498 seen dropping | both |
| Cloth, meat, leather, herbs, elemental | 15 of 23, 65 of 74, 48 of 63, 39 of 43, 16 of 16 | both |
| Drop rates | per mob, with the number of corpses behind each | Drop Tables |
| Disenchant results | none | Everloot, or our addon: 54 groups to fill |
| Fishing by place | 51 items, rates too thin | EG Link, Everloot |

**Decided:** EG Link, credited, and our own addon for what it lacks ([why](decisions.md)). Forever Drop Tables waits for the owner. Everloot and forever-db were left unchecked.

## First harvest (2027-01-01)
What [our addon](../addon/README.md) recorded on its first day, in Hillsbrad Foothills, Orgrimmar and Thunder Bluff: 33 vendors, 12 trainers, 2 corpses, 4 fishing catches and 1 disenchant. Checked against the files made from [EG Link](#game-data-sources-2026-12-31) and the client's tables:
- **Three trainers are new:** Thrag Stonehoof (Blacksmithing), Vhan (Tailoring) and Mot Dawnstrider (Enchanting), all in Thunder Bluff. They're in `recipe_sources.json`, for 49 recipes.
- **The other nine** list exactly the recipes we have for them. All 152 recipes the 12 teach ask the skill in `trainer_skills.json`. No recipe is new.
- **A trainer lists recipes to a character without the profession**, and above its rank: one character saw those of eight professions, up to skill 300.
- **Vendors:** they sell 318 items, 47 of the 55 on the vendor list, all in unlimited stock. No other reagent of our recipes was sold in unlimited stock. All 37 times one sold an item that teaches a recipe, we had that vendor for it.
- **Prices** are the client's `BuyPrice` at the 9 vendors in Orgrimmar, 5% less at the 5 in Hillsbrad and 10% less at the 19 in Thunder Bluff. `UnitReaction` says 5, 5 and 6, so at 5 it doesn't tell which discount applies. Trainers give the same discount.
- **Loot:** each fishing catch counts once. Disenchanting item 727 is `item:727|spell:13262`, as planned. It gave one Lesser Magic Essence. Item 727 isn't in the client's `ItemSparse` for `wowf`, so its disenchant group has to come from somewhere else.
- **Not checked:** skinning, mining, herbs, chests, clams and coins.

## How long listings last (2026-12-29)

From house 114's payload files.

**The longest:** over 60 hours and 2.8 million listings, none was seen for longer than 24.76 hours. The extra is the time between scrapes, up to 2 hours here.

**By first `time_left`,** from `probe lifetimes`, 48 hours of regular and 96 of commodities. Ages are hours since first seen, and a listing is up to an hour older than that:

| First seen as | Lasts | Of those left, gone in the hour it expires | In an hour well before | Moves to the next band at |
|---|---|---|---|---|
| MEDIUM | 2 h | 96% regular, 85% commodities | | 1 h (SHORT) |
| LONG | 8 h | 90%, 84% | 3 to 5% | 6 h (MEDIUM), 7 h (SHORT) |
| VERY_LONG | 24 h | 84%, 79% | 2 to 3% | 12 h (LONG), 22 h (MEDIUM), 23 h (SHORT) |

- Nearly all the rest are gone an hour later.
- No new listing was first seen as SHORT.
- 8-hour auctions are the most common: 56% of new regular listings, 57% of commodities.

**With the publish times** (`last_modified`) instead of the fetch times, 95 to 99% go in the hour they can first expire, and the hour before shows no rise.
