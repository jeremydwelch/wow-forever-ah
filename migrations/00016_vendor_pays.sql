-- What a vendor really pays for an item. The API's sell_price is wrong for some:
-- the tooltip in its preview has the price the game uses, and none at all if
-- vendors don't buy the item (docs/discovery.md, "Static data").

-- +goose Up
-- Without a preview, sell_price is the best we have.
ALTER TABLE catalog.items ADD COLUMN vendor_pays bigint NOT NULL GENERATED ALWAYS AS (
    CASE WHEN preview IS NULL OR preview = '{}' THEN sell_price
         ELSE COALESCE((preview -> 'sell_price' ->> 'value')::bigint, 0) END
) STORED;

-- +goose Down
ALTER TABLE catalog.items DROP COLUMN vendor_pays;
