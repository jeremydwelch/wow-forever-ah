-- Queries the website's API (role ah_api) runs. They only read.

-- name: SiteHouses :many
-- Houses that have had listings. Three have always been empty.
SELECT h.house_id, h.faction, r.ruleset_id
FROM raw.houses h
LEFT JOIN app.house_rulesets r USING (region, house_id)
WHERE h.region = @region
  AND EXISTS (SELECT 1 FROM raw.snapshots s WHERE s.house_key = h.house_key AND s.status = 'ok')
ORDER BY h.house_id;

-- name: HouseUpdates :many
-- When each house's current prices were seen. A house with nothing listed has no row.
SELECT h.house_id, max(n.observed_at)::timestamptz AS updated_at
FROM derived.item_now n
JOIN raw.houses h USING (house_key)
WHERE h.region = @region
GROUP BY h.house_id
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
SELECT id, name, quality, icon_url, item_class, item_level, required_level, vendor_pays
FROM catalog.items WHERE id = $1;

-- name: GearUsedIn :many
-- What recipes make from a weapon or armor (classes 2 and 4). Nothing for other
-- items: cloth is in hundreds of recipes, and its page doesn't list them this way.
SELECT DISTINCT p.id, p.name, p.quality, p.icon_url
FROM catalog.items i
JOIN catalog.recipe_reagents g ON g.item_id = i.id
JOIN catalog.recipes r ON r.id = g.recipe_id
JOIN catalog.items p ON p.id = r.crafted_item_id
WHERE i.id = @item_id AND i.item_class_id IN (2, 4)
ORDER BY p.name, p.id;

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

-- name: ItemSales :many
-- What sold and was newly listed since a day, by variant, and how many finished days
-- that covers. A day counts if the house has data for the item's kind of listings,
-- whether or not the item was listed. analysis_version 1 had no sales.
WITH d AS (
    SELECT h.day FROM derived.house_days h
    WHERE h.house_key = @house_key AND h.day >= @since AND h.analysis_version <> 1
      AND CASE WHEN @commodity::boolean THEN h.commodity_hours ELSE h.regular_hours END > 0
)
SELECT i.variant_key, (SELECT count(*) FROM d) AS days,
       COALESCE(sum(i.sold_units), 0)::bigint AS sold,
       COALESCE(sum(i.unknown_units), 0)::bigint AS unknown,
       sum(i.units_new)::bigint AS added
FROM derived.item_days i
JOIN d ON d.day = i.day
WHERE i.house_key = @house_key AND i.item_id = @item_id AND i.day >= @since
GROUP BY i.variant_key;

-- name: VendorDeals :many
-- What this house lists for at least min_profit copper per unit less than a
-- vendor pays, with the most to gain first. units and cost cover only the units
-- that are cheap enough. The ladder ends at the 50 cheapest prices.
SELECT i.id, i.name, i.quality, i.icon_url, i.vendor_pays, n.variant_key, n.observed_at,
       n.ladder_price[1]::bigint AS low, d.units::bigint AS units, d.cost::bigint AS cost
FROM derived.item_now n
JOIN catalog.items i ON i.id = n.item_id
CROSS JOIN LATERAL (
    SELECT sum(l.units) AS units, sum(l.units * l.price) AS cost
    FROM (SELECT unnest(n.ladder_price) AS price, unnest(n.ladder_units) AS units) l
    WHERE l.price <= i.vendor_pays - @min_profit::bigint
) d
WHERE n.house_key = @house_key AND n.low <= i.vendor_pays - @min_profit::bigint
ORDER BY d.units * i.vendor_pays - d.cost DESC, i.name, n.variant_key
LIMIT @max_deals;

-- name: FlipCandidates :many
-- What a house lists for less than it's worth, with what analysis.FlipOf needs.
SELECT i.id, i.name, i.quality, i.icon_url, i.sell_price, i.is_stackable, n.variant_key, n.observed_at,
       n.ladder_price, n.ladder_units, m.sale_median, m.sales_days, m.buyer_prices, m.buyer_units, m.buyer_days
