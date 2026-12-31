-- How many of a recipe's product one seller can expect to sell in a day. See
-- docs/design/analyzer.md#sales-a-day.

-- +goose Up
ALTER TABLE derived.craft_profits
    ADD COLUMN sells      bigint   CHECK (sells >= 0),     -- units a day at sale_price; NULL if there are too few days of sales
    ADD COLUMN sold_days  smallint CHECK (sold_days >= 0), -- days any sold at sale_price or more; NULL like sells
    ADD COLUMN sales_days smallint CHECK (sales_days >= sold_days); -- out of this many; NULL like sells

-- +goose Down
ALTER TABLE derived.craft_profits
    DROP COLUMN sells,
    DROP COLUMN sold_days,
    DROP COLUMN sales_days;
