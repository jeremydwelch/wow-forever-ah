# Analyzer plan

The owner agreed on the facts, tables and what "worth" means
([answers](#answers-so-far)). Flips, flexible pages and the unanswered
[questions](#questions-for-the-owner) are still open.

Next step: the analyzer tasks in [TASKS.md](../../TASKS.md).

## The whole system

```
Blizzard API ─► scraper (hourly) ─► RAW      every listing, 29 days
             └► catalog (weekly) ─► CATALOG  item names, icons, recipes
                                      │
                          analyzer ◄──┘
                             │
                             ├─► FACTS    what the market looked like, per item, house and hour or day
                             └─► ANSWERS  market value, flips, craft profit
                                      │
                                     API ─► website
```

| Part | State |
|---|---|
| Scraper, catalog, database, deploys, alerts, dashboard | Running in production |
| Analyzer | Outline agreed 2026-12-14. Details are this draft |
| API, website | Not built |

## The idea: keep facts, not only answers

We don't know every question we'll want to ask, so split what the analyzer writes:

- **Facts** describe the market without judging it: prices, quantities, number of
  listings. They're general, and kept as long as allowed.
- **Answers** are opinions built from facts: "worth 40g", "good flip". They can be
  thrown away and rebuilt whenever we change our mind.

**The one thing we can't undo:** when raw data is deleted after 29 days, a fact we
didn't record is gone for that period. So record more facts than we need today. A
new kind of answer can always be added later.

### Facts

Hourly for commodities, daily for everything. Exact columns:
[data model](data-model.md#derived-layer-rebuildable).

| Group | Facts |
|---|---|
| Price | Lowest, 10th and 25th percentile, median, and a **price ladder** |
| Supply | Units and listings; units newly listed; units near the lowest price (a seller's competition); hours out of stock |
| Sales (a guess, [rules](../sales-inference.md)) | Units sold; average, standard deviation and median sale price; gold traded |
| Selling odds (a guess) | Units not sold, and their prices; share that sells; time to sell |
| Trust | Hours of data that day; units with an `unknown` outcome |

- **Price ladder:** how many units are for sale at each price step. It answers questions
  we haven't thought of, such as "what do 200 of these cost?"
- **The day's price is the median of its hourly lows.** One cheap listing that lasts an
  hour then barely moves it.
- **Sales are stored as units sold at each price,** so any median, average or spread can
  be worked out later, over any number of days.
- **Hours of data** keeps a scraper outage from looking like a day without sales.
- **Worked out from these when needed:** day of the week, days of supply (units listed ÷
  units sold per day), trends.
- **Can't be known:** who bought or sold, how many sellers there are, the exact minute of
  a sale, or the final price of an auction won by bid.

A variant is the same item with different bonus stats, such as "of the Bear". Each has
its own rows.

Sales columns stay empty until the sale rules are built. Reprocessing then fills them in
for the days raw still has.

## How long can we keep it?

**Not settled, and it decides how much history the site can have.** Blizzard's terms
say "all Data obtained through our APIs" must go within 30 days, and that Blizzard
owns derivatives of it ([terms](../discovery.md#blizzard-developer-api-terms-read-2026-12-15)).
They don't say whether a daily median counts as Data. Summarizing doesn't clearly
make it ours to keep.

- **Today's decision** (2026-12-15): keep daily numbers for now, as a known risk, with
  a setting to shorten that.
- **To do:** ask Blizzard. Until they answer, the site should still be useful with only
  30 days of history.
- Hourly facts stay under 30 days either way.

## How big is it?

Counted from one snapshot of every house, 2026-12-24 (15 houses, 3 of them empty):

| | Count |
|---|---|
| Listings | 1.33 million |
| Different items, all houses together | 7,957 |
| House + item | 63,000 |
| House + item + bonus stats | 165,000 |
| House + item + every variant field | 224,000 |

Table sizes that follow from this are in the
[data model](data-model.md#derived-layer-rebuildable). Raw takes very roughly 45 GB for
29 days, from one day's growth. The database is Google's smallest size and has shown 100%
memory use since it was created, so gear gets no hourly history.

## Flexible pages

Changing a query shouldn't need a new API route each time. Instead of one route per
page, the API could have one that takes:

- **what to show:** median price, quantity, estimated sales
- **split by:** day, hour, house, item
- **filters:** house, item, profession, quality, dates

Only names on a fixed list are accepted, never SQL, so visitors can't run anything
expensive or unsafe. Pages for charts, comparisons and rankings can then share it.
It must serve only our own site: the API terms don't allow a public data API.

## Suggested order

1. Agree on this plan.
2. Facts: hourly and daily prices, quantities and the price ladder.
3. Sales guesses, once listing lifetimes are measured (possible from about
   2026-12-30, [steps](../../OWNER_TASKS.md#pc)).
4. Market value, from sales.
5. A first page: search an item, see its worth, current price and history.
6. Flips, once the deposit formula is known. Then crafting.

Prices come first because they need no guessing. Waiting costs little: raw data from
2026-12-23 is kept until about 2027-01-21, and the analyzer can work through it later.

## What this changes in the current design

- **PR #58** makes hourly rows for gear, a table of single sales and progress tables in
  `app`, which the [tables](data-model.md#derived-layer-rebuildable) no longer have.
  `migrations/00008_analyzer.sql` replaces it.
- Flips have no thresholds yet.

## Questions for the owner

Answer in any order; 1 matters most.

1. ~~Which question should the site answer first?~~ "What is this worth?"
2. What would you like to ask that a normal price site can't answer? Three to five
   examples would test whether the facts above are enough.
3. ~~How fine should history be?~~ Hourly for commodities, daily for gear.
4. ~~Postgres or BigQuery?~~ Postgres only.
5. ~~Is "Sword of the Bear" a different item from "Sword of the Monkey"?~~ Yes.
6. What makes a flip worth it: smallest profit, how fast it sells, how much gold it ties
   up?
7. Should uncertain sales be shown with a label, or hidden?

## Answers so far

2026-12-25:

- **Facts:** the list above is complete.
- **First question** the site answers: "What is this worth?" (question 1).
- **History:** hourly for commodities for 29 days, daily for everything (question 3).
- **Worth** is the median *sale* price over the last 14 days, not a listing price, so
  overpriced listings can't raise it. A median also ignores the odd cancelled listing that
  we mistake for a sale. The item page shows it beside the current lowest listing, with a
  graph of the last 30 days.
- **Postgres only** to start. BigQuery can be added later with the same facts (question 4).
- **Sales:** three outcomes, `sold`, `not_sold` and `unknown`. A listing that vanishes
  when it would expire is `not_sold`, even if it was the cheapest.
- **A day** starts at midnight Pacific (`America/Los_Angeles`) for US houses and Paris
  (`Europe/Paris`) for EU ones. When clocks change, a day has 23 or 25 hours.
- **Variants** ("of the Bear", "of the Monkey") are separate items (question 5).
- **Auctions** last 2, 8 or 24 hours. The cut is 5%, or 15% at the neutral house
  (Blackwater), where the deposit is also 5 times higher.
