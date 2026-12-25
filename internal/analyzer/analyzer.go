// Package analyzer turns raw snapshots into the derived tables
// (docs/design/analyzer.md). The calculations are in internal/analysis.
package analyzer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// Partitions cover the 29 days raw is kept, today and tomorrow, so any day that
// can still be built has one.
const (
	partitionsBack = 29
	partitionDays  = partitionsBack + 2
)

// Summary is what one run did.
type Summary struct {
	Houses  int // updated
	Failed  int
	Items   int // rows in item_now
	Created []string
	Dropped []string
	Took    time.Duration
}

// LogValue makes a Summary one JSON object in the log.
func (s Summary) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("houses", s.Houses), slog.Int("failed", s.Failed), slog.Int("items", s.Items),
		slog.Int("partitions_created", len(s.Created)), slog.Int("partitions_dropped", len(s.Dropped)),
		slog.Int("took_seconds", int(s.Took.Round(time.Second).Seconds())),
	)
}

// Run brings the derived tables up to date once. A failed house doesn't stop
// the others; the error joins all failures.
func Run(ctx context.Context, raw *store.Raw, derived *store.Derived, now time.Time) (Summary, error) {
	start := time.Now()
	var sum Summary
	err := errors.Join(maintain(ctx, derived, now, &sum), updateHouses(ctx, raw, derived, &sum))
	sum.Took = time.Since(start)
	return sum, err
}

// maintain creates the partitions this run may need and applies retention.
func maintain(ctx context.Context, derived *store.Derived, now time.Time, sum *Summary) error {
	var err error
	if sum.Created, err = derived.EnsurePartitions(ctx, now.AddDate(0, 0, -partitionsBack), partitionDays); err != nil {
		return fmt.Errorf("creating partitions: %w", err)
	}
	if sum.Dropped, err = derived.ApplyRetention(ctx); err != nil {
		return fmt.Errorf("retention: %w", err)
	}
	return nil
}

func updateHouses(ctx context.Context, raw *store.Raw, derived *store.Derived, sum *Summary) error {
	houses, err := raw.HouseKeys(ctx)
	if err != nil {
		return fmt.Errorf("listing houses: %w", err)
	}
	var errs []error
	for _, key := range houses {
		if ctx.Err() != nil {
			return errors.Join(append(errs, ctx.Err())...)
		}
		items, err := updateNow(ctx, raw, derived, key)
		if err != nil {
			sum.Failed++
			errs = append(errs, fmt.Errorf("house key %d: %w", key, err))
			continue
		}
		sum.Houses++
		sum.Items += items
	}
	return errors.Join(errs...)
}

// updateNow rewrites a house's current prices and returns how many items it
// has. A house whose snapshots have all been deleted gets none, so its last
// prices don't outlive the raw data they came from.
func updateNow(ctx context.Context, raw *store.Raw, derived *store.Derived, houseKey int16) (int, error) {
	snaps, err := raw.LatestSnapshots(ctx, houseKey)
	if err != nil {
		return 0, fmt.Errorf("finding snapshots: %w", err)
	}
	var listings []auction.Listing
	for _, s := range snaps {
		found, err := raw.SnapshotListings(ctx, s)
		if err != nil {
			return 0, fmt.Errorf("reading snapshot %d: %w", s.ID, err)
		}
		for _, l := range found {
			listings = append(listings, l)
		}
	}
	items := analysis.Snapshot(listings)
	return len(items), derived.ReplaceItemNow(ctx, houseKey, oldest(snaps), items)
}

// oldest returns when the older snapshot was published: the two kinds update
// together, so they differ only when one is behind, and prices shouldn't look
// newer than they are.
func oldest(snaps []store.Snapshot) time.Time {
	var at time.Time
	for _, s := range snaps {
		if at.IsZero() || s.ObservedAt.Before(at) {
			at = s.ObservedAt
		}
	}
	return at
}
