-- Analyzer v1: the derived tables, and the functions that create and drop
-- their partitions. What each table is for: docs/design/data-model.md.
--
-- Prices are copper per unit. A price is NULL when nothing listed has a
-- buyout. Sales columns are NULL until the analyzer computes sales, so
-- "not computed" never looks like "none sold".
-- Privileges come from the defaults in 00001, except where changed below.

-- +goose Up

-- Every item in its house's latest hour. Rewritten each run.
CREATE TABLE derived.item_now (
    observed_at    timestamptz NOT NULL, -- the snapshot's last_modified, or fetched_at without one
    low            bigint,
    p10            bigint,
    p25            bigint,
    median         bigint,
    units          bigint   NOT NULL CHECK (units >= 0),
    units_near_low bigint   NOT NULL CHECK (units_near_low BETWEEN 0 AND units), -- within 10% of low
    ladder_price   bigint[] NOT NULL, -- the cheapest price steps, lowest first
    ladder_units   bigint[] NOT NULL, -- units for sale at each step
    item_id        integer  NOT NULL,
    listings       integer  NOT NULL CHECK (listings >= 0),
    house_key      smallint NOT NULL,
    variant_key    text     NOT NULL, -- bonus lists, sorted and joined with commas; '' for none
    PRIMARY KEY (item_id, house_key, variant_key),
    CHECK (num_nulls(low, p10, p25, median) IN (0, 4)),
    CHECK (low <= p10 AND p10 <= p25 AND p25 <= median),
    CHECK (cardinality(ladder_price) = cardinality(ladder_units) AND cardinality(ladder_price) <= 50)
);

-- Commodities, one row per hour. Partitioned by UTC day.
CREATE TABLE derived.item_hours (
    observed_at    timestamptz NOT NULL, -- as in item_now
    low            bigint,
    p10            bigint,
    p25            bigint,
    median         bigint,
    cost_10        bigint,          -- average price when buying the 10 cheapest; NULL if fewer are listed
    cost_100       bigint,
    cost_1000      bigint,
    units          bigint   NOT NULL CHECK (units >= 0), -- 0 if it just sold out
    units_near_low bigint   NOT NULL CHECK (units_near_low BETWEEN 0 AND units),
    units_new      bigint   NOT NULL CHECK (units_new >= 0), -- listed since the previous ok snapshot
    sold_units     bigint   CHECK (sold_units >= 0),
    sold_value     bigint   CHECK (sold_value >= 0),         -- sum of units * price
    unsold_units   bigint   CHECK (unsold_units >= 0),
    unknown_units  bigint   CHECK (unknown_units >= 0),
    item_id        integer  NOT NULL,
    listings       integer  NOT NULL CHECK (listings >= 0),
    house_key      smallint NOT NULL,
    PRIMARY KEY (house_key, item_id, observed_at), -- in this order for an item's history
    CHECK (num_nulls(low, p10, p25, median) IN (0, 4)),
    CHECK (low <= p10 AND p10 <= p25 AND p25 <= median),
    CHECK (num_nulls(sold_units, sold_value, unsold_units, unknown_units) IN (0, 4))
) PARTITION BY RANGE (observed_at);

