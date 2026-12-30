-- Record how much was listed below the lowest price, and each day in four
-- 6-hour blocks. See docs/design/data-model.md.

-- +goose Up
ALTER TABLE derived.item_days
    -- Day totals.
    ADD COLUMN units_undercut bigint, -- newly listed below the previous hour's lowest price; NULL if not computed
    ADD COLUMN hours_undercut smallint, -- hours in which that happened
    -- By 6 hours of the local day, named after the hour each block starts.
    ADD COLUMN low_00  bigint, -- median of the block's hourly lows; NULL without a price
    ADD COLUMN low_06  bigint,
    ADD COLUMN low_12  bigint,
    ADD COLUMN low_18  bigint,
    ADD COLUMN sold_00 bigint CHECK (sold_00 > 0), -- units sold; NULL if none
    ADD COLUMN sold_06 bigint CHECK (sold_06 > 0),
    ADD COLUMN sold_12 bigint CHECK (sold_12 > 0),
    ADD COLUMN sold_18 bigint CHECK (sold_18 > 0),
    ADD CONSTRAINT item_days_undercut
        CHECK (num_nulls(units_undercut, hours_undercut) IN (0, 2)
               AND units_undercut BETWEEN 0 AND units_new
               AND hours_undercut BETWEEN 0 AND hours_listed
               AND (units_undercut > 0) = (hours_undercut > 0)),
    ADD CONSTRAINT item_days_sold_blocks
        CHECK (num_nonnulls(sold_00, sold_06, sold_12, sold_18) = 0
               OR coalesce(sold_00, 0) + coalesce(sold_06, 0) + coalesce(sold_12, 0) + coalesce(sold_18, 0) = sold_units);

-- +goose Down
ALTER TABLE derived.item_days
    DROP COLUMN units_undercut,
    DROP COLUMN hours_undercut,
    DROP COLUMN low_00,
    DROP COLUMN low_06,
    DROP COLUMN low_12,
    DROP COLUMN low_18,
    DROP COLUMN sold_00,
    DROP COLUMN sold_06,
    DROP COLUMN sold_12,
    DROP COLUMN sold_18;
