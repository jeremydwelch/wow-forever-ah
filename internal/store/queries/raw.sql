-- Queries against the raw schema. The analyzer (role ah_analyzer) runs HouseKeys,
-- HouseKey, LatestSnapshots, SnapshotListings, UsableSnapshots and
-- ListingVersions; the scraper (role ah_scraper) runs the rest.

-- name: UpsertRuleset :exec
INSERT INTO raw.rulesets (region, ruleset_id, name, status, fetched_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (region, ruleset_id) DO UPDATE
SET name = EXCLUDED.name, status = EXCLUDED.status, fetched_at = EXCLUDED.fetched_at;

-- name: UpsertHouse :one
INSERT INTO raw.houses (region, house_id, api_name, faction, first_seen, last_seen)
VALUES (@region, @house_id, @api_name, @faction, @seen_at, @seen_at)
ON CONFLICT (region, house_id) DO UPDATE
SET api_name = EXCLUDED.api_name, faction = EXCLUDED.faction, last_seen = EXCLUDED.last_seen
RETURNING house_key;

-- name: OpenListings :many
SELECT listing_id, item_id, bonus_lists, quantity, unit_price, buyout, bid, time_left, extra
FROM raw.listing_versions
WHERE house_key = $1 AND kind = $2 AND valid_to_snapshot IS NULL;

-- name: HouseKeys :many
SELECT house_key FROM raw.houses WHERE region = $1 ORDER BY house_key;

-- name: HouseKey :one
SELECT house_key FROM raw.houses WHERE region = $1 AND house_id = $2;

-- name: LatestSnapshots :many
-- A house's newest usable snapshot of each kind. An empty one counts: the house
-- really had no listings, or it would be suspect.
SELECT DISTINCT ON (kind) id, kind, fetched_at, COALESCE(last_modified, fetched_at)::timestamptz AS observed_at
FROM raw.snapshots
WHERE house_key = $1 AND status <> 'suspect'
ORDER BY kind, fetched_at DESC;

-- name: SnapshotListings :many
-- The listings in one snapshot. Only versions that started between since and the
-- snapshot's own fetched_at are read, so other days' partitions are skipped.
-- Versions still open come from their own small index. Closed ones mean reading
-- days of history, so that half is skipped for a house's newest snapshot: nothing
-- can have closed after it.
SELECT o.listing_id, o.item_id, o.bonus_lists, o.quantity, o.unit_price, o.buyout, o.bid, o.time_left, o.extra
FROM raw.listing_versions o
WHERE o.house_key = @house_key AND o.kind = @kind
  AND o.observed_from >= @since::timestamptz AND o.observed_from <= @fetched_at::timestamptz
  AND o.valid_from_snapshot <= @snapshot_id::bigint
  AND o.valid_to_snapshot IS NULL
UNION ALL
SELECT v.listing_id, v.item_id, v.bonus_lists, v.quantity, v.unit_price, v.buyout, v.bid, v.time_left, v.extra
FROM raw.listing_versions v
WHERE v.house_key = @house_key AND v.kind = @kind
  AND v.observed_from >= @since::timestamptz AND v.observed_from <= @fetched_at::timestamptz
  AND v.valid_from_snapshot <= @snapshot_id::bigint
  AND v.valid_to_snapshot > @snapshot_id::bigint
  AND EXISTS (
      SELECT 1 FROM raw.snapshots newer
      WHERE newer.house_key = @house_key AND newer.kind = @kind AND newer.id > @snapshot_id::bigint
  );

-- name: UsableSnapshots :many
-- A house's ok snapshots observed at or after since, oldest first.
SELECT id, kind, fetched_at, COALESCE(last_modified, fetched_at)::timestamptz AS observed_at
FROM raw.snapshots
WHERE house_key = @house_key AND status = 'ok' AND COALESCE(last_modified, fetched_at) >= @since::timestamptz
ORDER BY fetched_at, id;

-- name: ListingVersions :many
-- Every listing version that was open in some snapshot from first to last. The
-- times skip other days' partitions, as in SnapshotListings.
SELECT listing_id, item_id, bonus_lists, quantity, unit_price, buyout, valid_from_snapshot, valid_to_snapshot
FROM raw.listing_versions
WHERE house_key = @house_key AND kind = @kind
  AND observed_from >= @since::timestamptz AND observed_from <= @until::timestamptz
  AND valid_from_snapshot <= @last_id::bigint
  AND (valid_to_snapshot IS NULL OR valid_to_snapshot > @first_id::bigint);

-- name: RecentRowCounts :many
-- Row counts of the latest snapshots, newest first, for the suspect check.
-- Suspect ones count too, so a lasting drop becomes the new normal.
SELECT row_count
FROM raw.snapshots
WHERE house_key = $1 AND kind = $2
ORDER BY fetched_at DESC
LIMIT $3;

-- name: LatestLastModified :one
-- The newest Last-Modified seen for a house and kind, to send
-- If-Modified-Since after a restart.
-- No rows (pgx.ErrNoRows) for a house never fetched.
SELECT last_modified
FROM raw.snapshots
WHERE house_key = $1 AND kind = $2 AND last_modified IS NOT NULL
ORDER BY last_modified DESC
LIMIT 1;

-- name: InsertSnapshot :one
INSERT INTO raw.snapshots (house_key, kind, fetched_via_ruleset, fetched_at, last_modified, row_count, payload_sha256, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id;

-- name: InsertListingVersions :copyfrom
INSERT INTO raw.listing_versions (house_key, kind, listing_id, item_id, bonus_lists, quantity, unit_price, buyout, bid,
                                  time_left, extra, valid_from_snapshot, observed_from)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: CloseListingVersions :execrows
UPDATE raw.listing_versions
SET valid_to_snapshot = @snapshot_id::bigint, observed_to = @observed_at::timestamptz
WHERE house_key = @house_key AND kind = @kind
  AND listing_id = ANY(@listing_ids::bigint[])
  AND valid_to_snapshot IS NULL;

-- name: NotifySnapshotIngested :exec
-- Delivered when the transaction commits.
SELECT pg_notify('snapshot_ingested', @payload::text);
