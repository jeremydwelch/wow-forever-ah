// Command catalog brings the catalog schema up to date once and exits
// (PLAN.md §5.4): it records the static data build, walks the recipes if
// this build hasn't had a complete walk, and fetches every item that is
// unknown, due a retry, or stale after a game update. It prints a summary
// to stdout; warnings and errors go to stderr. Scheduling is left to
// whatever runs it (`make catalog` runs it on demand). It connects as
// ah_catalog, the only role that writes the catalog, and exits at once if
// another run holds the catalog lock.
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL            connection string for role ah_catalog (required)
//	BLIZZARD_CLIENT_ID      API credentials (required)
//	BLIZZARD_CLIENT_SECRET
//	BLIZZARD_REGION         us or eu
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalogsync"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	envFile := flag.String("env", ".env", "file to load settings from (real env vars take precedence)")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *envFile, log); err != nil {
		log.Error("catalog sync failed", "err", err)
		os.Exit(1)
	}
}

// run syncs the catalog once and prints what it did.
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

	pool, err := store.Open(ctx, dbURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()
	api, err := blizzard.New(creds.Region, creds.ClientID, creds.ClientSecret)
	if err != nil {
		return err
	}
	cat := store.NewCatalog(pool)

	unlock, err := cat.Lock(ctx)
	if errors.Is(err, store.ErrLocked) {
		fmt.Println("catalog sync skipped:", err)
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()

	sum, err := catalogsync.New(api, cat, catalogsync.Config{}, log).Sync(ctx)
	sum.Print(os.Stdout, api.StaticNamespace(), api.StaticClassicNamespace())
	return err
}
