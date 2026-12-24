-- Schemas (data layers) and per-service roles. See docs/design/data-model.md.
--
-- Migrations run as the database owner (the "migrate" role). Services connect
-- as ah_scraper / ah_catalog / ah_analyzer / ah_api, which get only the privileges granted
-- in these files. The roles are created NOLOGIN; `migrate up` gives them a
-- login password from the environment (AH_*_DB_PASSWORD).

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    r text;
BEGIN
    FOREACH r IN ARRAY ARRAY['ah_scraper', 'ah_catalog', 'ah_analyzer', 'ah_api'] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) THEN
            BEGIN
                EXECUTE format('CREATE ROLE %I NOLOGIN', r);
            EXCEPTION WHEN duplicate_object OR unique_violation THEN
                NULL; -- created concurrently (roles are cluster-wide)
            END;
        END IF;
        -- Lets the owner SET ROLE to test what each service can do, without
        -- inheriting anything from it.
        EXECUTE format('GRANT %I TO CURRENT_USER WITH INHERIT FALSE, SET TRUE', r);
    END LOOP;
END
$$;
-- +goose StatementEnd

CREATE SCHEMA raw;     -- what the API returned; written by the scraper only
CREATE SCHEMA catalog; -- static game data (items, recipes, ...); written by the catalog service only
CREATE SCHEMA derived; -- analyzer output; disposable, rebuildable from raw
CREATE SCHEMA app;     -- settings, commands, house labels

GRANT USAGE ON SCHEMA raw     TO ah_scraper, ah_catalog, ah_analyzer, ah_api;
GRANT USAGE ON SCHEMA catalog TO ah_catalog, ah_analyzer, ah_api;
GRANT USAGE ON SCHEMA derived TO ah_analyzer, ah_api;
GRANT USAGE ON SCHEMA app     TO ah_scraper, ah_catalog, ah_analyzer, ah_api;

-- Defaults for tables added later. raw and app tables get explicit grants in
-- their migrations instead, because who may write them varies per table.
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ah_catalog;
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog GRANT SELECT ON TABLES TO ah_analyzer, ah_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog GRANT USAGE ON SEQUENCES TO ah_catalog;
ALTER DEFAULT PRIVILEGES IN SCHEMA derived GRANT SELECT, INSERT, UPDATE, DELETE, TRUNCATE ON TABLES TO ah_analyzer;
ALTER DEFAULT PRIVILEGES IN SCHEMA derived GRANT SELECT ON TABLES TO ah_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA derived GRANT USAGE ON SEQUENCES TO ah_analyzer;

-- +goose Down
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog REVOKE ALL ON TABLES FROM ah_catalog, ah_analyzer, ah_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA catalog REVOKE ALL ON SEQUENCES FROM ah_catalog;
ALTER DEFAULT PRIVILEGES IN SCHEMA derived REVOKE ALL ON TABLES FROM ah_analyzer, ah_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA derived REVOKE ALL ON SEQUENCES FROM ah_analyzer;
DROP SCHEMA app;
DROP SCHEMA derived;
DROP SCHEMA catalog;
DROP SCHEMA raw;
-- Roles are cluster-wide and may be used by other databases: not dropped.
