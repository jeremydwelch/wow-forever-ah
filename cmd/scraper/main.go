// Command scraper gets the current hour's update of every WoW Forever auction
// house, stores what changed in the raw schema, and exits (PLAN.md §5.3).
// Scheduling is left to whatever runs it: hourly, just after the houses
// update at ~:32 UTC. It waits up to 15 minutes for late updates, exits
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
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/scraper"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	envFile := flag.String("env", ".env", "file to load settings from (real env vars take precedence)")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *envFile, log); err != nil {
		log.Error("scraper failed", "err", err)
		os.Exit(1)
	}
}

// run makes one pass over every house and logs what it did.
func run(ctx context.Context, envFile string, log *slog.Logger) error {
	if warn, err := config.LoadDotEnv(envFile); err != nil {
		return err
	} else if warn != "" {
		log.Warn(warn)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	creds, err := config.BlizzardFromEnv()
	if err != nil {
		return err
	}

	pool, err := store.Open(ctx, dbURL, 4) // 3 fetches at once, and the lock
	if err != nil {
		return err
	}
	defer pool.Close()
	api, err := blizzard.New(creds.Region, creds.ClientID, creds.ClientSecret)
	if err != nil {
		return err
	}
	raw := store.NewRaw(pool, creds.Region)

	unlock, err := raw.Lock(ctx)
	if errors.Is(err, store.ErrLocked) {
		log.Warn("skipped", "reason", err)
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()

	sum, err := scraper.New(api, raw, scraper.Config{Payloads: payloads()}, log).Run(ctx)
	log.Info("run finished", "region", creds.Region, "endpoints", sum)
	return err
}

// payloads is where payload files go, from the environment.
func payloads() scraper.Payloads {
	dir := os.Getenv("PAYLOAD_DIR")
	if dir == "" {
		dir = "data/payloads"
	}
	return scraper.Payloads{Dir: dir, NoPrune: os.Getenv("PAYLOAD_PRUNE") == "false"}
}
