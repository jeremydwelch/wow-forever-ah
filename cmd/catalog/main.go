// Command catalog brings the catalog schema up to date once and exits
// (docs/design/catalog.md): it records the static data build, walks the recipes if
// this build hasn't had a complete walk recently, and fetches every item that
// is unknown, due a retry, or stale. Cloud Scheduler runs it weekly in
// production; `make catalog` runs it on demand. It connects as ah_catalog, the only role that writes the catalog, and exits at once if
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
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalogsync"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/job"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func main() {
	job.Job{Name: "catalog", MaxConns: 2, Work: sync}.Main()
}

// sync brings the catalog up to date once.
func sync(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) ([]slog.Attr, error) {
	creds, err := config.BlizzardFromEnv()
	if err != nil {
		return nil, err
	}
	api, err := blizzard.New(creds.Region, creds.ClientID, creds.ClientSecret)
	if err != nil {
		return nil, err
	}
	cat := store.NewCatalog(pool)
	unlock, err := cat.Lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	sum, err := catalogsync.New(api, cat, catalogsync.Config{}, log).Sync(ctx)
	return []slog.Attr{slog.String("region", creds.Region), slog.Any("catalog", sum)}, err
}
