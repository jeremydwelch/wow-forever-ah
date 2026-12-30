-- Record how listings ended, by price, age and duration, and which sales may be
-- relists. The codes are explained in docs/design/data-model.md.

-- +goose Up
ALTER TABLE derived.item_days
    ADD COLUMN relisted_units bigint, -- of sold_units, listed again at once for no more; NULL if not computed
    ADD COLUMN ending_codes   smallint[], -- outcome, price, age and duration, one digit each; NULL if nothing left
    ADD COLUMN ending_units   bigint[],   -- units that left with each code
    ADD CONSTRAINT item_days_relisted CHECK (relisted_units BETWEEN 0 AND sold_units),
    ADD CONSTRAINT item_days_endings
        CHECK ((ending_codes IS NULL) = (ending_units IS NULL)
               AND cardinality(ending_codes) = cardinality(ending_units));

-- +goose Down
ALTER TABLE derived.item_days
    DROP COLUMN relisted_units,
    DROP COLUMN ending_codes,
    DROP COLUMN ending_units;
