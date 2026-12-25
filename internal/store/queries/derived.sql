-- Queries against the derived schema, run by the analyzer (role ah_analyzer).

-- name: DeleteItemNow :exec
DELETE FROM derived.item_now WHERE house_key = $1;

-- name: InsertItemNow :copyfrom
INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units,
                              item_id, listings, house_key, variant_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);
