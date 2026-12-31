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
-- A house's ok commodity snapshots, oldest first, each with the ok one before it:
-- the ones marked for a rebuild, or else the ones without a house_hours row. The
-- oldest has nothing to compare with, so it's left out.
SELECT id, fetched_at, s.observed_at::timestamptz AS observed_at,
       previous_id::bigint AS previous_id, previous_fetched_at::timestamptz AS previous_fetched_at
FROM (
    SELECT id, house_key, fetched_at, COALESCE(last_modified, fetched_at) AS observed_at,
           lag(id) OVER w AS previous_id, lag(fetched_at) OVER w AS previous_fetched_at
    FROM raw.snapshots r
    WHERE r.house_key = @house_key AND kind = 'c' AND status = 'ok'
    WINDOW w AS (ORDER BY fetched_at)
) s
LEFT JOIN derived.house_hours h USING (house_key, observed_at)
WHERE previous_id IS NOT NULL
  AND s.observed_at >= @since::timestamptz
  AND CASE WHEN @rebuild::boolean THEN h.analysis_version = 0 ELSE h.analysis_version IS NULL END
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
SELECT day, analysis_version FROM derived.house_days WHERE house_key = $1;

-- name: DeleteItemDays :exec
DELETE FROM derived.item_days WHERE house_key = $1 AND day = $2;

-- name: InsertItemDays :copyfrom
INSERT INTO derived.item_days (sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units, sold_prices,
                               sold_at_price, sell_hours_median, low, low_min, low_max, p10, p25, median, cost_10, cost_100, cost_1000, units, units_near_low,
                               units_new, day, item_id, listings, house_key, hours_listed, variant_key,
                               low_p25, low_p75, units_2pct, units_5pct, units_25pct, units_50pct, units_100pct,
                               units_largest, price_steps, units_undercut, hours_undercut,
                               low_00, low_06, low_12, low_18, sold_00, sold_06, sold_12, sold_18,
                               relisted_units, ending_codes, ending_units)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
        $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33, $34, $35,
        $36, $37, $38, $39, $40, $41, $42, $43, $44, $45, $46, $47, $48);

-- name: UpsertHouseDay :exec
INSERT INTO derived.house_days (house_key, day, regular_hours, commodity_hours, analysis_version, built_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (house_key, day) DO UPDATE
SET regular_hours = EXCLUDED.regular_hours, commodity_hours = EXCLUDED.commodity_hours,
    analysis_version = EXCLUDED.analysis_version, built_at = EXCLUDED.built_at;

-- name: MarkHours :execrows
UPDATE derived.house_hours SET analysis_version = 0
WHERE house_key = ANY(@house_keys::smallint[]) AND observed_at >= @from_time::timestamptz AND observed_at < @to_time::timestamptz;

-- name: MarkDays :execrows
UPDATE derived.house_days SET analysis_version = 0
WHERE house_key = ANY(@house_keys::smallint[]) AND day >= @from_day AND day < @to_day;

-- name: StaleMarketValues :many
-- The houses with a day built after their market values.
SELECT d.house_key FROM derived.house_days d
LEFT JOIN (SELECT house_key, max(computed_at) AS computed_at FROM derived.market_values GROUP BY house_key) m USING (house_key)
WHERE d.house_key = ANY(@house_keys::smallint[])
GROUP BY d.house_key, m.computed_at
HAVING m.computed_at IS NULL OR m.computed_at < max(d.built_at)
ORDER BY d.house_key;

-- name: MarketDays :many
-- A house's items on its last finished days. An item the catalog doesn't have yet
-- counts as stackable, which asks for more days with sales.
SELECT i.day, i.item_id, i.variant_key, i.low, i.hours_listed, i.sold_units, i.sold_prices, i.sold_at_price,
       COALESCE(c.is_stackable, true)::boolean AS stackable
FROM derived.item_days i
LEFT JOIN catalog.items c ON c.id = i.item_id
WHERE i.house_key = @house_key
  AND i.day > (SELECT max(d.day) FROM derived.house_days d WHERE d.house_key = @house_key) - @days::integer;

-- name: DeleteMarketValues :exec
DELETE FROM derived.market_values WHERE house_key = $1;

-- name: InsertMarketValues :copyfrom
INSERT INTO derived.market_values (sale_median, units_sold, low_median, computed_at, item_id, house_key, days_listed, variant_key,
                                   sales_days, buyer_prices, buyer_units, buyer_days)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: KeepWorth :exec
-- Copies a house's market values to worth_days under its last finished day, unless
-- that day was kept before: then these include a reprocessed day.
INSERT INTO derived.worth_days (sale_median, units_sold, day, item_id, house_key, variant_key)
SELECT m.sale_median, m.units_sold, d.day, m.item_id, m.house_key, m.variant_key
FROM derived.market_values m
JOIN (SELECT max(h.day) AS day FROM derived.house_days h WHERE h.house_key = @house_key) d ON d.day IS NOT NULL
WHERE m.house_key = @house_key AND m.sale_median IS NOT NULL
  AND NOT EXISTS (SELECT FROM derived.worth_days w WHERE w.house_key = @house_key AND w.day = d.day);

-- name: CraftRecipes :many
-- A row for each reagent of each recipe that makes an item. makes is the average
-- for the few recipes that make a random number, rounded down. vendor_price is
-- per unit, or 0 if vendors don't sell the reagent.
SELECT r.id, r.crafted_item_id::integer AS product_id, ((r.crafted_min + r.crafted_max) / 2)::bigint AS makes,
       g.item_id AS reagent_id, g.quantity,
       COALESCE(CASE WHEN g.item_id = ANY(@vendor_items::integer[])
                     THEN i.purchase_price / GREATEST(i.purchase_quantity, 1) END, 0)::bigint AS vendor_price
FROM catalog.recipes r
JOIN catalog.recipe_reagents g ON g.recipe_id = r.id
LEFT JOIN catalog.items i ON i.id = g.item_id
WHERE r.crafted_item_id IS NOT NULL
ORDER BY r.id, g.item_id;

-- name: PlainPrices :many
-- A house's current prices for some items, without the variants that have bonus stats.
SELECT item_id, observed_at, low, ladder_price, ladder_units FROM derived.item_now
WHERE house_key = @house_key AND variant_key = '' AND item_id = ANY(@item_ids::integer[]);

-- name: PlainWorth :many
SELECT item_id, sale_median, units_sold, sales_days, buyer_prices, buyer_units, buyer_days FROM derived.market_values
WHERE house_key = @house_key AND variant_key = '' AND item_id = ANY(@item_ids::integer[]);

-- name: DeleteCraftProfits :exec
DELETE FROM derived.craft_profits WHERE house_key = $1;

-- name: InsertCraftProfits :copyfrom
INSERT INTO derived.craft_profits (observed_at, sale_price, per_craft, per_day, recipe_id, crafts, house_key, asking, sells, sold_days, sales_days)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);
