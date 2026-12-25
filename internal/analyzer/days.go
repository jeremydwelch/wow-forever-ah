package analyzer

import (
	"context"
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // so days don't depend on the machine's time zone files

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// Zone returns the time zone a region's days are cut in (docs/decisions.md).
func Zone(region string) (*time.Location, error) {
	switch region {
	case "us":
		return time.LoadLocation("America/Los_Angeles")
	case "eu":
		return time.LoadLocation("Europe/Paris")
	}
	return nil, fmt.Errorf("no time zone for region %q", region)
}

// addDays adds a house's missing or marked finished days, oldest first, until
// the run's time is up.
func (r *run) addDays(ctx context.Context, houseKey int16, rebuild bool) error {
	since, err := historyStart(ctx, r.derived, r.now, store.DailyRetention)
	if err != nil {
		return err
	}
	snaps, err := r.raw.UsableSnapshots(ctx, houseKey, since)
	if err != nil {
		return fmt.Errorf("finding snapshots: %w", err)
	}
	built, err := r.derived.BuiltDays(ctx, houseKey)
	if err != nil {
		return fmt.Errorf("finding built days: %w", err)
	}
	pending := slices.DeleteFunc(finishedDays(snaps, r.zone, since), func(d time.Time) bool {
		current, exists := built[d]
		return current || exists != rebuild
	})
	for i, day := range pending {
		if !time.Now().Before(r.stopAt) {
			r.sum.DaysLeft += len(pending) - i
			return nil
		}
		if err := r.addDay(ctx, houseKey, day, snaps); err != nil {
			return fmt.Errorf("day %s: %w", day.Format(time.DateOnly), err)
		}
		r.sum.Days++
	}
	return nil
}

// localDay returns t's date in zone, as midnight UTC.
func localDay(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.In(zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// finishedDays returns the local days that have a snapshot and are followed by
// a later one, oldest first. Days that began before since are left out. The
// scrape after midnight still returns the hour before it, so the clock alone
// can't tell that a day is over.
func finishedDays(snaps []store.Snapshot, zone *time.Location, since time.Time) []time.Time {
	var days []time.Time
	for _, s := range snaps {
		days = append(days, localDay(s.ObservedAt, zone))
	}
	slices.SortFunc(days, time.Time.Compare)
	days = slices.Compact(days)
	if len(days) > 0 {
		days = days[:len(days)-1]
	}
	return slices.DeleteFunc(days, func(d time.Time) bool {
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zone).Before(since)
	})
}

// addDay builds one day from raw. snaps are the house's snapshots, oldest
// first.
func (r *run) addDay(ctx context.Context, houseKey int16, day time.Time, snaps []store.Snapshot) error {
	// Both kinds go in one map, in case Blizzard moves an item from one to the
	// other during the day.
	hours := map[analysis.Key][]analysis.Sample{}
	counts := map[auction.Kind]int{}
	for _, kind := range auction.Kinds {
		before, during := ofDay(snaps, kind, day, r.zone)
		counts[kind] = len(during)
		if err := r.addSamples(ctx, hours, before, during); err != nil {
			return err
		}
	}
	items := make(map[analysis.Key]analysis.DayFacts, len(hours))
	for k, h := range hours {
		if f, listed := analysis.Day(h); listed {
			items[k] = f
		}
	}
	return r.derived.SaveDay(ctx, store.HouseDay{
		HouseKey: houseKey, Day: day, Items: items,
		RegularHours: counts[auction.KindRegular], CommodityHours: counts[auction.KindCommodity],
	})
}

// ofDay returns one kind's snapshots during a day, and the last one before it,
// or nil if there is none.
func ofDay(snaps []store.Snapshot, kind auction.Kind, day time.Time, zone *time.Location) (before *store.Snapshot, during []store.Snapshot) {
	for _, s := range snaps {
		if s.Kind != kind {
			continue
		}
		switch d := localDay(s.ObservedAt, zone); {
		case d.Before(day):
			before = &s
		case d.Equal(day):
			during = append(during, s)
		}
	}
	return before, during
}

// addSamples adds every item's facts in each snapshot to hours. Without a
// snapshot before the first, nothing in the first counts as new.
func (r *run) addSamples(ctx context.Context, hours map[analysis.Key][]analysis.Sample, before *store.Snapshot, during []store.Snapshot) error {
	if len(during) == 0 {
		return nil
	}
	first := during[0]
	if before != nil {
		first = *before
	}
	versions, err := r.raw.ListingVersions(ctx, first, during[len(during)-1])
	if err != nil {
		return fmt.Errorf("reading listings: %w", err)
	}
	previous := analysis.At(versions, first.ID)
	for _, s := range during {
		current := analysis.At(versions, s.ID)
		for k, h := range analysis.Hour(previous, current) {
			hours[k] = append(hours[k], h.Sample(s.Kind))
		}
		previous = current
	}
	return nil
}
