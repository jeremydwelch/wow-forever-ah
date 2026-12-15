# Phase 0 discovery findings

Fill this in from `probe` runs. Reports land in `data/probe/` (git-ignored). Copy the useful bits here.
Each item answers a VERIFY in [PLAN.md](../PLAN.md).

## Auction data (`probe discover`, 2026-12-14 23:34 UTC, US)

**Houses are region-wide; the ruleset in the URL doesn't matter.** All four rulesets (1, 2, 3, 15) list the same 15 house IDs, and each house returns the same data whichever ruleset it's fetched through. Most responses were byte-identical; the rest differed by 1–2 listings, which is just data changing between requests a few seconds apart. → Fetch each house **once** (through ruleset 2) and key everything by `house_id`.

**Each group of three houses is most likely one ruleset's auction houses.** WoW Forever has no realms, only rulesets, and there are 4 live rulesets and 4 non-empty groups. The API doesn't say which group belongs to which ruleset (every ruleset's index lists all 15 houses), so the mapping has to be confirmed in game with `probe find`. Guess from sizes: the big groups A/B are Normal and PvP, the small groups C/D are Roleplay and Roleplay PvP.

- **Rulesets:** the index has IDs only; `/data/wow/ruleset/{id}` has the names: **1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP**, all status UP. The detail doc links to that ruleset's auctions but doesn't list its houses either.
- **Houses** (groups probably = rulesets, see above; names are only "Alliance / Horde / Blackwater Auction House"):

  | Group | Alliance | Horde | Blackwater | Size (regular + commodities listings, per faction house) |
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
  - Forever-specific item IDs exist alongside classic ones (e.g. 262890 Sealed Artisan's Writ, 264159).
  - `time_left` mix is similar everywhere: ~60% LONG, ~20% VERY_LONG, ~17% MEDIUM, ~5% SHORT.
- **Headers:** `Cache-Control: public, max-age=86400` (even on dynamic data, so stale CDN copies are possible; `watch` counts them), plus trace IDs. **No rate-limit headers**, so go by Blizzard's documented limits (36,000 req/hour, 100 req/s).
- **Timing:** `Last-Modified` differs per house (23:29:38–23:30:02), about 4 minutes before the fetch. Requests take 50–650 ms.

## Update cadence (`probe watch`, ~24h)
- **Not run yet.** Run: `go run ./cmd/probe watch -rulesets 2` (one ruleset is enough; see above).
- Median / min / max gap between `Last-Modified` changes, per house:
- Do all houses update together?
- Are conditional requests honored (304s) or ignored (200 unchanged)? Stale copies (STALE column)?
- Recommended scraper poll interval:

## Static data (`probe static`, 2026-12-14)
- **`static-forever-us` exists and has everything crafting needs.** → **Crafting is in scope.**
- **Items** `/data/wow/item/{id}`: name, quality, item class, `sell_price` (vendor sell), `purchase_price`. Works for Forever-only items too (262890), which 404 in every other namespace.
  - `sell_price` = what a vendor pays you; `purchase_price` = what a vendor would charge, *if* a vendor sells it (Coarse Thread: 10c / 2c).
  - Caveat: `purchase_price` is set on every item, including ones no vendor sells (Linen Cloth: 55c, Shadow Silk: 40s). **It doesn't mean "buyable from a vendor"**, so it can't be used as a reagent source by itself (see open question below).
- **Icons** `/data/wow/media/item/{id}`: `https://render.worldofwarcraft.com/forever-us/icons/56/<id>.jpg`.
- **Item classes:** 13 (classic set).
- **Professions** `/data/wow/profession/index`: Tailoring, Cooking, Leatherworking, Skinning, Enchanting, Mining, Blacksmithing, Engineering, Fishing, Alchemy, Herbalism, First Aid, plus **"Test Profession [DNT]" (filter it out)**.
- **Skill tiers → recipes:** e.g. First Aid has 1 tier (skill 1–75) with 4 categories and 32 recipes. A recipe has `reagents[{reagent{id,name}, quantity}]`, `crafted_item{id,name}` and `crafted_quantity{value}`.
- **The static namespace is versioned by build:** links point at `static-1.60.1_70399-forever-us`. The catalog must record this build string and refresh everything when it changes (a new patch).
- Other namespaces: `static-classic1x-us` / `static-classic-us` have the classic items but no professions and no Forever-only items. `static-us` is retail (wrong recipes). **Use only `static-forever-us`.**

## My house (`probe find -item <id>`)
- **Not done yet.** Your Horde house is one of **113, 114** (big groups A/B) or **120, 124** (small groups C/D). Doing this for your ruleset confirms one group; the other three need someone on those rulesets (or prices that only make sense one way).
- Run e.g. `go run ./cmd/probe find -item 2589 -rulesets 2` (Linen Cloth) or pick something rarer you can see in-game, then compare cheapest prices and quantities.
- Ruleset / faction:
- House ID:
- How it was confirmed:

## Open questions raised
- **Vendor-sold reagents** (threads, vials, flux, dyes...): the API can't tell us which items vendors sell. Without that, craft costs use AH prices for these, which overstates cost. Options: a small curated list of vendor reagents in config (a manual fallback, which the plan currently rules out), or accept the error and show it.

## Other
- Blizzard API terms on public display / caching / attribution:
- AH cut %, deposit rules, Blackwater differences (in game):
