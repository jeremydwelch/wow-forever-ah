-- Keep each day's worth as the site showed it, so a backtest can't use hindsight.
-- See docs/design/data-model.md.

-- +goose Up
-- market_values as they were when they first included a day. Rows never change,
-- not even when the day is reprocessed, so nothing can rebuild them.
CREATE TABLE derived.worth_days (
    sale_median bigint   NOT NULL,
    units_sold  bigint   NOT NULL CHECK (units_sold > 0),
    day         date     NOT NULL, -- the last finished day it includes
    item_id     integer  NOT NULL,
    house_key   smallint NOT NULL,
    variant_key text     NOT NULL,
    PRIMARY KEY (house_key, day, item_id, variant_key)
);
REVOKE TRUNCATE ON derived.worth_days FROM ah_analyzer;

-- As in 00008, plus worth_days.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derived.apply_retention(p_now timestamptz DEFAULT now())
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
    DELETE FROM derived.worth_days WHERE day < days_from;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derived.apply_retention(p_now timestamptz DEFAULT now())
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
DROP TABLE derived.worth_days;
