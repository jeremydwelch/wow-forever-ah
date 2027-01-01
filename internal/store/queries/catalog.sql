-- Queries the catalog service (role ah_catalog) runs.

-- name: UnknownItemIDs :many
-- Item IDs that are on the AH now, used by a recipe or teach one, but neither
-- stored nor known to be missing. Lowest IDs first, so batches are stable.
-- teaching_items[n] teaches taught_recipes[n].
SELECT id::integer FROM (
    SELECT item_id AS id FROM raw.listing_versions WHERE valid_to_snapshot IS NULL
    UNION
    SELECT item_id FROM catalog.recipe_reagents
    UNION
    SELECT crafted_item_id FROM catalog.recipes WHERE crafted_item_id IS NOT NULL
    UNION
    SELECT t.item_id
    FROM (SELECT unnest(@teaching_items::integer[]) AS item_id, unnest(@taught_recipes::integer[]) AS recipe_id) t
    JOIN catalog.recipes r ON r.id = t.recipe_id
) seen
WHERE NOT EXISTS (SELECT 1 FROM catalog.items i WHERE i.id = seen.id)
  AND NOT EXISTS (SELECT 1 FROM catalog.missing_items m WHERE m.id = seen.id)
ORDER BY id
LIMIT @max_ids;

-- name: MissingItemsDue :many
-- Missing items whose retry time has come, oldest retry first.
SELECT id FROM catalog.missing_items
WHERE retry_after <= @now
ORDER BY retry_after, id
LIMIT @max_ids;

-- name: StaleItemIDs :many
-- Stored items fetched before the newest build was first seen, or before
-- fetched_before, or before previews were kept. Lowest IDs first.
SELECT id FROM catalog.items
WHERE fetched_at < (SELECT max(first_seen) FROM catalog.builds)
   OR fetched_at < @fetched_before
   OR preview IS NULL
ORDER BY id
LIMIT @max_ids;

-- name: UpsertItem :exec
INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level,
                           required_level, is_stackable, sell_price, purchase_price, purchase_quantity, icon_url,
                           source_namespace, static_build, fetched_at, preview)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name, quality = EXCLUDED.quality, item_class_id = EXCLUDED.item_class_id,
    item_class = EXCLUDED.item_class, item_subclass_id = EXCLUDED.item_subclass_id,
    item_subclass = EXCLUDED.item_subclass, item_level = EXCLUDED.item_level,
    required_level = EXCLUDED.required_level, is_stackable = EXCLUDED.is_stackable,
    sell_price = EXCLUDED.sell_price, purchase_price = EXCLUDED.purchase_price,
    purchase_quantity = EXCLUDED.purchase_quantity, icon_url = EXCLUDED.icon_url,
    source_namespace = EXCLUDED.source_namespace, static_build = EXCLUDED.static_build,
    fetched_at = EXCLUDED.fetched_at, preview = EXCLUDED.preview;

-- name: DeleteMissingItem :exec
DELETE FROM catalog.missing_items WHERE id = $1;

-- name: DeleteItem :exec
DELETE FROM catalog.items WHERE id = $1;

-- name: UpsertMissingItem :exec
INSERT INTO catalog.missing_items (id, checked_at, retry_after)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE SET checked_at = EXCLUDED.checked_at, retry_after = EXCLUDED.retry_after;

-- name: InsertBuild :execrows
-- Returns 1 for a build not seen before, 0 otherwise.
INSERT INTO catalog.builds (build, first_seen) VALUES ($1, $2)
ON CONFLICT (build) DO NOTHING;

-- name: LatestBuild :one
-- No rows (pgx.ErrNoRows) before the first build is recorded.
SELECT build FROM catalog.builds ORDER BY first_seen DESC, build DESC LIMIT 1;

-- name: UpsertProfession :exec
INSERT INTO catalog.professions (id, name, type, static_build, fetched_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name, type = EXCLUDED.type, static_build = EXCLUDED.static_build, fetched_at = EXCLUDED.fetched_at;

-- name: UpsertSkillTier :exec
INSERT INTO catalog.skill_tiers (id, profession_id, name, min_skill, max_skill, static_build, fetched_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
    profession_id = EXCLUDED.profession_id, name = EXCLUDED.name, min_skill = EXCLUDED.min_skill,
    max_skill = EXCLUDED.max_skill, static_build = EXCLUDED.static_build, fetched_at = EXCLUDED.fetched_at;

-- name: UpsertRecipe :exec
INSERT INTO catalog.recipes (id, skill_tier_id, category, name, crafted_item_id, crafted_min, crafted_max,
                             static_build, fetched_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (id) DO UPDATE SET
    skill_tier_id = EXCLUDED.skill_tier_id, category = EXCLUDED.category, name = EXCLUDED.name,
    crafted_item_id = EXCLUDED.crafted_item_id, crafted_min = EXCLUDED.crafted_min,
    crafted_max = EXCLUDED.crafted_max, static_build = EXCLUDED.static_build, fetched_at = EXCLUDED.fetched_at;

-- name: DeleteRecipeReagents :exec
DELETE FROM catalog.recipe_reagents WHERE recipe_id = $1;

-- name: InsertRecipeReagent :exec
INSERT INTO catalog.recipe_reagents (recipe_id, item_id, quantity) VALUES ($1, $2, $3);

-- name: DeleteRecipesFetchedBefore :execrows
DELETE FROM catalog.recipes WHERE fetched_at < @fetched_before;

-- name: DeleteSkillTiersFetchedBefore :exec
DELETE FROM catalog.skill_tiers WHERE fetched_at < @fetched_before;

-- name: DeleteProfessionsFetchedBefore :exec
DELETE FROM catalog.professions WHERE fetched_at < @fetched_before;

-- name: RecipesSyncedAt :one
-- When build's last complete recipe walk started, NULL if it had none.
SELECT recipes_synced_at FROM catalog.builds WHERE build = $1;

-- name: MarkRecipesSynced :execrows
UPDATE catalog.builds SET recipes_synced_at = $2 WHERE build = $1;

-- name: TryLock :one
-- Session-level advisory lock: held until unlocked or the connection closes.
SELECT pg_try_advisory_lock(@key::bigint);

-- name: Unlock :one
SELECT pg_advisory_unlock(@key::bigint);
