# Owner tasks

Things only the owner can do, grouped by where. One line each, most urgent first.
Delete a line when it's done, and put the answer in the file it names. Claude's work
is in [TASKS.md](TASKS.md).

## Phone or any browser

- Decide whether the site may use [EG Link and Forever Drop Tables](docs/discovery.md#game-data-sources-2026-12-31). Both need a credit line. Drop Tables is share-alike: drop rates we show from it would be under CC BY-SA 4.0 too.
- Open Wowhead and see whether it has a Forever database, and what an item's address looks like (try Cerulean Dye, 249409). Claude can't open it.
- If we want disenchant and fishing data: make a free Everloot account and API key ([everloot.app](https://everloot.app/database)), and check its license there.
- Ask Blizzard whether the 30-day limit covers anonymous auction data, and daily aggregates made from it such as a median price per item (PLAN.md, open question 4). We keep daily stats for now; a yes means deleting those over 30 days old. Needed before going public.
- Check the Google Cloud bill after the first month, about 2027-01-23.
- Pick a license for the repo (PLAN.md, open question 7).
- Pick a site name, without Blizzard trademarks (PLAN.md, open question 5). Needed before going public.

## Google Cloud Shell or your PC

- About 2027-01-20, run the [backtest](docs/google-cloud-setup.md#from-now-on) and give Claude the result.

## In game

- Look for Coal and Simple Flour again: EG Link's players saw both at vendors, such as Coal at Sumi and Simple Flour at Xen'to, both in Orgrimmar ([what it says](docs/discovery.md#vendor-sold-reagents-probe-reagents-2026-12-15)). If they're sold, our craft costs for them are too high.
- Check three recipes of your professions on the crafting page against prices in game (house 114), one with a vendor reagent, and tell Claude what differs.
- If you have gear whose tooltip price differs from the API's `sell_price` (such as Centaur Hoofwarmers: 40s 82c and 71s 10c), note its deposit. It tells us [which price](docs/discovery.md#other) gear uses.
- If you're ever at Blackwater, note one deposit there, with the duration, vendor price and quantity. We haven't checked [its rates](docs/discovery.md#other).