FROM derived.item_now n
JOIN derived.market_values m USING (item_id, house_key, variant_key)
JOIN catalog.items i ON i.id = n.item_id
WHERE n.house_key = @house_key AND m.house_key = @house_key
  AND n.low < m.sale_median AND m.buyer_prices IS NOT NULL;

-- name: ItemPreview :one
-- What the tooltip is made from, and whether any listing has bonus stats,
-- which the preview doesn't include.
SELECT COALESCE(i.preview, '{}')::jsonb AS preview,
       EXISTS (SELECT 1 FROM derived.item_now n WHERE n.item_id = i.id AND n.variant_key <> '') AS bonus_stats
FROM catalog.items i WHERE i.id = $1;

-- name: Professions :many
-- Professions with a recipe that makes an item.
SELECT p.id, p.name, count(*) AS recipes
FROM catalog.professions p
JOIN catalog.skill_tiers t ON t.profession_id = p.id
JOIN catalog.recipes r ON r.skill_tier_id = t.id
WHERE r.crafted_item_id IS NOT NULL
GROUP BY p.id, p.name
ORDER BY p.name, p.id;

-- name: SiteCrafts :many
-- What a profession's recipes earn in a house, most profit a day first. What may not
-- sell in a day comes last, by the profit on one craft and how often it sold. An item
-- the catalog doesn't have yet counts as stackable, as in MarketDays. makes is
-- the average for a recipe that makes a random number, as in CraftRecipes. A
-- product the catalog doesn't have yet is named after its recipe.
SELECT p.recipe_id, p.observed_at, p.sale_price, p.asking, p.per_craft, p.crafts, p.per_day,
       p.sells, p.sold_days, p.sales_days, COALESCE(i.is_stackable, true)::boolean AS stackable,
       r.crafted_item_id::integer AS product_id,
       ((r.crafted_min + r.crafted_max) / 2)::bigint AS makes,
       (r.crafted_min <> r.crafted_max)::boolean AS makes_varies,
       COALESCE(i.name, r.name)::text AS name, COALESCE(i.quality, 'COMMON')::text AS quality, i.icon_url
FROM derived.craft_profits p
JOIN catalog.recipes r ON r.id = p.recipe_id
JOIN catalog.skill_tiers t ON t.id = r.skill_tier_id
LEFT JOIN catalog.items i ON i.id = r.crafted_item_id
WHERE p.house_key = @house_key AND t.profession_id = @profession_id AND r.crafted_item_id IS NOT NULL
ORDER BY CASE WHEN p.sells > 0 THEN 0 WHEN p.sells IS NULL THEN 1 ELSE 2 END,
         p.per_day DESC, p.per_craft * p.sold_days DESC, p.per_craft DESC, r.name, p.recipe_id;

-- name: SiteReagents :many
-- What some recipes use. vendor_price is as in CraftRecipes.
SELECT g.recipe_id, g.item_id, g.quantity,
       COALESCE(i.name, 'Item ' || g.item_id)::text AS name, COALESCE(i.quality, 'COMMON')::text AS quality, i.icon_url,
       COALESCE(CASE WHEN g.item_id = ANY(@vendor_items::integer[])
                     THEN i.purchase_price / GREATEST(i.purchase_quantity, 1) END, 0)::bigint AS vendor_price
FROM catalog.recipe_reagents g
LEFT JOIN catalog.items i ON i.id = g.item_id
WHERE g.recipe_id = ANY(@recipe_ids::integer[])
ORDER BY g.recipe_id, g.item_id;

-- name: RecipesMaking :many
-- The recipes that make an item, without any that need the item itself. makes is
-- as in SiteCrafts.
SELECT r.id, p.name AS profession, ((r.crafted_min + r.crafted_max) / 2)::bigint AS makes,
       (r.crafted_min <> r.crafted_max)::boolean AS makes_varies
