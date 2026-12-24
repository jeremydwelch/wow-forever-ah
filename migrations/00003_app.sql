-- App layer: small operational state. See docs/design/data-model.md.

-- +goose Up
CREATE TABLE app.settings (
    key        text  PRIMARY KEY,
    value      jsonb NOT NULL,
    note       text,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by text        NOT NULL DEFAULT current_user
);

-- Retention in days; JSON null = keep forever. Blizzard API terms §2(r) cap
-- API data at 30 days (docs/discovery.md). Whether long-lived daily
-- aggregates count as "Data" is an open question (PLAN.md, open question 4).
INSERT INTO app.settings (key, value, note) VALUES
    ('raw_retention_days',          '30',   'Blizzard API terms §2(r): at most 30 days'),
    ('hourly_stats_retention_days', '30',   'Blizzard API terms §2(r): at most 30 days'),
    ('daily_stats_retention_days',  'null', 'Kept pending Blizzard clarification (PLAN.md §9 Q4); set to 30 if aggregates count as Data');

-- The API doesn't say which ruleset a house belongs to; confirmed in game.
CREATE TABLE app.house_rulesets (
    region       text     NOT NULL CHECK (region IN ('us', 'eu')),
    house_id     integer  NOT NULL,
    ruleset_id   smallint NOT NULL,
    confirmed_by text     NOT NULL,
    confirmed_at timestamptz NOT NULL,
    note         text,
    PRIMARY KEY (region, house_id)
);

-- Group B = Normal, confirmed in game 2026-12-15 (docs/discovery.md, "My house").
INSERT INTO app.house_rulesets (region, house_id, ruleset_id, confirmed_by, confirmed_at, note) VALUES
    ('us', 111, 2, 'owner', '2026-12-15 04:35:00+00', 'Normal Alliance; group of house 114'),
    ('us', 114, 2, 'owner', '2026-12-15 04:35:00+00', 'Normal Horde; matched in-game listings'),
    ('us', 117, 2, 'owner', '2026-12-15 04:35:00+00', 'Normal Blackwater; group of house 114');

GRANT SELECT ON app.settings, app.house_rulesets TO ah_scraper, ah_catalog, ah_analyzer, ah_api;
GRANT INSERT, UPDATE, DELETE ON app.settings, app.house_rulesets TO ah_api; -- admin area

-- +goose Down
DROP TABLE app.house_rulesets;
DROP TABLE app.settings;
