// Command analyzer updates the derived schema from raw once and exits
// (docs/design/analyzer.md). It rewrites every house's current prices, adds the
// commodity hours and finished days that are missing, and creates and drops the
// derived partitions. It never calls Blizzard. It connects as ah_analyzer, and
// exits at once if another run holds the lock.
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL     connection string for role ah_analyzer (required)
//	BLIZZARD_REGION  us (default) or eu
package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/analyzer"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/job"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// historyBudget is how long a run may spend catching up. Cloud Run stops it
// after 25 minutes, and what's left waits for the next hour.
const historyBudget = 15 * time.Minute

func main() {
	job.Job{Name: "analyzer", MaxConns: 2, Work: analyze}.Main() // one at a time, and the lock
}

func analyze(ctx context.Context, pool *pgxpool.Pool, _ *slog.Logger) ([]slog.Attr, error) {
	region, err := config.RegionFromEnv()
	if err != nil {
		return nil, err
	}
	zone, err := analyzer.Zone(region)
	if err != nil {
		return nil, err
	}
	derived := store.NewDerived(pool, region)
	unlock, err := derived.Lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	sum, err := analyzer.Run(ctx, store.NewRaw(pool, region), derived, zone, time.Now(), historyBudget)
	return []slog.Attr{slog.String("region", region), slog.Any("analyzer", sum)}, err
}
