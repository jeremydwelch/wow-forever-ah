-- Analyzer v1: progress in app, outcomes and hourly stats in derived, and the
-- functions that create and drop their daily partitions. See
-- docs/design/data-model.md.
--
-- A snapshot's results all come from one run, so derived rows don't repeat
-- run_id: app.snapshot_progress has it. Derived tables get their privileges
-- from the defaults in 00001.

-- +goose Up
CREATE TABLE app.analysis_runs (
    run_id           integer  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    analysis_version smallint NOT NULL, -- constant in the code, raised when the logic changes
    started_at       timestamptz NOT NULL,
    finished_at      timestamptz,
    -- Still "running" long after started_at means the run was killed.
    status           text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'ok', 'failed')),
    CHECK ((status = 'running') = (finished_at IS NULL))
);

-- Which snapshots are done, per version, so a rebuild can run beside the live
-- one. Raw retention deletes snapshots, and their rows here go with them.
CREATE TABLE app.snapshot_progress (
    snapshot_id      bigint   NOT NULL REFERENCES raw.snapshots ON DELETE CASCADE,
    analysis_version smallint NOT NULL,
    run_id           integer  NOT NULL REFERENCES app.analysis_runs,
    analyzed_at      timestamptz NOT NULL,
    PRIMARY KEY (snapshot_id, analysis_version)
);

GRANT SELECT, INSERT ON app.analysis_runs TO ah_analyzer;
GRANT UPDATE (finished_at, status) ON app.analysis_runs TO ah_analyzer;
GRANT SELECT, INSERT, DELETE ON app.snapshot_progress TO ah_analyzer; -- DELETE to redo a snapshot
GRANT SELECT ON app.analysis_runs, app.snapshot_progress TO ah_api;

-- Why a listing went away, or shrank (docs/sales-inference.md). One row per
-- listing, on the snapshot that showed it.
CREATE TABLE derived.listing_outcomes (
    snapshot_id      bigint      NOT NULL,
    listing_id       bigint      NOT NULL,
    observed_at      timestamptz NOT NULL, -- the snapshot's last_modified, or fetched_at without one
    est_sold_qty     integer     NOT NULL CHECK (est_sold_qty >= 0),
    house_key        smallint    NOT NULL,
    analysis_version smallint    NOT NULL,
    confidence       smallint    NOT NULL CHECK (confidence BETWEEN 1 AND 3), -- 1 low, 2 medium, 3 high
    kind             "char"      NOT NULL CHECK (kind IN ('r', 'c')),
    outcome          "char"      NOT NULL CHECK (outcome IN ('s', 'e', 'c', 'u')), -- sold, expired, cancelled, unknown
    CHECK ((outcome = 's') = (est_sold_qty > 0)),
    PRIMARY KEY (snapshot_id, listing_id, analysis_version, observed_at)
) PARTITION BY RANGE (observed_at);

-- Prices and supply of one item in one snapshot. Prices are copper per unit.
CREATE TABLE derived.item_stats_snapshot (
    snapshot_id      bigint      NOT NULL,
    observed_at      timestamptz NOT NULL, -- as in listing_outcomes
    -- NULL when nothing listed has a buyout.
    min_price        bigint,
    p10_price        bigint,
    p25_price        bigint,
    median_price     bigint,
    total_qty        bigint      NOT NULL CHECK (total_qty >= 0),
    est_sold_qty     bigint      NOT NULL CHECK (est_sold_qty >= 0), -- since the previous ok snapshot
    item_id          integer     NOT NULL,
    listing_count    integer     NOT NULL CHECK (listing_count >= 0), -- 0 if the item just sold out
    house_key        smallint    NOT NULL,
    analysis_version smallint    NOT NULL,
    variant_key      text        NOT NULL, -- tells apart variants of an item; '' if it has none
    CHECK (num_nulls(min_price, p10_price, p25_price, median_price) IN (0, 4)),
    CHECK (min_price <= p10_price AND p10_price <= p25_price AND p25_price <= median_price),
    -- In this order for an item's price history.
    PRIMARY KEY (house_key, item_id, variant_key, observed_at, analysis_version, snapshot_id)
) PARTITION BY RANGE (observed_at);
-- For redoing a snapshot.
CREATE INDEX item_stats_snapshot_id ON derived.item_stats_snapshot (snapshot_id);

