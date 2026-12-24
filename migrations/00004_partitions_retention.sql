-- Daily partitions for raw.listing_versions, and retention.
--
-- Only a table's owner can create or drop its partitions, and services don't
-- own tables. These SECURITY DEFINER functions run as the owner but enforce
-- their own rules, so the scraper can call them without being able to drop
-- arbitrary data. Plain PL/pgSQL, no extensions (docs/design/data-model.md).

-- +goose Up
-- +goose StatementBegin
-- Creates the daily partitions covering [p_from, p_from + p_days) in UTC,
-- skipping ones that exist. Returns the names created.
CREATE FUNCTION raw.ensure_listing_partitions(p_from date, p_days integer)
RETURNS SETOF text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    d    date;
    name text;
BEGIN
    IF p_days < 1 OR p_days > 31 THEN
        RAISE EXCEPTION 'p_days must be 1..31, got %', p_days;
    END IF;
    FOR i IN 0 .. p_days - 1 LOOP
        d := p_from + i;
        name := 'listing_versions_' || to_char(d, 'YYYYMMDD');
        IF to_regclass('raw.' || name) IS NULL THEN
            EXECUTE format(
                'CREATE TABLE raw.%I PARTITION OF raw.listing_versions FOR VALUES FROM (%L) TO (%L)',
                name, d::text || ' 00:00:00+00', (d + 1)::text || ' 00:00:00+00');
            RETURN NEXT name;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- Drops listing partitions that end before the raw retention cutoff
-- (app.settings raw_retention_days, at least 2 days) and deletes snapshot rows
-- before the same day boundary, so no kept version points at a deleted
-- snapshot. p_now exists for tests and can only move the cutoff back in
-- time, never forward. Returns the dropped partition names.
CREATE FUNCTION raw.apply_retention(p_now timestamptz DEFAULT now())
RETURNS SETOF text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    days   integer;
    cutoff timestamptz;
    part   record;
BEGIN
    IF p_now > now() THEN
        RAISE EXCEPTION 'p_now may not be in the future';
    END IF;
    SELECT (value #>> '{}')::integer INTO days FROM app.settings WHERE key = 'raw_retention_days';
    IF days IS NULL THEN
        RETURN; -- unset or null: keep everything
    END IF;
    IF days < 2 THEN
        RAISE EXCEPTION 'raw_retention_days must be at least 2, got %', days;
    END IF;
    -- Whole UTC days only: partitions are days.
    cutoff := date_trunc('day', (p_now - make_interval(days => days)) AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

    FOR part IN
        SELECT c.relname,
               (regexp_match(pg_get_expr(c.relpartbound, c.oid), 'TO \(''([^'']+)''\)'))[1]::timestamptz AS upper_bound
        FROM pg_inherits i
        JOIN pg_class c ON c.oid = i.inhrelid
        WHERE i.inhparent = 'raw.listing_versions'::regclass
    LOOP
        IF part.upper_bound <= cutoff THEN
            EXECUTE format('DROP TABLE raw.%I', part.relname);
            RETURN NEXT part.relname;
        END IF;
    END LOOP;

    DELETE FROM raw.snapshots WHERE fetched_at < cutoff;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION raw.ensure_listing_partitions(date, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION raw.apply_retention(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION raw.ensure_listing_partitions(date, integer) TO ah_scraper;
GRANT EXECUTE ON FUNCTION raw.apply_retention(timestamptz) TO ah_scraper;

-- +goose Down
DROP FUNCTION raw.apply_retention(timestamptz);
DROP FUNCTION raw.ensure_listing_partitions(date, integer);
