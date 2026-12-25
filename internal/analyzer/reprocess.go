package analyzer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// Reprocess marks the hours and days from one local date through another, for
// Run to rebuild from raw. house is Blizzard's ID, or 0 for all. to defaults to
// today. It returns how many hours and days it marked.
func Reprocess(ctx context.Context, raw *store.Raw, derived *store.Derived, zone *time.Location, now time.Time, house int, from, to string) (hours, days int64, err error) {
	start, end, err := dateRange(from, to, now, zone)
	if err != nil {
		return 0, 0, err
	}
	oldest, err := historyStart(ctx, derived, now, store.DailyRetention)
	if err != nil {
		return 0, 0, err
	}
	if start.Before(oldest) {
		return 0, 0, fmt.Errorf("%s is too old to rebuild: its raw data is incomplete or gone; the oldest possible is %s",
			from, firstFullDay(oldest, zone).Format(time.DateOnly))
	}
	keys, err := houseKeys(ctx, raw, house)
	if err != nil {
		return 0, 0, err
	}
	return derived.MarkForRebuild(ctx, keys, start, end)
}

// dateRange returns the midnights in zone that a range of dates starts and
// ends at. The last date is included.
func dateRange(from, to string, now time.Time, zone *time.Location) (start, end time.Time, err error) {
	if to == "" {
		to = now.In(zone).Format(time.DateOnly)
	}
	first, err1 := time.ParseInLocation(time.DateOnly, from, zone)
	last, err2 := time.ParseInLocation(time.DateOnly, to, zone)
	if err := errors.Join(err1, err2); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if last.Before(first) {
		return time.Time{}, time.Time{}, fmt.Errorf("%s is before %s", to, from)
	}
	return first, last.AddDate(0, 0, 1), nil
}

// firstFullDay returns the first midnight in zone at or after t.
func firstFullDay(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.In(zone).Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, zone)
	if midnight.Before(t) {
		return midnight.AddDate(0, 0, 1)
	}
	return midnight
}

func houseKeys(ctx context.Context, raw *store.Raw, house int) ([]int16, error) {
	if house == 0 {
		return raw.HouseKeys(ctx)
	}
	key, err := raw.HouseKey(ctx, int64(house))
	return []int16{key}, err
}
