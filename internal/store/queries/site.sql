-- Queries the website's API (role ah_api) runs. They only read.

-- name: SiteHouses :many
-- Houses that have had listings. Three have always been empty.
SELECT h.house_id, h.faction, r.ruleset_id
FROM raw.houses h
LEFT JOIN app.house_rulesets r USING (region, house_id)
WHERE h.region = @region
  AND EXISTS (SELECT 1 FROM raw.snapshots s WHERE s.house_key = h.house_key AND s.status = 'ok')
ORDER BY h.house_id;

-- name: SiteHouseKey :one
SELECT house_key FROM raw.houses WHERE region = @region AND house_id = @house_id;

-- name: SearchItems :many
-- Items with the text in their name that this house has now, or had on a
-- finished day. An exact name comes first, then what has the most listings.
-- low is -1 for no price, because sqlc can't tell that it may be NULL.
SELECT i.id, i.name, i.quality, i.icon_url,
       COALESCE(n.low, -1)::bigint AS low, COALESCE(n.units, 0)::bigint AS units
FROM catalog.items i
CROSS JOIN LATERAL (
    SELECT min(c.low) AS low, sum(c.units) AS units, sum(c.listings) AS listings
    FROM derived.item_now c WHERE c.item_id = i.id AND c.house_key = @house_key
) n
WHERE position(lower(@text::text) IN lower(i.name)) > 0
  AND (n.units IS NOT NULL
       OR EXISTS (SELECT 1 FROM derived.item_days d WHERE d.house_key = @house_key AND d.item_id = i.id))
ORDER BY lower(i.name) = lower(@text::text) DESC, n.listings DESC NULLS LAST, i.name, i.id
LIMIT @max_items;

-- name: SiteDays :many
-- The finished days a house has data for.
SELECT day, regular_hours FROM derived.house_days
WHERE house_key = @house_key AND day >= @since
ORDER BY day;

-- name: DailyLows :many
-- Each item's lowest price per day, across its variants.
SELECT item_id, day, min(low)::bigint AS low FROM derived.item_days
WHERE house_key = @house_key AND item_id = ANY(@item_ids::integer[]) AND day >= @since
GROUP BY item_id, day
HAVING min(low) IS NOT NULL;

-- name: SiteItem :one
SELECT id, name, quality, icon_url, item_class, item_level, required_level
FROM catalog.items WHERE id = $1;

-- name: ItemVariantsNow :many
SELECT variant_key, observed_at, low, median, units, listings, ladder_price, ladder_units
FROM derived.item_now WHERE item_id = @item_id AND house_key = @house_key;

-- name: ItemDays :many
SELECT variant_key, day, low, units FROM derived.item_days
WHERE house_key = @house_key AND item_id = @item_id AND day >= @since
ORDER BY variant_key, day;

-- name: IsHourly :one
-- Whether the house has hourly history for this item, which only commodities get.
SELECT EXISTS (SELECT 1 FROM derived.item_hours WHERE house_key = @house_key AND item_id = @item_id);

-- name: ItemHours :many
-- A row for every hour with data. 0 units means none were listed.
SELECT h.observed_at, i.low, COALESCE(i.units, 0)::bigint AS units
FROM derived.house_hours h
LEFT JOIN derived.item_hours i
       ON i.house_key = h.house_key AND i.observed_at = h.observed_at AND i.item_id = @item_id
WHERE h.house_key = @house_key
ORDER BY h.observed_at;

-- name: LastHour :one
-- When the house's newest analyzed hour was observed.
SELECT observed_at FROM derived.house_hours WHERE house_key = $1 ORDER BY observed_at DESC LIMIT 1;

-- name: ItemWorth :many
-- What each variant is worth. units_sold is NULL if sales weren't worked out.
SELECT variant_key, sale_median, units_sold
FROM derived.market_values WHERE item_id = @item_id AND house_key = @house_key;
