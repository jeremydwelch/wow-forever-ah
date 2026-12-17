// Command migrate applies database migrations and gives the service roles
// their login passwords. It connects as the database owner.
//
//	migrate up       apply pending migrations, then set role passwords
//	migrate status   list migrations and whether each is applied
//
// Environment:
//
//	DATABASE_URL              owner connection string (required)
//	AH_SCRAPER_DB_PASSWORD    login password for ah_scraper   (optional;
//	AH_CATALOG_DB_PASSWORD    login password for ah_catalog    a role without
//	AH_ANALYZER_DB_PASSWORD   login password for ah_analyzer   one can't log in)
//	AH_API_DB_PASSWORD        login password for ah_api
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	envFile := flag.String("env", ".env", "file to load settings from (real env vars take precedence)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: migrate [-env file] up|status\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *envFile, flag.Arg(0)); err != nil {
		slog.Error("migrate failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, envFile, cmd string) error {
	warn, err := config.LoadDotEnv(envFile)
	if err != nil {
		return err
	}
	if warn != "" {
		slog.Warn(warn)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}
	// The database may still be starting (compose, first boot): retry briefly.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	pool, err := openWithRetry(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	switch cmd {
	case "up":
		res, err := store.Migrate(ctx, pool)
		for _, r := range res {
			slog.Info("applied", "version", r.Source.Version, "file", r.Source.Path, "took", r.Duration)
		}
		if err != nil {
			return err
		}
		if len(res) == 0 {
			slog.Info("schema is up to date")
		}
		for _, r := range store.ServiceRoles {
			pw := os.Getenv(r.PasswordEnv)
			if pw == "" {
				slog.Warn("no password set; role can't log in", "role", r.Role, "env", r.PasswordEnv)
				continue
			}
			if err := store.SetRolePassword(ctx, pool, r.Role, pw); err != nil {
				return err
			}
			slog.Info("login enabled", "role", r.Role)
		}
		return nil
	case "status":
		status, err := store.MigrationStatus(ctx, pool)
		if err != nil {
			return err
		}
		for _, s := range status {
			at := ""
			if !s.AppliedAt.IsZero() {
				at = s.AppliedAt.Format(time.RFC3339)
			}
			fmt.Printf("%05d  %-8s %-40s %s\n", s.Source.Version, s.State, s.Source.Path, at)
		}
		return nil
	default:
		return fmt.Errorf("unknown command %q (want up or status)", cmd)
	}
}

func openWithRetry(ctx context.Context, url string) (*pgxpool.Pool, error) {
	for {
		pool, err := store.Open(ctx, url, 2)
		if err == nil {
			return pool, nil
		}
		slog.Info("waiting for database", "err", err)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(2 * time.Second):
		}
	}
}
