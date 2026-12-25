-- Queries against the derived schema, run by the analyzer (role ah_analyzer).

-- name: DeleteItemNow :exec
DELETE FROM derived.item_now WHERE house_key = $1;

-- name: InsertItemNow :copyfrom
INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units,
                              item_id, listings, house_key, variant_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- name: RetentionDays :one
-- No rows means no limit: the setting is missing or null.
SELECT (value #>> '{}')::integer AS days
FROM app.settings
WHERE key = @key AND value <> 'null';

-- name: PendingHours :many
-- A house's ok commodity snapshots without a house_hours row, oldest first, each
-- with the ok one before it. The oldest has nothing to compare with, so it's
-- left out.
SELECT id, fetched_at, observed_at::timestamptz AS observed_at,
       previous_id::bigint AS previous_id, previous_fetched_at::timestamptz AS previous_fetched_at
FROM (
    SELECT id, house_key, fetched_at, COALESCE(last_modified, fetched_at) AS observed_at,
           lag(id) OVER w AS previous_id, lag(fetched_at) OVER w AS previous_fetched_at
    FROM raw.snapshots r
    WHERE r.house_key = @house_key AND kind = 'c' AND status = 'ok'
    WINDOW w AS (ORDER BY fetched_at)
) s
WHERE previous_id IS NOT NULL
  AND observed_at >= @since::timestamptz
  AND NOT EXISTS (SELECT FROM derived.house_hours h WHERE h.house_key = s.house_key AND h.observed_at = s.observed_at)
ORDER BY fetched_at;

-- name: DeleteItemHours :exec
DELETE FROM derived.item_hours WHERE house_key = $1 AND observed_at = $2;

-- name: InsertItemHours :copyfrom
INSERT INTO derived.item_hours (observed_at, low, p10, p25, median, cost_10, cost_100, cost_1000, units, units_near_low,
                                units_new, item_id, listings, house_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: UpsertHouseHour :exec
INSERT INTO derived.house_hours (house_key, observed_at, snapshot_id, analysis_version)
VALUES ($1, $2, $3, $4)
ON CONFLICT (house_key, observed_at) DO UPDATE
SET snapshot_id = EXCLUDED.snapshot_id, analysis_version = EXCLUDED.analysis_version;

-- name: BuiltDays :many
SELECT day FROM derived.house_days WHERE house_key = $1;

-- name: DeleteItemDays :exec
DELETE FROM derived.item_days WHERE house_key = $1 AND day = $2;

-- name: InsertItemDays :copyfrom
-- The sales columns stay NULL: not computed.
INSERT INTO derived.item_days (low, low_min, low_max, p10, p25, median, cost_10, cost_100, cost_1000, units, units_near_low,
                               units_new, day, item_id, listings, house_key, hours_listed, variant_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18);

-- name: UpsertHouseDay :exec
INSERT INTO derived.house_days (house_key, day, regular_hours, commodity_hours, analysis_version, built_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (house_key, day) DO UPDATE
SET regular_hours = EXCLUDED.regular_hours, commodity_hours = EXCLUDED.commodity_hours,
    analysis_version = EXCLUDED.analysis_version, built_at = EXCLUDED.built_at;
