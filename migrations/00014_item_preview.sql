-- Keeps the item document's preview_item: what the game's tooltip shows
-- (stats, armor, effects, set bonuses).

-- +goose Up
-- NULL means fetched before this column existed, which makes the item due.
-- '{}' means the API sent no preview.
ALTER TABLE catalog.items ADD COLUMN preview jsonb;

-- +goose Down
ALTER TABLE catalog.items DROP COLUMN preview;
