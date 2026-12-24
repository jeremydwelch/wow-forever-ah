# wow-forever-ah

Unofficial auction house analyzer for WoW Forever: scrapes Blizzard's Game Data API, keeps price history, and shows price charts, flip deals and crafting profit for every auction house.

Status: Phase 0 (API discovery). See [PLAN.md](PLAN.md).

Not affiliated with or endorsed by Blizzard Entertainment.

## Setup

1. Create an API client at https://develop.battle.net/access/clients.
2. Store its credentials in a private, git-ignored `.env`:
   ```sh
   cp .env.example .env && chmod 600 .env
   $EDITOR .env   # fill in BLIZZARD_CLIENT_ID and BLIZZARD_CLIENT_SECRET
   ```
   Real environment variables override `.env`, so a secrets manager also works,
   e.g. `BLIZZARD_CLIENT_SECRET=$(pass show battlenet/secret) go run ./cmd/probe ...`.

## Discovery probe (Phase 0)

Run from the repo root. Reports go to `data/probe/` (git-ignored).

```sh
go run ./cmd/probe discover            # rulesets, houses, sizes, listing shapes (+ 25-listing samples)
go run ./cmd/probe static              # which item/media/profession/recipe endpoints exist
go run ./cmd/probe find -item 2589     # one item's listings in every house: find your own house
go run ./cmd/probe watch               # poll for 24h to learn the update cadence (Ctrl-C prints a summary)
go run ./cmd/probe reagents            # every recipe reagent, with vendor-list checks
go run ./cmd/probe lifetimes -dir DIR  # how long listings last, from one house's saved payload files
```

Use `-rulesets 2` to limit to one ruleset, and `probe <command> -h` for all flags.
Write the findings up in [docs/discovery.md](docs/discovery.md).

## Development

```sh
make verify   # format, build, vet, sqlc, lint and tests
```

CI (GitHub Actions) runs the same command on every PR. Tests never call Blizzard.
