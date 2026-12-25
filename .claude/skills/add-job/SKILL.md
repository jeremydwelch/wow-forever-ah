---
name: add-job
description: Add a run-once job (a cmd/ binary like scraper or catalog) - Go code, Compose, Terraform, deploy and alerts. Use when adding a new scheduled or on-demand job.
---

# Add a run-once job

`cmd/catalog` is the example to copy. Needs its own database role: `ah_scraper`,
`ah_catalog`, `ah_analyzer` and `ah_api` exist. For a new one, use `add-migration`
and add it to `store.ServiceRoles`, Compose, `.env.example`, `prod/migrate.tf` and
`db_roles` in `prod/secrets.tf`.

**Go** (one PR)

1. **Logic** in its own `internal/` package, tested without the network.
2. **`cmd/<name>/main.go`:** only wiring, through `job.Job`. List its environment
   variables in the package comment.
3. **Lock:** add a key in `internal/store/lock.go` and take it before working. Cloud
   Run retries a failed run once and schedules can overlap, so a second run must be
   safe and skip finished work.
4. **Local:** a service in `deploy/compose.yaml` with `profiles: ["jobs"]`, and a
   `make` target (also in `.PHONY`). The Dockerfile already builds every `cmd/`.

**Google Cloud** (a second PR, once the first is merged)

5. **`deploy/terraform/prod/<name>.tf`:** use `modules/job`. The module name, job name
   and `cmd/` name must match. Secrets only through `secrets`, never `env`: plans are
   public.
6. **Deploy:** add the name to `JOBS` in `.github/workflows/deploy.yml`. Without it the
   job keeps its placeholder image.
   Until the deploy step runs, a scheduled start fails and emails an alert. For an
   hourly job, tell the owner to approve Terraform and the deploy between two starts.
7. **Alert:** the job-failed alert in `prod/monitoring.tf` covers every job. Say in its
   text what to do when this one fails.
8. **Docs:** `docs/design/hosting.md` and `docs/google-cloud-setup.md`. If its first run
   must be started by hand, add a line to `OWNER_TASKS.md`.
9. **Check the plan** in the PR's CI log: only the new resources, 0 to destroy.

Cloud sessions can't run a job that calls Blizzard. Say so under "Tested".
