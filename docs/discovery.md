# Phase 0 discovery findings

Fill this in from `probe` runs. Reports land in `data/probe/` (git-ignored). Copy the useful bits here.
Each item answers a VERIFY in [PLAN.md](../PLAN.md).

## Auction data (`probe discover`)
- Date run:
- Rulesets returned by the index (IDs, names):
- Houses per ruleset (IDs, names):
- Houses served identically under several rulesets:
- Empty houses:
- Listings per house (regular / commodities), payload sizes (gzip / raw):
- Listing fields seen (any beyond id, item, quantity, buyout, unit_price, time_left, bonus_lists?):
- Rate-limit / cache headers:

## Update cadence (`probe watch`, ~24h)
- Median / min / max gap between `Last-Modified` changes, per house:
- Do all houses update together?
- Are conditional requests honored (304s) or ignored (200 unchanged)?
- Recommended scraper poll interval:

## Static data (`probe static`)
- Does `static-forever-us` exist?
- Item endpoint: name, quality, class, `sell_price`, `purchase_price`?
- Item media (icons):
- Professions / skill tiers / recipes (reagents, crafted item)?
- Do other namespaces (classic1x, classic, retail) resolve Forever item IDs?
- **Decision: is crafting in scope?**

## My house (`probe find -item <id>`)
- Realm / faction:
- House ID (and ruleset):
- How it was confirmed (item, in-game price vs API):

## Other
- Blizzard API terms on public display / caching / attribution:
- AH cut %, deposit rules, Blackwater differences (in game):
