-- How many units an item sells on a dependable day, by price, to work out how many
-- one seller can expect to sell. See docs/design/analyzer.md#sales-a-day.

-- +goose Up
ALTER TABLE derived.market_values
    ADD COLUMN sales_days   smallint CHECK (sales_days BETWEEN 0 AND 14), -- the house's days with sales worked out; NULL if not computed
    ADD COLUMN buyer_prices bigint[],   -- highest first, from sale_median down; NULL if nothing sold or there are too few days
    ADD COLUMN buyer_units  bigint[],   -- sold at that price or more, on enough of the days
    ADD COLUMN buyer_days   smallint[], -- days with any sold at that price or more
    ADD CONSTRAINT market_values_buyers
        CHECK (num_nulls(buyer_prices, buyer_units, buyer_days) IN (0, 3)
               AND cardinality(buyer_prices) = cardinality(buyer_units)
               AND cardinality(buyer_prices) = cardinality(buyer_days));

-- +goose Down
ALTER TABLE derived.market_values
    DROP COLUMN sales_days,
    DROP COLUMN buyer_prices,
    DROP COLUMN buyer_units,
    DROP COLUMN buyer_days;
