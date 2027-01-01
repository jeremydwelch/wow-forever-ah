# Owner tasks

Things only the owner can do, grouped by where. One line each, most urgent first.
Delete a line when it's done, and put the answer in the file it names. Claude's work
is in [TASKS.md](TASKS.md).

## Phone or any browser

- Decide on [Forever Drop Tables](docs/discovery.md#game-data-sources-2026-12-31) for drop rates. It asks for more than credit: what we show from it must be shared under CC BY-SA 4.0 too.
- Open Wowhead and see whether it has a Forever database, and what an item's address looks like (try Cerulean Dye, 249409), so the site can link to it. Claude can't open it.
- Ask Blizzard whether the 30-day limit covers anonymous auction data, and daily aggregates made from it such as a median price per item (PLAN.md, open question 4). We keep daily stats for now; a yes means deleting those over 30 days old. Needed before going public.
- Check the Google Cloud bill after the first month, about 2027-01-23.
- Pick a license for the repo (PLAN.md, open question 7).
- Pick a site name, without Blizzard trademarks (PLAN.md, open question 5). Needed before going public.

## Google Cloud Shell or your PC

- Soon, and by 2027-01-15, [rebuild](docs/google-cloud-setup.md#from-now-on) 2026-12-23, 12-24 and 12-28 for all houses: some were built before we recorded depth, undercuts and endings. These commands only mark the days. The hourly runs then rebuild them, which may take a day or two, and the raw data for 12-23 goes about 2027-01-21.

  ```sh
  gcloud run jobs execute analyzer --region "$REGION" --args=-reprocess-from=2026-12-23,-reprocess-to=2026-12-24 --wait
  gcloud run jobs execute analyzer --region "$REGION" --args=-reprocess-from=2026-12-28,-reprocess-to=2026-12-28 --wait
  ```
- About 2027-01-20, run the [backtest](docs/google-cloud-setup.md#from-now-on) and give Claude the result.

## In game

- Install [our addon](addon/README.md), open a vendor and a profession trainer, loot a few mobs, skin one you looted first, gather something, disenchant an item if you can, open a clam if you have one and fish a little, type `/harvest`, then harvest and commit the file. It hasn't run in game yet: tell Claude what `/harvest` says and any error. Also open a trainer of a profession you don't have, to see whether it lists recipes.
- Look for Coal and Simple Flour at a vendor, such as Coal at Sumi and Simple Flour at Xen'to, both in Orgrimmar. The site now counts both as sold, from EG Link, against your check of 2026-12-15 ([why](docs/discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)). If they aren't, tell Claude: their craft costs are too low.
- Check three recipes of your professions on the crafting page against prices in game (house 114), one with a vendor reagent, and tell Claude what differs.
- If you have gear whose tooltip price differs from the API's `sell_price` (such as Centaur Hoofwarmers: 40s 82c and 71s 10c), note its deposit. It tells us [which price](docs/discovery.md#other) gear uses.
- If you're ever at Blackwater, note one deposit there, with the duration, vendor price and quantity. We haven't checked [its rates](docs/discovery.md#other).
