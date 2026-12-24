-- Catalog layer: static game data, written only by the catalog service
-- (ah_catalog). Everything here can be fetched again from the API, so rows
-- are overwritten, not versioned. See docs/design/catalog.md.
--
-- Privileges come from the defaults in 00001: ah_catalog reads and writes,
-- ah_analyzer and ah_api read.

-- +goose Up

-- Static data builds seen, taken from the namespace in API links
-- (static-1.60.1_70399-forever-us -> 1.60.1_70399). A new build means the
-- catalog is refreshed in full.
CREATE TABLE catalog.builds (
    build      text PRIMARY KEY,
    first_seen timestamptz NOT NULL
);

-- Items seen on the AH or in a recipe. About half of the AH's gear isn't in
-- static-forever-us (docs/discovery.md), so an item is looked up there
-- first, then in static-classic1x-us.
CREATE TABLE catalog.items (
    id                integer  PRIMARY KEY,
    name              text     NOT NULL,
    quality           text     NOT NULL,  -- COMMON, UNCOMMON, RARE, ...
    item_class_id     smallint NOT NULL,
    item_class        text     NOT NULL,
    item_subclass_id  smallint NOT NULL,
    item_subclass     text     NOT NULL,
    item_level        smallint NOT NULL,
    required_level    smallint NOT NULL,
    is_stackable      boolean  NOT NULL,
    sell_price        bigint   NOT NULL,  -- copper; what a vendor pays
    purchase_price    bigint   NOT NULL,  -- copper, for purchase_quantity items
    purchase_quantity integer  NOT NULL,
    icon_url          text,               -- NULL until the media lookup succeeds
    source_namespace  text     NOT NULL,  -- which namespace answered
    static_build      text     NOT NULL,
    fetched_at        timestamptz NOT NULL
);

-- Item IDs found in neither namespace, retried after retry_after. A row
-- leaves this table when the item is found.
CREATE TABLE catalog.missing_items (
    id          integer PRIMARY KEY,
    checked_at  timestamptz NOT NULL,
    retry_after timestamptz NOT NULL
);

CREATE TABLE catalog.professions (
    id           integer PRIMARY KEY,
    name         text    NOT NULL,
    type         text    NOT NULL, -- PRIMARY, SECONDARY
    static_build text    NOT NULL,
    fetched_at   timestamptz NOT NULL
);

CREATE TABLE catalog.skill_tiers (
    id            integer  PRIMARY KEY,
    profession_id integer  NOT NULL REFERENCES catalog.professions ON DELETE CASCADE,
    name          text     NOT NULL,
    min_skill     smallint NOT NULL,
    max_skill     smallint NOT NULL,
    static_build  text     NOT NULL,
    fetched_at    timestamptz NOT NULL
);

-- crafted_item_id has no foreign key: the item may not be fetched yet, and
-- some recipes (enchants) craft no item at all (NULL).
CREATE TABLE catalog.recipes (
    id              integer  PRIMARY KEY,
    skill_tier_id   integer  NOT NULL REFERENCES catalog.skill_tiers ON DELETE CASCADE,
    category        text     NOT NULL, -- e.g. "Bandages"
    name            text     NOT NULL,
    crafted_item_id integer,
    crafted_min     smallint,          -- crafted quantity; min = max unless it's a range
    crafted_max     smallint,
    static_build    text     NOT NULL,
    fetched_at      timestamptz NOT NULL,
    CHECK ((crafted_item_id IS NULL) = (crafted_min IS NULL) AND (crafted_min IS NULL) = (crafted_max IS NULL)),
    CHECK (crafted_min BETWEEN 1 AND crafted_max)
);
CREATE INDEX recipes_crafted_item ON catalog.recipes (crafted_item_id);

CREATE TABLE catalog.recipe_reagents (
    recipe_id integer  NOT NULL REFERENCES catalog.recipes ON DELETE CASCADE,
    item_id   integer  NOT NULL,
    quantity  smallint NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (recipe_id, item_id)
);
CREATE INDEX recipe_reagents_item ON catalog.recipe_reagents (item_id);

-- +goose Down
DROP TABLE catalog.recipe_reagents;
DROP TABLE catalog.recipes;
DROP TABLE catalog.skill_tiers;
DROP TABLE catalog.professions;
DROP TABLE catalog.missing_items;
DROP TABLE catalog.items;
DROP TABLE catalog.builds;
