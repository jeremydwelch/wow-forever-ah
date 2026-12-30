-- What each recipe earns in each house. See docs/design/data-model.md.

-- +goose Up
-- Rewritten each run, like item_now. A recipe has no row where its cost or its
-- product's price isn't known. Money is in copper, without the deposit.
CREATE TABLE derived.craft_profits (
    observed_at timestamptz NOT NULL, -- of the prices used, as in item_now
    sale_price  bigint   NOT NULL,    -- expected per unit, before the cut
    per_craft   bigint   NOT NULL,    -- for the first craft; negative is a loss
    per_day     bigint,               -- for one crafter's share of a day's sales; NULL if sales weren't computed
    recipe_id   integer  NOT NULL,
    crafts      integer  NOT NULL CHECK (crafts >= 0), -- how many in a row each earn something; counting stops at 1000
    house_key   smallint NOT NULL,
    asking      boolean  NOT NULL,    -- nothing sold, so sale_price is only what sellers ask
    PRIMARY KEY (house_key, recipe_id)
);

-- +goose Down
DROP TABLE derived.craft_profits;
