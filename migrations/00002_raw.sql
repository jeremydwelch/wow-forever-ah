-- Raw layer: exactly what the API returned, normalized but uninterpreted.
-- Append-only, except that the scraper closes a listing version's validity
-- range and updates houses.last_seen. See docs/design/data-model.md.

-- +goose Up
CREATE TABLE raw.rulesets (
    region     text     NOT NULL CHECK (region IN ('us', 'eu')),
    ruleset_id smallint NOT NULL,
    name       text,
    status     text,
    fetched_at timestamptz NOT NULL,
    PRIMARY KEY (region, ruleset_id)
);

-- Houses are region-wide (docs/discovery.md), so no ruleset in the key.
-- house_key is a small surrogate so the big listing table stays narrow.
CREATE TABLE raw.houses (
    house_key  smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    region     text     NOT NULL CHECK (region IN ('us', 'eu')),
    house_id   integer  NOT NULL,
    api_name   text,
    faction    text,    -- from api_name: Alliance / Horde / Blackwater
    first_seen timestamptz NOT NULL,
    last_seen  timestamptz NOT NULL,
    UNIQUE (region, house_id)
);

-- One row per fetch of one house's regular or commodity listings.
CREATE TABLE raw.snapshots (
    id                  bigint   GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    house_key           smallint NOT NULL REFERENCES raw.houses,
    kind                "char"   NOT NULL CHECK (kind IN ('r', 'c')), -- r = regular, c = commodity
    fetched_via_ruleset smallint NOT NULL,
    fetched_at          timestamptz NOT NULL,
    last_modified       timestamptz,
    row_count           integer  NOT NULL,
    payload_sha256      bytea    NOT NULL,
    -- ok; suspect (row count dropped sharply, analyzer ignores it); empty (no auctions array)
    status              text     NOT NULL CHECK (status IN ('ok', 'suspect', 'empty'))
);
CREATE INDEX snapshots_house_kind_fetched ON raw.snapshots (house_key, kind, fetched_at);

-- Listing versions: a new row only when a listing appears or one of its
-- fields changes. A version is in every snapshot of its house and kind from
-- valid_from_snapshot up to, but not including, valid_to_snapshot (NULL =
-- still open). So any snapshot can be rebuilt exactly. Why a listing went
-- away (sold, expired, cancelled) is inference and lives in derived.
--
-- Partitioned daily by observed_from so retention is DROP TABLE (see
-- 00004_retention.sql). A listing lasts at most 48h, so a version's
-- observed_from is never far from when it closes.
CREATE TABLE raw.listing_versions (
    house_key           smallint NOT NULL,
    kind                "char"   NOT NULL CHECK (kind IN ('r', 'c')),
    listing_id          bigint   NOT NULL,
    item_id             integer  NOT NULL,
    bonus_lists         integer[],          -- NULL = field absent; order preserved
    quantity            integer  NOT NULL,
    unit_price          bigint,             -- copper; commodities
    buyout              bigint,             -- copper; regular, whole listing; NULL = bid-only
    bid                 bigint,             -- copper
    time_left           smallint NOT NULL CHECK (time_left BETWEEN 1 AND 4), -- 1 SHORT, 2 MEDIUM, 3 LONG, 4 VERY_LONG
    extra               jsonb,              -- any listing fields this schema doesn't know yet, verbatim
    valid_from_snapshot bigint   NOT NULL,
    valid_to_snapshot   bigint,
    observed_from       timestamptz NOT NULL, -- fetched_at of valid_from_snapshot
    observed_to         timestamptz,          -- fetched_at of valid_to_snapshot
    PRIMARY KEY (house_key, kind, listing_id, observed_from)
) PARTITION BY RANGE (observed_from);

-- The scraper loads a house's open versions to diff against each new payload.
CREATE INDEX listing_versions_open ON raw.listing_versions (house_key, kind) WHERE valid_to_snapshot IS NULL;
-- Rebuilding a snapshot and the analyzer's replay.
CREATE INDEX listing_versions_from ON raw.listing_versions (house_key, kind, valid_from_snapshot);

-- The scraper may insert, and update only the columns that record "this
-- ended" or "seen again". It can't rewrite what a listing was, or delete.
GRANT SELECT, INSERT ON raw.rulesets, raw.houses, raw.snapshots, raw.listing_versions TO ah_scraper;
GRANT UPDATE (name, status, fetched_at)            ON raw.rulesets         TO ah_scraper;
GRANT UPDATE (api_name, faction, last_seen)        ON raw.houses           TO ah_scraper;
GRANT UPDATE (valid_to_snapshot, observed_to)      ON raw.listing_versions TO ah_scraper;
GRANT SELECT ON raw.rulesets, raw.houses, raw.snapshots, raw.listing_versions TO ah_analyzer;
-- The catalog service reads listings only to find item IDs it hasn't fetched yet.
GRANT SELECT ON raw.listing_versions TO ah_catalog;
-- The API reads house list and snapshot freshness for the status page, not listings.
GRANT SELECT ON raw.rulesets, raw.houses, raw.snapshots TO ah_api;

-- +goose Down
DROP TABLE raw.listing_versions;
DROP TABLE raw.snapshots;
DROP TABLE raw.houses;
DROP TABLE raw.rulesets;
