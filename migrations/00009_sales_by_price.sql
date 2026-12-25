-- Store each day's sales by price, and make market_values about sales.
-- See docs/design/data-model.md.
--
-- Daily medians can't be combined into a 14-day one; units sold at each price
-- can. The median, average and gold total all follow from them.

-- +goose Up
-- Dropping a column also drops the checks that use it.
ALTER TABLE derived.item_days
    DROP COLUMN sold_value,
    DROP COLUMN sold_value_sq,
    DROP COLUMN sold_median,
    ADD COLUMN sold_prices   bigint[], -- each price something sold at, lowest first; NULL if nothing sold
    ADD COLUMN sold_at_price bigint[], -- units sold at each of those prices; they add up to sold_units
    ADD CONSTRAINT item_days_sales_together
        CHECK (num_nulls(sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units) IN (0, 5)),
    ADD CONSTRAINT item_days_sold_prices
        CHECK ((coalesce(sold_units, 0) > 0) = (sold_prices IS NOT NULL)
               AND (sold_prices IS NULL) = (sold_at_price IS NULL)
               AND cardinality(sold_prices) = cardinality(sold_at_price));

-- Summary of the last 14 finished days. Nothing has written to it yet.
DROP TABLE derived.market_values;
CREATE TABLE derived.market_values (
    sale_median bigint,               -- what the item is worth; NULL if nothing sold
    units_sold  bigint      CHECK (units_sold >= 0), -- under 5: low confidence. NULL if not computed
    low_median  bigint,               -- median of item_days.low: what it's usually listed at
    computed_at timestamptz NOT NULL,
    item_id     integer     NOT NULL,
    house_key   smallint    NOT NULL,
    days_listed smallint    NOT NULL CHECK (days_listed BETWEEN 0 AND 14),
    variant_key text        NOT NULL,
    PRIMARY KEY (item_id, house_key, variant_key),
    CHECK ((coalesce(units_sold, 0) > 0) = (sale_median IS NOT NULL))
);

-- +goose Down
DROP TABLE derived.market_values;
CREATE TABLE derived.market_values (
    value       bigint      NOT NULL,
    computed_at timestamptz NOT NULL,
    item_id     integer     NOT NULL,
    house_key   smallint    NOT NULL,
    days_used   smallint    NOT NULL CHECK (days_used BETWEEN 1 AND 14),
    variant_key text        NOT NULL,
    PRIMARY KEY (item_id, house_key, variant_key)
);
-- Sales go back to "not computed": the dropped columns can't be filled in here.
UPDATE derived.item_days
SET sold_units = NULL, sold_sure_units = NULL, unsold_units = NULL, unsold_value = NULL, unknown_units = NULL,
    sold_prices = NULL, sold_at_price = NULL
WHERE sold_units IS NOT NULL;
ALTER TABLE derived.item_days
    DROP CONSTRAINT item_days_sales_together,
    DROP COLUMN sold_prices,
    DROP COLUMN sold_at_price,
    ADD COLUMN sold_value    bigint CHECK (sold_value >= 0),
    ADD COLUMN sold_value_sq double precision,
    ADD COLUMN sold_median   bigint,
    ADD CHECK (num_nulls(sold_units, sold_sure_units, sold_value, sold_value_sq, unsold_units, unsold_value, unknown_units) IN (0, 7));