-- Every item, one row per local day (Pacific for US, Paris for EU).
-- Partitioned by month. Rows older than raw can't be rebuilt.
CREATE TABLE derived.item_days (
    -- Medians of the day's hourly values, except low_min and low_max.
    low               bigint,
    low_min           bigint,
    low_max           bigint,
    p10               bigint,
    p25               bigint,
    median            bigint,
    cost_10           bigint,
    cost_100          bigint,
    cost_1000         bigint,
    units             bigint   NOT NULL CHECK (units >= 0),
    units_near_low    bigint   NOT NULL CHECK (units_near_low >= 0),
    -- Day totals.
    units_new         bigint   NOT NULL CHECK (units_new >= 0),
    sold_units        bigint   CHECK (sold_units >= 0),
    sold_sure_units   bigint   CHECK (sold_sure_units BETWEEN 0 AND sold_units), -- a commodity listing shrank
    sold_value        bigint   CHECK (sold_value >= 0),
    sold_value_sq     double precision,  -- sum of units * price^2, for the standard deviation
    unsold_units      bigint   CHECK (unsold_units >= 0),
    unsold_value      bigint   CHECK (unsold_value >= 0),
    unknown_units     bigint   CHECK (unknown_units >= 0),
    -- NULL also when nothing sold.
    sold_median       bigint,
    sell_hours_median real,
    day               date     NOT NULL,
    item_id           integer  NOT NULL,
    listings          integer  NOT NULL CHECK (listings >= 0), -- median, like units
    house_key         smallint NOT NULL,
    hours_listed      smallint NOT NULL CHECK (hours_listed BETWEEN 0 AND 25), -- 25 when clocks go back
    variant_key       text     NOT NULL, -- as in item_now
    PRIMARY KEY (house_key, item_id, variant_key, day), -- in this order for an item's history
    CHECK (num_nulls(low, low_min, low_max, p10, p25, median) IN (0, 6)),
    CHECK (low_min <= low AND low <= low_max),
    CHECK (low <= p10 AND p10 <= p25 AND p25 <= median),
    CHECK (num_nulls(sold_units, sold_sure_units, sold_value, sold_value_sq, unsold_units, unsold_value, unknown_units) IN (0, 7))
) PARTITION BY RANGE (day);
-- The analyzer deletes rows to redo a day, but must not lose the days that
-- can't be rebuilt in one go. derived.ensure_partitions does the same for
-- each partition.
REVOKE TRUNCATE ON derived.item_days FROM ah_analyzer;

-- Which commodity hours are done. A missing hour means no data, not no listings.
CREATE TABLE derived.house_hours (
    house_key        smallint    NOT NULL,
    observed_at      timestamptz NOT NULL,
    snapshot_id      bigint      NOT NULL,
    analysis_version smallint    NOT NULL, -- constant in the code, raised when the logic changes
    PRIMARY KEY (house_key, observed_at)
);

-- Which days are done, and how many hours of data each had.
CREATE TABLE derived.house_days (
    house_key        smallint    NOT NULL,
    day              date        NOT NULL,
    regular_hours    smallint    NOT NULL CHECK (regular_hours BETWEEN 0 AND 25),
    commodity_hours  smallint    NOT NULL CHECK (commodity_hours BETWEEN 0 AND 25),
    analysis_version smallint    NOT NULL,
    built_at         timestamptz NOT NULL,
    PRIMARY KEY (house_key, day)
);
REVOKE TRUNCATE ON derived.house_days FROM ah_analyzer;

-- An item's typical price: the median of item_days.low over 14 finished days.
CREATE TABLE derived.market_values (
    value       bigint      NOT NULL,
    computed_at timestamptz NOT NULL,
    item_id     integer     NOT NULL,
    house_key   smallint    NOT NULL,
    days_used   smallint    NOT NULL CHECK (days_used BETWEEN 1 AND 14), -- under 5: low confidence
    variant_key text        NOT NULL,
    PRIMARY KEY (item_id, house_key, variant_key)
);

-- +goose StatementBegin
-- Creates the partitions that hold the days [p_from, p_from + p_days):
-- item_hours by UTC day, item_days by month. Skips ones that exist and returns
-- the names created. Runs as the owner, like the functions in 00004, because
-- services don't own tables.
CREATE FUNCTION derived.ensure_partitions(p_from date, p_days integer)
RETURNS SETOF text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    d     date;
    month date;
    name  text;
BEGIN
    IF p_from IS NULL OR p_days IS NULL OR p_days < 1 OR p_days > 31 THEN
        RAISE EXCEPTION 'need p_from and p_days 1..31, got % and %', p_from, p_days;
    END IF;
    FOR i IN 0 .. p_days - 1 LOOP
        d := p_from + i;
        name := 'item_hours_' || to_char(d, 'YYYYMMDD');
        IF to_regclass('derived.' || name) IS NULL THEN
            EXECUTE format(
                'CREATE TABLE derived.%I PARTITION OF derived.item_hours FOR VALUES FROM (%L) TO (%L)',
                name, d::text || ' 00:00:00+00', (d + 1)::text || ' 00:00:00+00');
            RETURN NEXT name;
        END IF;

        month := date_trunc('month', d::timestamp)::date;
        name := 'item_days_' || to_char(month, 'YYYYMM');
        IF to_regclass('derived.' || name) IS NULL THEN
            EXECUTE format(
                'CREATE TABLE derived.%I PARTITION OF derived.item_days FOR VALUES FROM (%L) TO (%L)',
                name, month, (month + interval '1 month')::date);
            EXECUTE format('REVOKE TRUNCATE ON derived.%I FROM ah_analyzer', name);
            RETURN NEXT name;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- The first UTC day to keep under an app.settings retention key, or NULL to
