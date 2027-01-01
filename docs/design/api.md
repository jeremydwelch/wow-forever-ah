# API (`cmd/api`)

A service that runs until stopped. It only reads, as role `ah_api`.

Go `net/http`, JSON, and only what the [screens](web.md) use. The shapes are in
`internal/store/site.go` and, for the site, `web/src/api/types.ts`: change both together.

| Endpoint | For |
|---|---|
| `GET /api/houses` | Checking the password; the picker's houses are in the site |
| `GET /api/status` | When each house's current prices were seen (`item_now.observed_at`, so a stuck scraper or analyzer both show). A house with nothing listed is left out |
| `GET /api/houses/{id}/items?search=` | Search results with small graphs |
| `GET /api/houses/{id}/items/{itemId}` | Everything on the item page |
| `GET /api/houses/{id}/items/{itemId}/sources` | How to get an item besides auction: a vendor's price, recipes with the cost of each reagent and the items that teach them (`taughtBy`), `unpriced` recipes with a sold out reagent, and `drops`: up to 5 mobs and 5 other places it's looted from, the best and surest first, with how often and its `kind` (gather, mob or other), from `item_drops.json`. `teaches` is the recipes the item teaches, with what each makes |
| `GET /api/houses/{id}/items/{itemId}/options?have=&without=` | What to do with the item, most earned first, and what may not sell in a day last: vendor, auction or craft. `have` lists reagents that cost nothing, `without` professions to leave out. `inside` is what opening it gives, or null |
| `GET /api/houses/{id}/vendor-deals` | Items listed for at least 5 copper less than a vendor pays |
| `GET /api/houses/{id}/flips` | What to buy and sell there again for 10 silver or more, at most 100 |
| `GET /api/professions` | Professions that make items |
| `GET /api/houses/{id}/professions/{professionId}/crafts` | What a profession's recipes earn, and where to buy each reagent |
| `GET /api/items/{itemId}/tooltip` | The game's tooltip, as lines, from `catalog.items.preview` |

- **House names and choices** are up to the site (`web/src/lib/house.ts`). The API gives the
  ID, faction and ruleset number.
- **Search** returns up to 25 items this house has or had, the most listed first.
- **An item's `sales`** add up the finished days with data, of the last 7: units `sold`, `unknown` (left, and
  may have sold) and `added` (newly listed). The site divides them by `days`.
- **Crafts:** profits are the analyzer's (`craft_profits`). The API works out what each reagent costs for
  one craft, with the same code, from current prices. How many
  sell in a day is [explained here](analyzer.md#sales-a-day). Cooldowns come from
  `internal/catalog/cooldowns.json`. The skill to learn a recipe comes
  from `internal/catalog/recipe_skills.json` (items) and `trainer_skills.json` (trainers, from EG Link);
  the rest are estimates.
- **Sources:** each recipe's `learnFrom` lists the ways to learn it, from
  `recipe_sources.json`, and is empty when nobody has recorded one. Each way lists its `places`:
  the trainers, vendors, quests or mobs, with a zone and a side where known. Crafts leave it out.
- **Flips** are worked out on each request by `analysis.FlipOf` ([rules](analyzer.md)), from current prices and
  worth. That took 0.12 seconds for a house with 12,000 made-up items, so there's no table for them.
- **Options** are worked out on each request by `analysis.Market.Options`, from the house's
  current prices and what its items were worth. There's one for each thing that
  can be made from the item, however many steps it takes, up to 100. The `reagents` in the answer are the ones a visitor might have already,
  most used first. `inside` is for an item in [`container_loot.json`](../discovery.md#what-a-container-gives-2026-12-31): what players
  found in it, each item's best sale now (`analysis.Market.Sale`), and `each`, what an average one's contents sell for.
- **History** leaves out hours and days without data. 0 units means none were listed.
- **Password:** until launch, everything but `POST /api/login` answers 401 without the
  session cookie, which login sets for 90 days. The cookie is derived from the password
  (`SITE_PASSWORD`), so nothing is stored and a new password signs everyone out. A wrong
  password takes a second to answer, to slow down guessing.
- **The built site** is served by the same program, from `WEB_DIR`. Its files are public,
  as they are in this repository, and hold no prices.
- **Errors** are `{"error": "..."}`. Database errors are logged, not shown.
- Answers may be kept 5 minutes by the browser, but not by shared caches, while the site is
  private.

Later:

- Admin endpoints `/api/v1/admin/*`: commands, settings, house labels. Protected by a bearer token from Secret Manager.
- Runs on Cloud Run behind a Firebase Hosting rewrite, so site and API share one domain (no CORS).
- `Cache-Control` headers keyed to the snapshot cadence, so Firebase Hosting's CDN caches public responses. Add per-IP rate limiting.
- **Admin commands** ("poll now", "reprocess house X for a date range", "refresh item catalog", "apply retention") are rows in a `commands` table. The owning job claims each one on its next run with `SELECT ... FOR UPDATE SKIP LOCKED` and records the result. This gives an audit trail and needs no queue infrastructure.
