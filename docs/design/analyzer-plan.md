# Analyzer plan (draft)

Being worked out with the owner. **Nothing here is decided** unless it says so. Once
agreed, it replaces [analyzer.md](analyzer.md) and the analyzer tasks. Don't build
analyzer code or merge PR #58 before that. Settled points are under
[Answers so far](#answers-so-far).

Next step: [question 1](#questions-for-the-owner).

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

### Suggested facts

One row per house, item, variant and hour, then one per day:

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
- **Averages are stored as sum, sum of squares and count,** so days combine into weeks.
  Daily medians can't be combined exactly.
- **Hours of data** keeps a scraper outage from looking like a day without sales.
- **Worked out from these when needed:** day of the week, days of supply (units listed ÷
  units sold per day), trends.
- **Can't be known:** who bought or sold, how many sellers there are, the exact minute of
  a sale, or the final price of an auction won by bid.

A variant is the same item with different bonus stats, such as "of the Bear". Each has
its own rows.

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

At 165,000 rows an hour and 192 bytes a row (measured in Postgres 17 with the table
from PR #58, indexes included, no price ladder):

| Table | Rows | Size |
|---|---|---|
| Hourly facts, 29 days | 115 million | about 22 GB |
| Daily facts, 1 year | 60 million | about 12 GB |
| Raw, 29 days, for comparison | | very roughly 45 GB, from one day's growth |

This is a problem for the current database: it is Google's smallest size, and it has
shown 100% memory use since it was created. Hourly facts for every variant are the
expensive part. Keeping them only for commodities, or only per item, cuts them by
more than half.

## Which tools answer the questions?

Two separate needs:

1. **The website** asks known questions, many times, and must be fast.
2. **We** ask new questions, rarely, over a lot of data.

| Tool | Good at | Against it here |
|---|---|---|
| **Postgres** (have it) | Fast lookups for the site. Runs the same on a laptop | Slow for large scans, and ours is tiny |
| **BigQuery** | Any SQL over billions of rows, no server. On Google Cloud already. Can delete data by age | Each query takes about a second or more, so not for every page view. Nothing official to run locally |
| **DuckDB** | The same kind of queries inside our own program or on a laptop, over files. Free | One writer at a time. We'd manage the files |
| **ClickHouse** | Both needs, very fast | Another service to run. Their example for the smallest cloud plan is about $67 a month |
| **Metabase** | Charts and dashboards for us, without code, on Postgres or BigQuery | Needs hosting. For us, not for visitors |
| **Cube** | Define "median price" once, then any page can ask for it by item, house or day | Another service. Worth it only with many kinds of query |

**BigQuery cost:** the first 1 TiB of queries and 10 GiB of storage each month are free,
then $6.25 per TiB and about $0.02 per GiB. Every query counts as at least 10 MB for
each table. Our hourly facts would be roughly 10 GB there (estimate), so probably close to
free if only we use it.
Prices from web search on 2026-12-24: check
[BigQuery](https://cloud.google.com/bigquery/pricing) and
[ClickHouse](https://clickhouse.com/docs/cloud/manage/billing/overview) before
deciding.

### Suggestion

- **Postgres** keeps raw, daily facts and answers, and serves the website.
- **BigQuery** gets the hourly facts, for exploring. A question that proves useful
  becomes an answer in Postgres, and then a page.
- **Try it before committing:** load one day of facts, ask five real questions, and
  compare speed and cost with Postgres.

The catch is a second database, which can't run in our local Docker setup. The
simpler start is Postgres only, with hourly facts kept for a few days. The facts are
the same either way, so we can add BigQuery later.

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
3. Market value, from facts.
4. A first page: search an item, see its price and history.
5. Sales guesses, once listing lifetimes are measured (possible from about
   2026-12-30, [steps](../../OWNER_TASKS.md#pc)).
6. Flips, once the deposit formula is known. Then crafting.

Prices come first because they need no guessing. Waiting costs little: raw data from
2026-12-23 is kept until about 2027-01-21, and the analyzer can work through it later.

## What this changes in the current design

- **PR #58** makes hourly stats and sales outcome tables in Postgres. It has no price
  ladder, and its outcomes differ from the agreed three. Hold it until questions 2 to 4
  are answered.
- **Every 15 minutes** is more than needed: data changes once an hour. Run it after
  each scrape.
- **Market value** has no formula yet, and flips have no thresholds.

## Questions for the owner

Answer in any order; 1 matters most.

1. When you open the finished site, what is the first question it should answer? "What
   is this worth?", "what should I flip?" or "what should I craft?"
2. What would you like to ask that a normal price site can't answer? Three to five
   examples would test whether the facts above are enough.
3. How fine should history be: hourly for the last month and daily after that, or is
   daily enough for most items?
4. Start with Postgres only, or try BigQuery now? Is a few more dollars a month fine?
5. ~~Is "Sword of the Bear" a different item from "Sword of the Monkey"?~~ Yes.
6. What makes a flip worth it: smallest profit, how fast it sells, how much gold it ties
   up?
7. Should uncertain sales be shown with a label, or hidden?

## Answers so far

2026-12-25:

- **Sales:** three outcomes, `sold`, `not_sold` and `unknown`. A listing that vanishes
  when it would expire is `not_sold`, even if it was the cheapest.
- **A day** starts at midnight Pacific (`America/Los_Angeles`) for US houses and Paris
  (`Europe/Paris`) for EU ones. When clocks change, a day has 23 or 25 hours.
- **Variants** ("of the Bear", "of the Monkey") are separate items (question 5).
- **Auctions** last 2, 8 or 24 hours. The cut is 5%, or 15% at the neutral house
  (Blackwater), where the deposit is also 5 times higher.
