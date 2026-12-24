# Scraper (`cmd/scraper`)

Polls every auction house once and exits. API routes and quirks:
[discovery](../discovery.md).

- Token manager (refresh before expiry; one shared token).
- Every cycle: fetch `ruleset/2/auctions/index` → upsert `houses` (re-check the other rulesets daily in case that ever changes). Then, for each house, GET regular + commodities **once** through ruleset 2, with `If-Modified-Since`. Skip on 304.
- Stream-decode the JSON (never hold the full payload as maps), diff against the house's open listing versions, then `COPY` new versions and close changed or vanished ones in one transaction. Set snapshot status. The scraper records facts only: no sold/expired guesses, no stats.
- Save the gzipped payload before parsing: a local directory in compose, in production a private Cloud Storage bucket mounted at the same path (lifecycle rule deletes after 7 days).
- **Runs as a job:** one pass over every house, then exit. Cloud Scheduler starts it on the hour; the minute the houses update drifts, so the schedule doesn't follow it. `Last-Modified` per house comes from `raw.snapshots`, so nothing is lost between runs. Partitions are created at the start of each pass, retention runs at the end. An advisory lock makes an overlapping run exit at once.
- A listing sent twice in one payload is stored once, using the last entry, and counted as `duplicates` in the log.
- Validation: flag a snapshot as `suspect` if its row count drops sharply vs that house's recent median. The analyzer ignores suspect snapshots. The median covers the last 7 snapshots, suspect ones included, so a drop that lasts is normal after 4 hours.
- Backoff on 429/5xx with jitter, for token requests too. `Retry-After` is followed up to 30 seconds. Bounded concurrency (e.g. 3 houses at once).
- Cadence (measured, see [discovery](../discovery.md#update-cadence-probe-watch-24h)): every house updates exactly hourly, all within ~30 s. Within a run, a house that answers 304 is retried every 1–2 min; after ~15 min the run logs a warning for it and exits. The schedule minute is a setting, not code; it has drifted (:30 → :32). Keep logging `Last-Modified` deltas so a cadence change is noticed.
- Health: the job's exit status and structured logs (per house: changed, 304, rows, errors). Cloud Monitoring alerts on a failed run and on stale data (`/status`).
