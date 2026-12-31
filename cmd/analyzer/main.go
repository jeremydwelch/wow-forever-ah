// Command analyzer updates the derived schema from raw once and exits
// (docs/design/analyzer.md). It rewrites every house's current prices, adds the
// commodity hours and finished days that are missing, and creates and drops the
// derived partitions. It never calls Blizzard. It connects as ah_analyzer, and
// exits at once if another run holds the lock.
//
// With -reprocess-from it only marks past hours and days, which the next runs
// then rebuild from raw:
//
//	analyzer -reprocess-from 2027-01-01 -reprocess-to 2027-01-07 -house 114
//
// With -backtest it only checks how many sell a day against what sold, and logs the
// result (docs/design/analyzer.md#backtest):
//
//	analyzer -backtest -house 114
//
// Environment (real env vars win over the -env file):
//
//	DATABASE_URL     connection string for role ah_analyzer (required)
//	BLIZZARD_REGION  us (default) or eu
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/analyzer"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
	"github.com/jeremydwelch/wow-forever-ah/internal/job"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// historyBudget is how far into a run it may still start catching up. Cloud Run
// stops the run after 25 minutes, and by then it must also finish the pass it's on
// and update worth. What's left waits for the next hour.
const historyBudget = 12 * time.Minute

var (
	reprocessFrom = flag.String("reprocess-from", "", "mark hours and days for a rebuild from this date (YYYY-MM-DD), then exit")
	reprocessTo   = flag.String("reprocess-to", "", "last date to rebuild (default today)")
	house         = flag.Int("house", 0, "rebuild or backtest only this house, such as 114 (default all, but -backtest needs one)")
	backtest      = flag.Bool("backtest", false, "check how many sell a day against what sold in -house, log the result, then exit")
)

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
	if (*reprocessFrom != "" || *backtest) && errors.Is(err, store.ErrLocked) {
		// A skipped run counts as a success, which would hide that nothing was done.
		return nil, errors.New("nothing done: another run is in progress, try again when it's done")
	}
	if err != nil {
		return nil, err
	}
	defer unlock()

	raw := store.NewRaw(pool, region)
	if *reprocessFrom != "" {
		hours, days, err := analyzer.Reprocess(ctx, raw, derived, zone, time.Now(), *house, *reprocessFrom, *reprocessTo)
		return []slog.Attr{slog.String("region", region), slog.Int64("marked_hours", hours), slog.Int64("marked_days", days)}, err
	}
	if *backtest {
		result, err := analyzer.Backtest(ctx, raw, derived, zone, time.Now(), historyBudget, *house)
		return []slog.Attr{slog.String("region", region), slog.Int("house", *house), slog.Any("backtest", result)}, err
	}
	sum, err := analyzer.Run(ctx, raw, derived, zone, time.Now(), historyBudget)
	return []slog.Attr{slog.String("region", region), slog.Any("analyzer", sum)}, err
}
