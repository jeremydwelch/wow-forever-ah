---
name: add-migration
description: Add or change a database table, function, setting or query - a goose migration, sqlc queries, the store method and its test. Use before writing any SQL in this repo.
---

# Add a migration and query

Read `docs/design/data-model.md` first. Skip steps 1-2 if only a query changes.

1. **Migration:** `migrations/NNNNN_name.sql`, next number, with `-- +goose Up` and
   `-- +goose Down`. Wrap function bodies in `-- +goose StatementBegin` / `StatementEnd`.
   - Never change the SQL of a merged migration: production has already run it.
   - The deploy migrates first and updates the jobs after, so the **old code must
     still work on the new schema**. Remove or rename a column in a later PR than the
     code that stops using it.
   - Large tables get daily partitions. Services can't create or drop them, because
     they don't own tables: copy the `SECURITY DEFINER` functions in
     `migrations/00004_partitions_retention.sql`.
2. **Privileges:** tables in `catalog` and `derived` get them by default
   (`migrations/00001_schemas_roles.sql`). Tables in `raw` and `app`, and all
   functions, need explicit grants. Each schema has one writer.
3. **Queries:** `internal/store/queries/<schema>.sql`, then `make sqlc`. Never edit
   `internal/store/db`. A new table alone needs it too: its Go type is generated.
   - Compute times in Go and pass them in; sqlc mistypes `@time - interval '...'`.
   - Filter partitioned tables on the partition column, so other days are skipped.
4. **Store method:** in that schema's file in `internal/store`. It takes and returns
   domain types, not `db` ones. Use a transaction if several writes belong together.
5. **Test:** `storetest.New` gives a migrated database. Run the method through
   `storetest.AsRole`, so a missing grant fails the test.
6. **Try the Down** on a throwaway database, since CI doesn't. Use the goose version
   in `go.mod`: `go run github.com/pressly/goose/v3/cmd/goose@VERSION -dir migrations
   postgres "$URL" up`, then `down`, then `up` again.
7. Update `docs/design/data-model.md`, then `make verify`.
