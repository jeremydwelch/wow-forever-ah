# Hosting and deploys

Setup steps and daily operation: [Google Cloud setup](../google-cloud-setup.md).

## Production (Google Cloud)

One region, `us-west1`.

| Need | Service |
|---|---|
| Website and API | One **Cloud Run** service, `site`, scales to zero, at most 2 instances. Behind a shared password until launch. At `auctions.juiceboxapps.com` through a Cloud Run domain mapping (a preview feature) |
| At launch | **Firebase Hosting** in front: CDN, free TLS on the custom domain, `/api/*` rewrite to Cloud Run |
| Scraper, analyzer, catalog, migrate | **Cloud Run Jobs** |
| Schedules | **Cloud Scheduler**: scraper at 20 past the hour, analyzer at 40 past ([how to move them](scraper.md#moving-the-start-time)), catalog weekly |
| Database | **Cloud SQL for PostgreSQL 17**, smallest shared-core, single zone, automated backups (7 days). Private address only, reached from Cloud Run through Direct VPC egress |
| Payload files | **Cloud Storage**, private bucket, 7-day lifecycle delete |
| Secrets | **Secret Manager**: Blizzard credentials, DB role passwords, admin token |
| Images | **Artifact Registry** |
| Deploys | **GitHub Actions** + Workload Identity Federation |
| Access | **IAM**: one service account per service, like the DB roles |
| Logs, alerts | **Cloud Logging / Monitoring**: failed job, stale data |
| Cost | **Billing budget** with alerts, set up first |

- **No load balancer.** At launch, Firebase Hosting serves the site and forwards `/api/*` to Cloud Run. Add the global load balancer (~$18/month) only for Cloud Armor, multi-region, or IAP in front of `/admin`.
- **Cloudflare:** registrar and DNS only. Records are **DNS only (grey cloud)**: Google issues and renews the certificates, and the Cloudflare proxy can break that. Domain ~$10/year.
- **No NAT gateway:** Cloud Run sends only private addresses through the VPC (`private-ranges-only`), so jobs still reach the Blizzard API directly.
- **No bastion:** migrations run as a Cloud Run job. Add one (IAP tunnel, no public address) only if access from a laptop turns out to be needed.
- **Rough cost:** Cloud SQL ~$20/month (instance + ~60 GB storage); everything else ~$0–5 within free tiers. Storage is the variable.
- New accounts get $300 of credit for 90 days: use it to measure real cost before the bill starts.

## Local (Docker Compose)

- `compose.yaml` services: `db` (`postgres:17`, named volume, healthcheck), `migrate` (one-shot goose, `depends_on: db healthy`), `scraper`, `catalog` (run-once job in the `jobs` profile: `make catalog`), `analyzer`, `api` (the built site and its API).
- Secrets and `DATABASE_URL` in `.env` (git-ignored), with a committed `.env.example`.
- Local: `docker compose up` gives the site at `http://localhost:8080`. Hot reload for web dev with `npm run dev` outside compose.

## Source control and CI/CD

- **Repo:** `github.com/jeremydwelch/wow-forever-ah`, **public**. On public repos, GitHub Actions minutes on standard Linux runners are free and unlimited. Nothing secret lives in the repo: Blizzard credentials, DB passwords and the admin token go in `.env` locally and in Google Secret Manager in production. GitHub Actions logs in to Google Cloud with Workload Identity Federation (no stored keys).
- **`ci.yml`** (every PR and push to `main`), already committed:
  - A `detect` job, so Go and web jobs skip themselves until `go.mod` / `web/package.json` exist.
  - **Go:** `make verify` (gofmt, build, vet, `sqlc diff`, golangci-lint, `go test -race`), with a `postgres:17` service container (`TEST_DATABASE_URL`) for store, migration, round-trip and role-permission tests.
  - **Web:** `npm ci`, typecheck, lint, Vitest, `vite build`.
  - To add: a migration up/down check, and an "OpenAPI → generated TS client is up to date" check (regenerate and fail on `git diff`).
- **Tests never call Blizzard.** They use the scrubbed recorded payloads in `internal/blizzard/testdata/` and the synthetic market generator. Optional later: a nightly scheduled "API smoke test" workflow that uses repo secrets to confirm the endpoints still answer (secrets aren't exposed to fork PRs).
- **`release.yml`:** on push to `main`, applies Terraform (`terraform.yml`), then deploys (`deploy.yml`), each after approval in the GitHub `production` environment and only if something changed. `deploy.yml` builds the Go image, pushes it to Artifact Registry tagged with the commit SHA, runs the `migrate` job, then updates the other Cloud Run jobs and the `site` service to the new image. At launch it also deploys the web build with `firebase deploy`.
- **Dependabot:** GitHub Actions, Go modules and Terraform now; add `npm` (`/web`) and `docker`. **CodeQL** (free on public repos) for Go and TypeScript once there's code.
- **Branch protection on `main`** once CI has real jobs: require PRs and passing CI; no force pushes.