-- +goose StatementBegin
-- Creates the daily partitions of both tables covering [p_from, p_from +
-- p_days) in UTC, skipping ones that exist. Returns the names created. Runs as
-- the owner, like the functions in 00004, because services don't own tables.
CREATE FUNCTION derived.ensure_partitions(p_from date, p_days integer)
RETURNS SETOF text
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    d      date;
    parent text;
    name   text;
BEGIN
    IF p_days IS NULL OR p_days < 1 OR p_days > 31 THEN
        RAISE EXCEPTION 'p_days must be 1..31, got %', p_days;
    END IF;
    FOR i IN 0 .. p_days - 1 LOOP
        d := p_from + i;
        FOREACH parent IN ARRAY ARRAY['item_stats_snapshot', 'listing_outcomes'] LOOP
            name := parent || '_' || to_char(d, 'YYYYMMDD');
            IF to_regclass('derived.' || name) IS NULL THEN
                EXECUTE format(
                    'CREATE TABLE derived.%I PARTITION OF derived.%I FOR VALUES FROM (%L) TO (%L)',
                    name, parent, d::text || ' 00:00:00+00', (d + 1)::text || ' 00:00:00+00');
                RETURN NEXT name;
            END IF;
        END LOOP;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
-- Drops partitions of both tables that end before the cutoff (app.settings
-- hourly_stats_retention_days, at least 2 days). p_now exists for tests and
-- can only move the cutoff back in time. Returns the dropped names.
CREATE FUNCTION derived.apply_retention(p_now timestamptz DEFAULT now())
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
    SELECT (value #>> '{}')::integer INTO days FROM app.settings WHERE key = 'hourly_stats_retention_days';
    IF days IS NULL THEN
        RETURN; -- unset or null: keep everything
    END IF;
    IF days < 2 THEN
        RAISE EXCEPTION 'hourly_stats_retention_days must be at least 2, got %', days;
    END IF;
    -- Whole UTC days only: partitions are days.
    cutoff := date_trunc('day', (p_now - make_interval(days => days)) AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

    FOR part IN
        SELECT c.relname,
               (regexp_match(pg_get_expr(c.relpartbound, c.oid), 'TO \(''([^'']+)''\)'))[1]::timestamptz AS upper_bound
        FROM pg_inherits i
        JOIN pg_class c ON c.oid = i.inhrelid
        WHERE i.inhparent IN ('derived.item_stats_snapshot'::regclass, 'derived.listing_outcomes'::regclass)
    LOOP
        IF part.upper_bound <= cutoff THEN
            EXECUTE format('DROP TABLE derived.%I', part.relname);
            RETURN NEXT part.relname;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION derived.ensure_partitions(date, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION derived.apply_retention(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION derived.ensure_partitions(date, integer) TO ah_analyzer;
GRANT EXECUTE ON FUNCTION derived.apply_retention(timestamptz) TO ah_analyzer;

-- 29 for the same reason as raw data (00007): whole days are deleted, so 30
-- would keep some for almost 31.
UPDATE app.settings
SET value = '29', updated_at = now(), updated_by = current_user,
    note = 'Hourly stats and listing outcomes. Blizzard API terms §2(r): at most 30 days. 29, because whole days are deleted'
WHERE key = 'hourly_stats_retention_days' AND value = '30';

-- +goose Down
UPDATE app.settings
SET value = '30', updated_at = now(), updated_by = current_user,
    note = 'Blizzard API terms §2(r): at most 30 days'
WHERE key = 'hourly_stats_retention_days' AND value = '29';
DROP FUNCTION derived.apply_retention(timestamptz);
DROP FUNCTION derived.ensure_partitions(date, integer);
DROP TABLE derived.item_stats_snapshot;
DROP TABLE derived.listing_outcomes;
DROP TABLE app.snapshot_progress;
DROP TABLE app.analysis_runs;
