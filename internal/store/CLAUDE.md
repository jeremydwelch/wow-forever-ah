# internal/store, and migrations/

Design: [docs/design/data-model.md](../../docs/design/data-model.md). To change a table or
query, follow the `add-migration` skill.

- **SQL goes through sqlc** (`queries` -> `db`, one store file per schema). Don't
  hand-write pgx query code. Run `make sqlc` after changing queries; CI fails if
  generated code is stale.
- **Migrations: goose**, embedded SQL in `migrations/`. `cmd/migrate` also sets
  role passwords. Don't propose switching migration tools.
- **PostgreSQL 17, no extensions.** Plain Postgres so any host works.
- Raw layer (scraper-owned, append-only) stays strictly separate from derived
  data (analyzer-owned, rebuildable from raw). Each layer has its own schema
  and role.
