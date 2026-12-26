# Task briefs

Context for tasks in [TASKS.md](../TASKS.md) that need more than one line. The PR
that finishes a task deletes its brief. Written 2026-12-24: check against the code
before you start.

## Measure listing lifetimes

- **Why:** the [sales rules](sales-inference.md) read an auction's duration (2, 8 or
  24 hours) from the first `time_left` seen. The bands aren't verified: LONG may end at
  8 or 12 h.
- **First,** the owner runs `probe lifetimes` ([steps](../OWNER_TASKS.md#pc)) and
  pastes its output. Expiry shows as a jump in `gone %` at an age; a band's limit
  as the age where listings move to the next band. New
  MEDIUM listings should be gone by 2 hours, LONG by 8 and VERY_LONG by 24.
- **Done when:** `docs/sales-inference.md` states the measured values, and its rules
  and examples, and the constants in `internal/analysis/sales.go`, match them.

## Directory rules

- **Why:** CLAUDE.md loads on every prompt, even rules for areas not being touched.
- **Do:** move those to a `CLAUDE.md` in `internal/store`, `deploy/terraform` and
  later `web`. Keep safety, API terms and workflow at the top. Add what "done"
  means, and when to stop and ask: production, spending, retention, new
  dependencies.
- **Done when:** the top file is shorter and no rule was lost.

## Cold-start test

- **Why:** trying it is the only way to know the docs work.
- **Do:** start a new session with only "do the next task in TASKS.md". Note what it
  asked, got wrong or read for nothing.
- **Done when:** the docs that caused each problem are fixed. Repeat before Phase 3.

## Trim cmd/probe

- **Why:** 1,478 lines, mostly finished with. The findings are in
  `docs/discovery.md`.
- **Do:** delete `discover`, `static` and `watch`, and code only they use. Update the
  README.
- **Keep:** `find` (which house is which ruleset) and `reagents` (checks the vendor
  list after a game update).

## Simplify probe find and reagents

- **Why:** they hold the most complex functions we're keeping:
  `buildReagentsReport` (42), `runFind` (31), `allRecipes` (27).
- **Done when:** fetching, deciding and printing are separate, the deciding is
  tested, and the complexity limit (`.golangci.yml`) covers `cmd/probe`.

## Ruleset names

- **Why:** the site needs ruleset names, but we store only ruleset 2, with no name.
- **Where:** `discover` in `internal/scraper/scraper.go`. Names come from
  `/data/wow/ruleset/{id}`, not the index.
- **Done when:** all four rulesets are stored with name and status.

## Privacy policy

- **Why:** API terms §2(o) require one.
- **Do:** write it once the web app exists, so it matches what the site does. Read
  §2(o) and Blizzard's own privacy policy first. Cover what we collect from visitors
  (IP logs, cookies, analytics), how long we keep it, that we store no character or
  account data, and that auction data comes from Blizzard.
- **Done when:** the site links to it from every page, and the owner has approved it.
