package analyzer

import (
	"context"
	"fmt"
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

// addHours adds a house's missing or marked commodity hours, oldest first,
// until the run's time is up.
func (r *run) addHours(ctx context.Context, houseKey int16, rebuild bool) error {
	since, err := historyStart(ctx, r.derived, r.now, store.HourlyRetention)
	if err != nil {
		return err
	}
	pending, err := r.derived.PendingHours(ctx, houseKey, since, rebuild)
	if err != nil {
		return fmt.Errorf("finding pending hours: %w", err)
	}
	// The snapshot just done is usually the next one's previous, so keep it.
	var last snapshot
	for i, p := range pending {
		if !time.Now().Before(r.stopAt) {
			r.sum.HoursLeft += len(pending) - i
			return nil
		}
		if last, err = r.addHour(ctx, p, last); err != nil {
			return fmt.Errorf("hour %s: %w", p.Snapshot.ObservedAt.Format(time.RFC3339), err)
		}
		r.sum.Hours++
	}
	return nil
}

// snapshot is a snapshot's listings, kept in memory.
type snapshot struct {
	id       int64
	listings map[int64]auction.Listing
}

// addHour stores one hour and returns its snapshot. last saves reading the
// previous one again.
func (r *run) addHour(ctx context.Context, p store.PendingHour, last snapshot) (snapshot, error) {
	previous := last.listings
	if last.id != p.Previous.ID {
		var err error
		if previous, err = r.raw.SnapshotListings(ctx, p.Previous); err != nil {
			return snapshot{}, fmt.Errorf("reading snapshot %d: %w", p.Previous.ID, err)
		}
	}
	current, err := r.raw.SnapshotListings(ctx, p.Snapshot)
	if err != nil {
		return snapshot{}, fmt.Errorf("reading snapshot %d: %w", p.Snapshot.ID, err)
	}
	return snapshot{id: p.Snapshot.ID, listings: current}, r.derived.SaveHour(ctx, p.Snapshot, analysis.Hour(previous, current))
}
