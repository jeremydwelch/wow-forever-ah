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
	Houses    int // current prices updated
	Failed    int // houses with an error
	Items     int // rows in item_now
	Hours     int // commodity hours added
	HoursLeft int // still to do, because time ran out
	Days      int // house-days added
	DaysLeft  int
	Values    int // market values worked out
	Profits   int // recipes with a profit, over all houses
	Created   []string
	Dropped   []string
	NowTook   time.Duration // time spent on current prices, before any history
	Took      time.Duration
}

// LogValue makes a Summary one JSON object in the log.
func (s Summary) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("houses", s.Houses), slog.Int("failed", s.Failed), slog.Int("items", s.Items),
		slog.Int("hours", s.Hours), slog.Int("hours_left", s.HoursLeft),
		slog.Int("days", s.Days), slog.Int("days_left", s.DaysLeft), slog.Int("values", s.Values), slog.Int("profits", s.Profits),
		slog.Int("partitions_created", len(s.Created)), slog.Int("partitions_dropped", len(s.Dropped)),
		slog.Int("now_seconds", int(s.NowTook.Round(time.Second).Seconds())),
		slog.Int("took_seconds", int(s.Took.Round(time.Second).Seconds())),
	)
}

// run is the state of one Run.
type run struct {
	raw     *store.Raw
	derived *store.Derived
	now     time.Time
	zone    *time.Location
	stopAt  time.Time // start no more history after this
	sum     Summary
}

// Run brings the derived tables up to date once. Current prices come first.
// Then it adds missing history until budget is used up, and leaves the rest to
// the next run. A failed house doesn't stop the others; the error joins all
// failures. Days start at midnight in zone.
func Run(ctx context.Context, raw *store.Raw, derived *store.Derived, zone *time.Location, now time.Time, budget time.Duration) (Summary, error) {
	start := time.Now()
	r := &run{raw: raw, derived: derived, now: now, zone: zone, stopAt: start.Add(budget)}
	err := r.all(ctx)
	r.sum.Took = time.Since(start)
	return r.sum, err
}

func (r *run) all(ctx context.Context) error {
	houses, err := r.raw.HouseKeys(ctx)
	if err != nil {
		return fmt.Errorf("listing houses: %w", err)
	}
	return errors.Join(
		r.maintain(ctx),
		r.updateNow(ctx, houses),
		r.craftProfits(ctx, houses), // before history, so profits match the prices beside them
		r.history(ctx, houses),
		r.marketValues(ctx, houses),
	)
}

// eachHouse calls update for every house and joins the errors.
func (r *run) eachHouse(ctx context.Context, houses []int16, update func(context.Context, int16) error) error {
	var errs []error
	for _, key := range houses {
		if ctx.Err() != nil {
			return errors.Join(append(errs, ctx.Err())...)
		}
		if err := update(ctx, key); err != nil {
			r.sum.Failed++
			errs = append(errs, fmt.Errorf("house key %d: %w", key, err))
		}
	}
	return errors.Join(errs...)
}

// maintain creates the partitions this run may need and applies retention.
func (r *run) maintain(ctx context.Context) error {
	var err error
	if r.sum.Created, err = r.derived.EnsurePartitions(ctx, r.now.AddDate(0, 0, -partitionsBack), partitionDays); err != nil {
		return fmt.Errorf("creating partitions: %w", err)
	}
	if r.sum.Dropped, err = r.derived.ApplyRetention(ctx); err != nil {
		return fmt.Errorf("retention: %w", err)
	}
	return nil
}

// updateNow rewrites every house's current prices, from one read of all their
// latest snapshots.
func (r *run) updateNow(ctx context.Context, houses []int16) error {
	start := time.Now()
	defer func() { r.sum.NowTook = time.Since(start) }()
	latest := map[int16][]store.Snapshot{}
	var windows []store.Window
	findErr := r.eachHouse(ctx, houses, func(ctx context.Context, key int16) error {
		snaps, err := r.raw.LatestSnapshots(ctx, key)
		if err != nil {
			return fmt.Errorf("finding snapshots: %w", err)
		}
		latest[key] = snaps
		for _, s := range snaps {
			windows = append(windows, store.Window{First: s, Last: s})
		}
		return nil
	})
	versions, err := r.raw.ListingVersions(ctx, windows)
	if err != nil {
		r.sum.Failed += len(latest)
		return errors.Join(findErr, fmt.Errorf("reading current listings: %w", err))
	}
	return errors.Join(findErr, r.eachHouse(ctx, houses, func(ctx context.Context, key int16) error {
		snaps, found := latest[key]
		if !found {
			return nil // already reported
		}
		return r.saveNow(ctx, key, snaps, versions)
	}))
}

// saveNow stores one house's current prices. A house whose snapshots have all
// been deleted gets none, so its last prices don't outlive the raw data they
// came from.
func (r *run) saveNow(ctx context.Context, houseKey int16, snaps []store.Snapshot, versions map[store.Series][]analysis.ListingVersion) error {
	var listings []auction.Listing
	for _, s := range snaps {
		for _, l := range analysis.At(versions[store.Series{HouseKey: houseKey, Kind: s.Kind}], s.ID) {
			listings = append(listings, l)
		}
	}
	items := analysis.Snapshot(listings)
	if err := r.derived.ReplaceItemNow(ctx, houseKey, oldest(snaps), items); err != nil {
		return err
	}
	r.sum.Houses++
	r.sum.Items += len(items)
	return nil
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
