# Sales inference

How the analyzer guesses why a listing went away. The API shows asking prices,
never sales, so every outcome is a guess with a confidence. Only the backtest
(Phase 6) can check it against the real market. Until then, tests check the logic
against a made-up market where the truth is known (`internal/markettest`).

## What we know

- A **snapshot** is one house's regular or commodity listings at one hour. Its
  time is `last_modified`, or `fetched_at` if that's missing.
- Only `ok` snapshots count. `suspect` and `empty` ones are skipped, as if that
  hour had been missed.
- `time_left` is stored when a listing first appears and again when its quantity
  or bid changes. Band drops alone aren't stored.
- Nobody's name is in the data, so a sale and a cancellation look the same.
- Auctions are posted for 2, 8 or 24 hours (owner, 2026-12-25).

**Measured** on house 114, 2026-12-26 to 29 ([numbers](discovery.md#how-long-listings-last-2026-12-29)):

- The durations are right. Of the listings still up when they could first expire, 95 to
  99% are gone an hour later.
- Time left: SHORT under 30 min, MEDIUM 30 min to 2 h, LONG 2 h to 12 h, VERY_LONG
  above that.
- The rules don't mistake expiries for sales: guessed sales don't rise in the hours just
  before a listing can expire.

**Not verified:** commodity buyers always get the cheapest units first.

The rules are in code (`internal/analysis/sales.go`). The analyzer uses them for days
(`item_days`), not yet for hours.

## Step 1: when does it expire?

A listing was posted between the last `ok` snapshot without it and the first one with
it. If those are at most 2 h apart, its first `time_left` gives the duration:

| First seen as | Duration |
|---|---|
| SHORT or MEDIUM | 2 h |
| LONG | 8 h |
| VERY_LONG | 24 h |

**Expiry window** = when it was posted + duration. It is as wide as the gap between
those two snapshots, normally an hour.

If they are more than 2 h apart, or there is no earlier snapshot, the **age is
unknown** and there is no window.

## Step 2: did it sell?

Compare each `ok` snapshot with the `ok` one before it. A listing is gone if its
**ID** is missing. A closed version isn't enough: a changed listing closes one too.
The first rule that fits wins.

| # | Case | Outcome | Confidence |
|---|---|---|---|
| 1 | Commodity still listed, with a lower quantity | `sold`, the difference | high |
| 2 | More than half the previous snapshot's listings are gone, and it had at least 100 | `unknown` for all | low |
| 3 | Has a bid, or no buyout | `unknown` | low |
| 4 | A cheaper listing of the same item was there before and still is | `not_sold` | medium for commodities, low for regular |
| 5 | Age unknown, or the expiry window ended before the gap, or at most a minute into it | `unknown` | low |
| 6 | The expiry window overlaps the gap by more than a minute | `not_sold` | medium |
| 7 | Anything else: too early to expire, and nothing cheaper left | `sold`, the whole quantity | medium for commodities, low for regular |

- **Why rule 6:** a rare item with one listing is always the cheapest. By price alone,
  every one that expires would count as a sale.
- **Expired and cancelled are both `not_sold`:** nothing we compute needs the difference.
- **Gap longer than 2 h:** medium becomes low. Prices may have moved in
  between, so rule 4 is weaker. High stays high.
- **Same item** means the same item ID and bonus lists.
  **Cheaper** compares price per unit. Equal prices don't count.
- Every outcome has the units that left, but only `sold` ones count as sales. A sale is
  counted in the later snapshot, so its time is known to the hour.

## Examples

Snapshots are hourly at :15. Listing A is new at 10:15 with LONG, so it is an 8-hour
auction that expires 17:15–18:15.

| What happens | Rule | Result |
|---|---|---|
| A is gone at 15:15 and was the cheapest | 7 | `sold` |
| A is gone at 15:15, but a cheaper one from 14:15 is still there | 4 | `not_sold` |
| A is gone at 18:15 and was the cheapest | 6 | `not_sold` |
| A is gone at 19:15, an hour after it had to expire, and was the cheapest | 5 | `unknown` |
| New at 10:15 with MEDIUM (2 h), the cheapest, gone at 11:15 | 7 | `sold` |
| The same listing, gone at 12:15 | 6 | `not_sold` |
| Age unknown, the cheapest, gone at 15:15 | 5 | `unknown` |
| Commodity drops from 200 to 150 | 1 | `sold` 50, high |
| **Suspect snapshot:** A is missing at 11:15 (suspect) and back at 12:15 | none | nothing: only 10:15 and 12:15 are compared |
| **Suspect snapshot:** A is missing at 11:15 (suspect) and still at 12:15 | 7 | `sold`, gap 2 h |
| **Missed runs:** nothing between 10:15 and 16:15, and A is gone and was the cheapest | 7 | `sold`, low because of the gap |
| **Lasting drop:** 1,000 listings, four suspect snapshots, then 300 accepted as `ok` | 2 | `unknown` for all that went |

## Known limits

- A listing posted and sold between two snapshots is never seen, so sales are
  undercounted.
- A seller who cancels the cheapest listing to repost it counts as a sale. Regular
  `sold` is low for that reason. `item_days.relisted_units` counts the sales for which the
  same item and quantity was listed again in the same hour for no more. They stay sold: in the
  made-up market, making them `unknown` found 61% of gear's real sales instead of 77%, and
  only raised the share of guesses that were right from 95% to 96%. Most matches were other
  sellers. Real relists may be more common, which `relisted_units` can show.
- A sale in the hour a listing would expire counts as `not_sold`. This hits 2-hour
  auctions hardest: they're seen only once or twice.
- An outcome is final once written, so a reprocess gives the same answer. If an `ok`
  snapshot misses a listing that later returns, the outcome is wrong. A listing that returns keeps its first age.
- After the oldest stored snapshot, or a long outage, ages are unknown and many
  outcomes are `unknown` for up to 24 hours.
