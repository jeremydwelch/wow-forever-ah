// Command scraper gets the current hour's update of every WoW Forever auction
// house, stores what changed in the raw schema, and exits (docs/design/scraper.md).
// Scheduling is left to whatever runs it, hourly, best just after the houses update.
// It waits up to 15 minutes for an update that is due, exits
// non-zero if any house failed, and exits at once if another run holds the
// lock. It connects as ah_scraper.
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL            connection string for role ah_scraper (required)
//	BLIZZARD_CLIENT_ID      API credentials (required)
//	BLIZZARD_CLIENT_SECRET
//	BLIZZARD_REGION         us or eu
//	PAYLOAD_DIR             where payload files go (default data/payloads)
//	PAYLOAD_PRUNE           "false" if something else deletes old payload files
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/job"
	"github.com/jeremydwelch/wow-forever-ah/internal/scraper"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	job.Job{Name: "scraper", MaxConns: 4, Work: scrape}.Main() // 3 fetches at once, and the lock
}

// scrape makes one pass over every house.
func scrape(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) ([]slog.Attr, error) {
	creds, err := config.BlizzardFromEnv()
	if err != nil {
		return nil, err
	}
	api, err := blizzard.New(creds.Region, creds.ClientID, creds.ClientSecret)
	if err != nil {
		return nil, err
	}
	raw := store.NewRaw(pool, creds.Region)
	unlock, err := raw.Lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	sum, err := scraper.New(api, raw, scraper.Config{Payloads: payloads()}, log).Run(ctx)
	return []slog.Attr{slog.String("region", creds.Region), slog.Any("endpoints", sum)}, err
}

// payloads is where payload files go, from the environment.
func payloads() scraper.Payloads {
	dir := os.Getenv("PAYLOAD_DIR")
	if dir == "" {
		dir = "data/payloads"
	}
	return scraper.Payloads{Dir: dir, NoPrune: os.Getenv("PAYLOAD_PRUNE") == "false"}
}
