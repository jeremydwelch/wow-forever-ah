# wow-forever-ah

Unofficial auction house analyzer for WoW Forever: scrapes Blizzard's Game Data API, keeps price history, and shows prices, what items are worth and crafting profit for every auction house.

Status: running on Google Cloud, with new prices every hour. The website is behind a password until launch. It has item search, price history, worth, tooltips, crafting profit, flips (buy and sell again), and items listed below vendor price. Design: [PLAN.md](PLAN.md). What's next: [TASKS.md](TASKS.md).

Not affiliated with or endorsed by Blizzard Entertainment.

## Setup

1. Create an API client at https://develop.battle.net/access/clients.
2. Store its credentials, and database passwords you make up, in a private, git-ignored `.env`:
   ```sh
   cp .env.example .env && chmod 600 .env
   $EDITOR .env   # the comments say what each value is
   ```
   Real environment variables override `.env`, so a secrets manager also works,
   e.g. `BLIZZARD_CLIENT_SECRET=$(pass show battlenet/secret) go run ./cmd/probe ...`.

## Run it locally

Needs Docker.

```sh
make up        # database, migrations, and the site at http://localhost:8080
make catalog   # items and recipes; the first run can take hours
make scrape    # the current hour's listings
make analyze   # prices, history, worth and crafting profit
```

`make help` lists the rest. Production: [Google Cloud setup](docs/google-cloud-setup.md).

## API probe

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
make verify       # Go: format, build, vet, sqlc, lint and tests
make verify-web   # the site: types, lint, tests and build (needs Node 22)
make web          # the site at http://localhost:5173, reloading on every change (needs `make api`)
```

CI (GitHub Actions) runs the same checks on every PR. Tests never call Blizzard.
