# API (`cmd/api`)

Not built yet.

MVP: Go `net/http`, JSON, and only what the [screens](web.md) use. The shapes are in
`web/src/api/types.ts`.

| Endpoint | For |
|---|---|
| `GET /api/houses` | House picker |
| `GET /api/houses/{id}/items?search=` | Search results with small graphs |
| `GET /api/houses/{id}/items/{itemId}` | Everything on the item page |

Later:

- Admin endpoints `/api/v1/admin/*`: commands, settings, house labels. Protected by a bearer token from Secret Manager.
- Runs on Cloud Run behind a Firebase Hosting rewrite, so site and API share one domain (no CORS).
- `Cache-Control` headers keyed to the snapshot cadence, so Firebase Hosting's CDN caches public responses. Add per-IP rate limiting.
- **Admin commands** ("poll now", "reprocess house X for a date range", "refresh item catalog", "apply retention") are rows in a `commands` table. The owning job claims each one on its next run with `SELECT ... FOR UPDATE SKIP LOCKED` and records the result. This gives an audit trail and needs no queue infrastructure.
