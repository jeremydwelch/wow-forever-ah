-- Record how deep each day's market was near the lowest price, and how much the
-- hourly low moved. See docs/design/data-model.md.

-- +goose Up
ALTER TABLE derived.item_days
    -- Quarter and three-quarter points of the hourly lows; low is their median.
    ADD COLUMN low_p25       bigint,
    ADD COLUMN low_p75       bigint,
    -- Medians of the day's hourly values. units_near_low is the 10% one. All but
    -- price_steps are NULL if no hour had two prices: they equal units_near_low.
    ADD COLUMN units_2pct    bigint, -- units priced within 2% of the lowest
    ADD COLUMN units_5pct    bigint,
    ADD COLUMN units_25pct   bigint,
    ADD COLUMN units_50pct   bigint,
    ADD COLUMN units_100pct  bigint,
    ADD COLUMN units_largest bigint, -- units at the price that has the most
    ADD COLUMN price_steps   integer CHECK (price_steps >= 0), -- different prices; NULL if not computed
    ADD CONSTRAINT item_days_low_spread
        CHECK (num_nulls(low_p25, low_p75) IN (0, 2)
               AND low_min <= low_p25 AND low_p25 <= low AND low <= low_p75 AND low_p75 <= low_max),
    ADD CONSTRAINT item_days_depth
        CHECK (num_nulls(units_2pct, units_5pct, units_25pct, units_50pct, units_100pct, units_largest) IN (0, 6)
               AND 0 <= units_2pct AND units_2pct <= units_5pct AND units_5pct <= units_near_low
               AND units_near_low <= units_25pct AND units_25pct <= units_50pct AND units_50pct <= units_100pct
               AND units_largest >= 0);

-- +goose Down
ALTER TABLE derived.item_days
    DROP COLUMN low_p25,
    DROP COLUMN low_p75,
    DROP COLUMN units_2pct,
    DROP COLUMN units_5pct,
    DROP COLUMN units_25pct,
    DROP COLUMN units_50pct,
    DROP COLUMN units_100pct,
    DROP COLUMN units_largest,
    DROP COLUMN price_steps;