FROM catalog.recipes r
JOIN catalog.skill_tiers t ON t.id = r.skill_tier_id
JOIN catalog.professions p ON p.id = t.profession_id
WHERE r.crafted_item_id = @item_id::integer
  AND NOT EXISTS (SELECT FROM catalog.recipe_reagents g WHERE g.recipe_id = r.id AND g.item_id = r.crafted_item_id)
ORDER BY r.id;

-- name: RecipesTaught :many
-- Some recipes and what they make. product_id is null if the recipe makes no item,
-- as with most enchants, or one the catalog doesn't have. makes is as in SiteCrafts.
SELECT r.id, p.name AS profession, COALESCE((r.crafted_min + r.crafted_max) / 2, 1)::bigint AS makes,
       COALESCE(r.crafted_min <> r.crafted_max, false)::boolean AS makes_varies, r.name,
       i.id AS product_id, COALESCE(i.name, '')::text AS product_name, COALESCE(i.quality, '')::text AS quality, i.icon_url
FROM catalog.recipes r
JOIN catalog.skill_tiers t ON t.id = r.skill_tier_id
JOIN catalog.professions p ON p.id = t.profession_id
LEFT JOIN catalog.items i ON i.id = r.crafted_item_id
WHERE r.id = ANY(@recipe_ids::integer[])
ORDER BY r.id;

-- name: ItemBases :many
-- What every view of an item shows, for some items.
SELECT id, name, quality, icon_url FROM catalog.items WHERE id = ANY(@item_ids::integer[]) ORDER BY id;

-- name: VendorPrice :one
-- What a vendor asks for one, or 0 if vendors don't sell it.
SELECT COALESCE(CASE WHEN id = ANY(@vendor_items::integer[])
                     THEN purchase_price / GREATEST(purchase_quantity, 1) END, 0)::bigint AS vendor_price
FROM catalog.items WHERE id = @item_id;

-- name: RecipesFrom :many
-- A row for each reagent of each recipe that uses an item, or something made from
-- it in any number of steps, leaving out some professions. makes is as in SiteCrafts.
WITH RECURSIVE made (item_id) AS (
    SELECT @item_id::integer
    UNION -- not UNION ALL: some recipes go in circles
    SELECT r.crafted_item_id
    FROM made m
    JOIN catalog.recipe_reagents g ON g.item_id = m.item_id
    JOIN catalog.recipes r ON r.id = g.recipe_id
    JOIN catalog.skill_tiers t ON t.id = r.skill_tier_id
    WHERE r.crafted_item_id IS NOT NULL AND (t.profession_id = ANY(@without::integer[])) IS NOT TRUE -- none if NULL
)
SELECT r.id, p.name AS profession, r.crafted_item_id::integer AS product_id,
       ((r.crafted_min + r.crafted_max) / 2)::bigint AS makes, (r.crafted_min <> r.crafted_max)::boolean AS makes_varies,
       g.item_id AS reagent_id, g.quantity
FROM catalog.recipes r
JOIN catalog.skill_tiers t ON t.id = r.skill_tier_id
JOIN catalog.professions p ON p.id = t.profession_id
JOIN catalog.recipe_reagents g ON g.recipe_id = r.id
WHERE r.crafted_item_id IS NOT NULL AND (t.profession_id = ANY(@without::integer[])) IS NOT TRUE
  AND r.id IN (SELECT u.recipe_id FROM catalog.recipe_reagents u JOIN made m ON m.item_id = u.item_id)
ORDER BY r.id, g.item_id;

-- name: VendorPrices :many
-- Some items, with what vendors pay for one (0 if they don't buy it) and ask for
-- one (0 if they don't sell it).
SELECT id, name, quality, icon_url, vendor_pays, is_stackable,
       COALESCE(CASE WHEN id = ANY(@vendor_items::integer[])
                     THEN purchase_price / GREATEST(purchase_quantity, 1) END, 0)::bigint AS vendor_price
FROM catalog.items WHERE id = ANY(@item_ids::integer[]);

-- name: HouseFaction :one
SELECT COALESCE(faction, '')::text AS faction FROM raw.houses WHERE house_key = $1;
