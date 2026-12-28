package analyzer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// historyDays is how far back history can be built. Raw keeps 29 days, but its
// first day can lack listings that were posted the day before.
const historyDays = 28

// historyStart returns the oldest time to add history for: any older and it would be
// incomplete, or the retention setting would delete it again.
func historyStart(ctx context.Context, derived *store.Derived, now time.Time, retention string) (time.Time, error) {
	keep, limited, err := derived.RetentionDays(ctx, retention)
	if err != nil {
		return time.Time{}, fmt.Errorf("reading %s: %w", retention, err)
	}
	days := historyDays
	if limited {
		days = min(days, keep)
	}
	return now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -days), nil
}

// addHours adds the houses' missing or marked commodity hours until the run's
// time is up. The house furthest behind goes first, so none waits forever.
func (r *run) addHours(ctx context.Context, houses []int16, rebuild bool) error {
	since, err := historyStart(ctx, r.derived, r.now, store.HourlyRetention)
	if err != nil {
		return err
	}
	pending := make(map[int16][]store.PendingHour, len(houses))
	err = r.eachHouse(ctx, houses, func(ctx context.Context, key int16) error {
		var err error
		if pending[key], err = r.derived.PendingHours(ctx, key, since, rebuild); err != nil {
			return fmt.Errorf("finding pending hours: %w", err)
		}
		return nil
	})
	return errors.Join(err, r.eachHouse(ctx, mostPending(pending), func(ctx context.Context, key int16) error {
		return r.addHouseHours(ctx, pending[key])
	}))
}

// mostPending returns the houses, the one with the most pending hours first.
func mostPending(pending map[int16][]store.PendingHour) []int16 {
	return slices.SortedFunc(maps.Keys(pending), func(a, b int16) int {
		return cmp.Or(cmp.Compare(len(pending[b]), len(pending[a])), cmp.Compare(a, b))
	})
}

// addHouseHours adds one house's pending hours, oldest first, a batch at a time.
func (r *run) addHouseHours(ctx context.Context, pending []store.PendingHour) error {
	for len(pending) > 0 {
		if !time.Now().Before(r.stopAt) {
			r.sum.HoursLeft += len(pending)
			return nil
		}
		n := batchSize(pending)
		if err := r.addBatch(ctx, pending[:n]); err != nil {
			return err
		}
		pending = pending[n:]
	}
	return nil
}

// batchTime is how much time one batch of hours may cover. All its listings are
// in memory at once.
const batchTime = 24 * time.Hour

// batchSize returns how many of the pending hours, at least one, are within
// batchTime of the first.
func batchSize(pending []store.PendingHour) int {
	end := pending[0].Snapshot.FetchedAt.Add(batchTime)
	n := slices.IndexFunc(pending, func(p store.PendingHour) bool { return !p.Snapshot.FetchedAt.Before(end) })
	if n < 0 {
		return len(pending)
	}
	return n
}

// addBatch stores some hours of one house. It reads their listings once: reading
// even a single snapshot goes through days of history.
func (r *run) addBatch(ctx context.Context, batch []store.PendingHour) error {
	versions, err := r.raw.ListingVersions(ctx, batch[0].Previous, batch[len(batch)-1].Snapshot)
	if err != nil {
		return fmt.Errorf("reading listings: %w", err)
	}
	// An hour's snapshot is usually the next one's previous, so keep it.
	var lastID int64
	var last map[int64]auction.Listing
	for _, p := range batch {
		previous := last
		if p.Previous.ID != lastID {
			previous = analysis.At(versions, p.Previous.ID)
		}
		current := analysis.At(versions, p.Snapshot.ID)
		if err := r.derived.SaveHour(ctx, p.Snapshot, analysis.Hour(previous, current)); err != nil {
			return fmt.Errorf("hour %s: %w", p.Snapshot.ObservedAt.Format(time.RFC3339), err)
		}
		r.sum.Hours++
		lastID, last = p.Snapshot.ID, current
	}
	return nil
}
