-- Remembers which builds have had a complete recipe walk, so the catalog
-- job walks recipes once per build (and again only if a walk failed).

-- +goose Up
ALTER TABLE catalog.builds ADD COLUMN recipes_synced_at timestamptz;

-- +goose Down
ALTER TABLE catalog.builds DROP COLUMN recipes_synced_at;
