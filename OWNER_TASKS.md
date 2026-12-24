# Owner tasks

Things only the owner can do, grouped by where. One line each, most urgent first.
Delete a line when it's done, and put the answer in the file it names. Claude's work
is in [TASKS.md](TASKS.md).

## Phone or any browser

- Approve the waiting Release run for #37 (GitHub → Actions → Release → Review deployments), then the one for #40. The second can't start before the first.
- Read the database disk size on the "WoW Forever AH" dashboard on two days, and tell Claude both numbers. Needed for the 30-day storage estimate (PLAN.md §8), which predates #20.
- Ask Blizzard whether daily aggregates (such as a median price per item) fall under the 30-day limit (PLAN.md §9, question 4). Decides how much price history the site can show; needed before going public.
- Check the Google Cloud bill after the first month.
- Pick a license for the repo (PLAN.md §9, question 7).
- Pick a site name and domain, without Blizzard trademarks (PLAN.md §9, question 5). Needed before going public.

## In game

- Note which auction durations are offered. Guides say 12, 24 and 48 hours; the sales rules depend on it.
- Note the deposit for one item at each duration, with its vendor price and quantity. Needed for flip deals.
- Sell something and note the price and what arrived in the mail, which gives the auction house cut. Guides say 5%, or 15% at Blackwater. Needed for flip deals.
- Find out which houses are PvP, Roleplay and Roleplay PvP (PLAN.md §9, question 1). Needs a player on each.

## PC

- Measure how long listings last, once Claude has written the `probe` command for it. Copy a week of house 114's payload files from the storage bucket, run the command, then delete the copy. Needed before the sales rules are coded.
