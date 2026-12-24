# Sales inference

How the analyzer guesses why a listing went away. The API shows asking prices,
never sales, so every outcome is a guess with a confidence. The backtest
(Phase 6) is the only check.

## What we know

- A **snapshot** is one house's regular or commodity listings at one hour. Its
  time is `last_modified`, or `fetched_at` if that's missing.
- Only `ok` snapshots count. `suspect` and `empty` ones are skipped, as if that
  hour had been missed.
- `time_left` is stored when a listing first appears and again when its quantity
  or bid changes. Band drops alone aren't stored.
- Nobody's name is in the data, so a sale and a cancellation look the same.

**Not verified for Forever** (from third-party guides:
[durations](https://loreforeverwow.com/guides/wow-forever-auction-house-deposit-and-fees),
[bands](https://warcraft.wiki.gg/wiki/API:C_AuctionHouse.GetTimeLeftBandInfo)):

- Auctions are posted for 12, 24 or 48 hours.
- Time left: SHORT under 30 min, MEDIUM 30 min to 2 h, LONG 2 to 12 h, VERY_LONG
  12 to 48 h.
- Commodity buyers always get the cheapest units first.

There is a reason to doubt the first two. If they hold and posting is steady, LONG
should be at least 5 times as common as MEDIUM and SHORT together (10 hours against
2). We saw about 3 times (60% against 22%, `docs/discovery.md`). Posting may just
vary by time of day. Measure before writing the rules in code
([brief](briefs.md#measure-listing-lifetimes)). Durations and bands are constants
in one place, so a wrong value is a small fix.

## Step 1: when could it expire?

A listing was posted between the last `ok` snapshot without it and the first
snapshot with it. For each duration (12, 24, 48 h), expiry = posting time +
duration. Every stored `time_left` must agree with that, which rules out some
durations. What's left is one or more **expiry windows**.

| Listing | Expiry windows |
|---|---|
| New at 10:15, LONG | 21:15–22:15 (must be a 12 h auction) |
| New at 10:15, VERY_LONG | 09:15–10:15 tomorrow (24 h) or the day after (48 h) |
| No earlier `ok` snapshot, LONG at 10:15 | 12:15–22:15 (age unknown) |
| New at 16:15 after six missed hours, VERY_LONG | 10:15–16:15 tomorrow or the day after |

If nothing is left (new at 10:15 but already MEDIUM), an assumption is wrong. The
outcome is `unknown` and the run logs how many there were.

## Step 2: why did it go?

Compare each `ok` snapshot with the `ok` one before it. A listing is gone if its
**ID** is missing. A closed version isn't enough: a changed listing closes one too.
The first rule that fits wins.

| # | Case | Outcome | Confidence |
|---|---|---|---|
| 1 | Commodity still listed, with a lower quantity | `sold`, the difference | high |
| 2 | More than half the previous snapshot's listings are gone, and it had at least 100 | `unknown` for all | low |
| 3 | Has a bid, or no buyout | `unknown` | low |
| 4 | No expiry window, or all of them have passed | `unknown` | low |
| 5 | An expiry window overlaps the gap, and is at most 2 h wide | `expired` | medium; low if a later window is still possible |
| 6 | An expiry window overlaps the gap, but is wider | `unknown` | low |
| 7 | Too early to expire, and a cheaper listing of the same item was there before and still is | `cancelled` | medium for commodities, low for regular |
| 8 | Too early to expire, anything else | `sold`, the whole quantity | medium for commodities, low for regular |

- **Gap longer than 2 h:** medium becomes low. Prices may have moved in
  between, so rule 7 is weaker. High stays high.
- **Same item** means the same item ID, bonus lists and other item fields.
  **Cheaper** compares price per unit. Equal prices don't count.
- `est_sold_qty` is 0 unless the outcome is `sold`. The sale is counted in the later
  snapshot.

## Examples

Snapshots are hourly at :15. Listing A is new at 10:15 with LONG, so it expires
21:15–22:15.

| What happens | Rule | Result |
|---|---|---|
| A is gone at 15:15 and was the cheapest | 8 | `sold` |
| A is gone at 15:15, but a cheaper one from 14:15 is still there | 7 | `cancelled` |
| A is gone at 22:15 | 5 | `expired`, medium |
| A is gone at 23:15, an hour after it had to expire | 4 | `unknown` |
| VERY_LONG listing, new at 10:15, gone at 10:15 tomorrow | 5 | `expired`, low: it may be a 48 h auction that sold |
| The same listing, gone at 15:15 tomorrow | 8 | `sold`: it must be a 48 h auction |
| Age unknown, LONG at 10:15, gone at 15:15 | 6 | `unknown` |
| Commodity drops from 200 to 150 | 1 | `sold` 50, high |
| **Suspect snapshot:** A is missing at 11:15 (suspect) and back at 12:15 | none | nothing: only 10:15 and 12:15 are compared |
| **Suspect snapshot:** A is missing at 11:15 (suspect) and still at 12:15 | 8 | `sold`, gap 2 h |
| **Missed runs:** nothing between 10:15 and 16:15, and commodity B is gone, too early to expire | 8 | `sold`, low because of the gap |
| **Lasting drop:** 1,000 listings, four suspect snapshots, then 300 accepted as `ok` | 2 | `unknown` for all that went |

## Known limits

- A listing posted and sold between two snapshots is never seen, so sales are
  undercounted.
- A seller who cancels the cheapest listing to repost it counts as a sale. Regular
  `sold` is low for that reason.
- A sale in the hour a listing would expire counts as `expired`.
- An outcome is final once written, so a reprocess gives the same answer. If an `ok`
  snapshot misses a listing that later returns, the outcome is wrong. The run logs
  how many returned.
- After the oldest stored snapshot, or a long outage, ages are unknown and many
  outcomes are `unknown` for up to 48 hours.
