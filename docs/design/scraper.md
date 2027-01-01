# Scraper (`cmd/scraper`)

Polls every auction house once and exits. API routes and quirks:
[discovery](../discovery.md).

- Token manager (refresh before expiry; one shared token).
- Every cycle: fetch `ruleset/2/auctions/index` → upsert `houses`. Then, for each house, GET regular + commodities **once** through ruleset 2, with `If-Modified-Since`. Skip on 304. Last, store each ruleset's name and status; if that fails, the run only logs a warning.
- Stream-decode the JSON (never hold the full payload as maps), diff against the house's open listing versions, then `COPY` new versions and close changed or vanished ones in one transaction. Set snapshot status. The scraper records facts only: no sold/expired guesses, no stats.
- Save the gzipped payload before parsing: a local directory in compose, in production a private Cloud Storage bucket mounted at the same path (lifecycle rule deletes after 7 days).
- **Runs as a job:** one pass over every house, then exit. Cloud Scheduler starts it at 20 past the hour, about 5 minutes after the houses update ([moving it](#moving-the-start-time)). `Last-Modified` per house comes from `raw.snapshots`, so nothing is lost between runs. Partitions are created at the start of each pass, retention runs at the end. An advisory lock makes an overlapping run exit at once.
- A listing sent twice in one payload is stored once, using the last entry, and counted as `duplicates` in the log.
- Validation: flag a snapshot as `suspect` if its row count drops sharply vs that house's recent median. The analyzer ignores suspect snapshots. The median covers the last 7 snapshots, suspect ones included, so a drop that lasts is normal after 4 hours.
- Backoff on 429/5xx with jitter, for token requests too. `Retry-After` is followed up to 30 seconds. Bounded concurrency (e.g. 3 houses at once).
- Cadence (measured, see [discovery](../discovery.md#update-cadence-probe-watch-24h)): every house updates exactly hourly, all within ~30 s. Within a run, a house that answers 304 is retried every 1–2 min; after ~15 min the run logs a warning for it and exits. The minute has drifted (:30 → :32 → :15). Keep logging `Last-Modified` deltas so a cadence change is noticed.
- Health: the job's exit status and structured logs (per house: changed, 304, rows, errors). Cloud Monitoring emails the owner when a run fails, when none has succeeded for 2.5 hours, and when a house the API lists hasn't updated for 12 hours (`stale` in the run's summary; at most one email a day). A house that the API stops listing isn't polled, so nothing is sent for it.

## Moving the start time

Blizzard's update minute drifts. A start before it still works if the update comes within
15 minutes; a start long after it only makes prices older.

1. Find the minute. `last_modified` in these warnings is the update before the one that
   was late, and updates are an hour apart:

   ```sh
   gcloud logging read 'resource.labels.job_name="scraper" "update is late"' \
     --project "$PROJECT_ID" --freshness 1d --limit 5 --format 'value(jsonPayload.last_modified)'
   ```

   No output means no update was late.
2. Set the default of `scrape_minute` in `deploy/terraform/prod/variables.tf` to about 5
   minutes after it. The analyzer's start and the alert text follow.
3. Merge, and approve the Terraform step of the release.