-- keep everything.
CREATE FUNCTION derived.retention_cutoff(p_key text, p_now timestamptz)
RETURNS date
LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    days integer;
BEGIN
    SELECT (value #>> '{}')::integer INTO days FROM app.settings WHERE key = p_key;
    IF days < 2 THEN
        RAISE EXCEPTION '% must be at least 2, got %', p_key, days;
    END IF;
    RETURN (p_now AT TIME ZONE 'UTC')::date - days;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- Drops hours older than hourly_stats_retention_days and days older than
-- daily_stats_retention_days. p_now exists for tests and can only move the
-- cutoff back in time. Returns the names of dropped partitions.
CREATE FUNCTION derived.apply_retention(p_now timestamptz DEFAULT now())
RETURNS SETOF text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    hours_from date;
    days_from  date;
    part       record;
BEGIN
    IF p_now IS NULL OR p_now > now() THEN
        RAISE EXCEPTION 'p_now may not be null or in the future';
    END IF;
    hours_from := derived.retention_cutoff('hourly_stats_retention_days', p_now);
    days_from := derived.retention_cutoff('daily_stats_retention_days', p_now);

    -- A NULL cutoff matches nothing, so everything is kept.
    FOR part IN
        SELECT c.relname
        FROM pg_inherits i
        JOIN pg_class c ON c.oid = i.inhrelid
        CROSS JOIN LATERAL (
            -- The upper bound's UTC date, whatever the session's time zone.
            SELECT (regexp_match(pg_get_expr(c.relpartbound, c.oid), 'TO \(''([^'']+)''\)'))[1] AS upper_bound
        ) b
        WHERE (i.inhparent = 'derived.item_hours'::regclass
               AND (b.upper_bound::timestamptz AT TIME ZONE 'UTC')::date <= hours_from)
           OR (i.inhparent = 'derived.item_days'::regclass AND b.upper_bound::date <= days_from)
        ORDER BY c.relname
    LOOP
        EXECUTE format('DROP TABLE derived.%I', part.relname);
        RETURN NEXT part.relname;
    END LOOP;

    DELETE FROM derived.house_hours WHERE observed_at < hours_from::timestamp AT TIME ZONE 'UTC';
    -- The cutoff is usually mid-month, so the oldest partition is trimmed.
    DELETE FROM derived.item_days WHERE day < days_from;
    DELETE FROM derived.house_days WHERE day < days_from;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION derived.ensure_partitions(date, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION derived.retention_cutoff(text, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION derived.apply_retention(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION derived.ensure_partitions(date, integer) TO ah_analyzer;
GRANT EXECUTE ON FUNCTION derived.apply_retention(timestamptz) TO ah_analyzer;

-- 29 for the same reason as raw data (00007): whole days are deleted, so 30
-- would keep some for almost 31. A value someone changed by hand is left alone.
UPDATE app.settings
SET value = '29', updated_at = now(), updated_by = current_user,
    note = 'Blizzard API terms §2(r): at most 30 days. 29, because whole days are deleted'
WHERE key = 'hourly_stats_retention_days' AND value = '30';

-- +goose Down
UPDATE app.settings
SET value = '30', updated_at = now(), updated_by = current_user,
    note = 'Blizzard API terms §2(r): at most 30 days'
WHERE key = 'hourly_stats_retention_days' AND value = '29';
DROP FUNCTION derived.apply_retention(timestamptz);
DROP FUNCTION derived.retention_cutoff(text, timestamptz);
DROP FUNCTION derived.ensure_partitions(date, integer);
DROP TABLE derived.market_values;
DROP TABLE derived.house_days;
DROP TABLE derived.house_hours;
DROP TABLE derived.item_days;
DROP TABLE derived.item_hours;
DROP TABLE derived.item_now;
