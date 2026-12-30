package analyzer

import (
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // so days don't depend on the machine's time zone files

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
