package analyzer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// historyDays is how far back history can be built. Raw keeps 29 days, but its
// first day can lack listings that were posted the day before.
const historyDays = 28

// passListings limits how many listings the houses of one pass have together,
// because two days of all their changes are in memory at once: the day itself and
// the one before, for ages. A bigger house gets a pass to itself.
const passListings = 300_000

// work is what one house still needs for one local day: the day itself, some of
// its commodity hours, or both.
type work struct {
	house    int16
	day      time.Time // as localDay returns it
	buildDay bool
	hours    []store.PendingHour // oldest first
	snaps    []store.Snapshot    // all of the house's, oldest first
}

// history adds the missing hours and days, and after those the ones Reprocess
// marked, until the run's time is up. Today comes first, so current graphs don't
// wait for a backlog, and then the oldest day.
func (r *run) history(ctx context.Context, houses []int16) error {
	var errs []error
	for _, rebuild := range []bool{false, true} {
		var todo []work
		errs = append(errs, r.eachHouse(ctx, houses, func(ctx context.Context, key int16) error {
			found, err := r.findWork(ctx, key, rebuild)
			todo = append(todo, found...)
			return err
		}))
		for _, pass := range passes(todo, localDay(r.now, r.zone), r.zone) {
			if ctx.Err() != nil {
				return errors.Join(append(errs, ctx.Err())...)
			}
			if !time.Now().Before(r.stopAt) {
				r.leave(pass)
				continue
			}
			errs = append(errs, r.runPass(ctx, pass))
		}
	}
	return errors.Join(errs...)
}

// leave counts work for the next run.
func (r *run) leave(pass []work) {
	for _, w := range pass {
		r.sum.HoursLeft += len(w.hours)
		if w.buildDay {
			r.sum.DaysLeft++
		}
	}
}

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

// findWork returns what a house is missing, or with rebuild what's marked.
func (r *run) findWork(ctx context.Context, house int16, rebuild bool) ([]work, error) {
	daysFrom, err := historyStart(ctx, r.derived, r.now, store.DailyRetention)
	if err != nil {
		return nil, err
	}
	hoursFrom, err := historyStart(ctx, r.derived, r.now, store.HourlyRetention)
	if err != nil {
		return nil, err
	}
	snaps, err := r.raw.UsableSnapshots(ctx, house, daysFrom)
	if err != nil {
		return nil, fmt.Errorf("finding snapshots: %w", err)
	}
	built, err := r.derived.BuiltDays(ctx, house)
	if err != nil {
		return nil, fmt.Errorf("finding built days: %w", err)
	}
	hours, err := r.derived.PendingHours(ctx, house, hoursFrom, rebuild)
	if err != nil {
		return nil, fmt.Errorf("finding pending hours: %w", err)
	}
	days := slices.DeleteFunc(finishedDays(snaps, r.zone, daysFrom), func(d time.Time) bool {
		current, exists := built[d]
		return current || exists != rebuild
	})
	return combine(house, days, hours, snaps, r.zone), nil
}

// combine puts a house's pending days and hours together by local day.
func combine(house int16, days []time.Time, hours []store.PendingHour, snaps []store.Snapshot, zone *time.Location) []work {
	byDay := map[time.Time]*work{}
	on := func(day time.Time) *work {
		if byDay[day] == nil {
			byDay[day] = &work{house: house, day: day, snaps: snaps}
		}
		return byDay[day]
	}
	for _, d := range days {
		on(d).buildDay = true
	}
	for _, h := range hours {
		w := on(localDay(h.Snapshot.ObservedAt, zone))
		w.hours = append(w.hours, h)
	}
	out := make([]work, 0, len(byDay))
	for _, w := range byDay {
		out = append(out, *w)
	}
	return out
}

// passes groups the work so that each group can share one read: houses on the
// same day, up to passListings. Today's come first, then the oldest day.
func passes(todo []work, today time.Time, zone *time.Location) [][]work {
	rank := func(w work) int {
		if w.day.Equal(today) {
			return 0
		}
		return 1
	}
	slices.SortFunc(todo, func(a, b work) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), a.day.Compare(b.day), cmp.Compare(a.house, b.house))
	})
	var out [][]work
	size := 0
	for _, w := range todo {
		n := w.listings(zone)
		if last := len(out) - 1; last >= 0 && out[last][0].day.Equal(w.day) && size+n <= passListings {
			out[last] = append(out[last], w)
			size += n
			continue
		}
		out, size = append(out, []work{w}), n
	}
	return out
}

// kinds returns the kinds of listings the work needs. Hours are only kept for
// commodities.
func (w work) kinds() []auction.Kind {
	if w.buildDay {
		return auction.Kinds
	}
	return []auction.Kind{auction.KindCommodity}
}

// listings returns how many listings the house had that day at most.
func (w work) listings(zone *time.Location) int {
	total := 0
	for _, kind := range w.kinds() {
		most := 0
		_, during := ofDay(w.snaps, kind, w.day, zone)
		for _, s := range during {
			most = max(most, int(s.Listings))
		}
		total += most
	}
	return total
}

// steps returns the snapshots of one kind to go through, each with the one
// before it. The first may have none, and is then compared with itself, so that
// nothing in it counts as new.
func (w work) steps(kind auction.Kind, zone *time.Location) []store.PendingHour {
	if !w.buildDay {
		return w.hours
	}
	before, during := ofDay(w.snaps, kind, w.day, zone)
	steps := make([]store.PendingHour, len(during))
	for i, s := range during {
		steps[i] = store.PendingHour{Snapshot: s, Previous: s}
		if i > 0 {
			steps[i].Previous = during[i-1]
		} else if before != nil {
			steps[i].Previous = *before
		}
	}
	return steps
}

// runPass reads what all the work needs at once, then saves it house by house.
func (r *run) runPass(ctx context.Context, pass []work) error {
	var windows []store.Window
	for _, w := range pass {
		for _, kind := range w.kinds() {
			if steps := w.steps(kind, r.zone); len(steps) > 0 {
				windows = append(windows, store.Window{First: steps[0].Previous, Last: steps[len(steps)-1].Snapshot, Ages: w.buildDay})
			}
		}
	}
	day := pass[0].day.Format(time.DateOnly)
	versions, err := r.raw.ListingVersions(ctx, windows)
	if err != nil {
		r.sum.Failed += len(pass)
		return fmt.Errorf("day %s: reading listings: %w", day, err)
	}
	var errs []error
	for _, w := range pass {
		if err := r.save(ctx, w, versions); err != nil {
			r.sum.Failed++
			errs = append(errs, fmt.Errorf("day %s: house key %d: %w", day, w.house, err))
		}
	}
	return errors.Join(errs...)
}

// save builds and stores one house's hours and day. It removes what it has used
// from versions, to free the memory.
func (r *run) save(ctx context.Context, w work, versions map[store.Series][]analysis.ListingVersion) error {
	// Both kinds go in one map, in case Blizzard moves an item from one to the
	// other during the day.
	day := dayParts{samples: map[analysis.Key][]analysis.Sample{}, exits: map[analysis.Key][]analysis.Exit{}}
	counts := map[auction.Kind]int{}
	for _, kind := range w.kinds() {
		series := store.Series{HouseKey: w.house, Kind: kind}
		steps := w.steps(kind, r.zone)
		counts[kind] = len(steps)
		if err := r.replay(ctx, w, steps, versions[series], day); err != nil {
			return err
		}
		delete(versions, series)
	}
	if !w.buildDay {
		return nil
	}
	items := make(map[analysis.Key]analysis.DayFacts, len(day.samples))
	for k, hours := range day.samples {
		if f, any := analysis.Day(hours, day.exits[k]); any {
			items[k] = f
		}
	}
	if err := r.derived.SaveDay(ctx, store.HouseDay{
		HouseKey: w.house, Day: w.day, Items: items,
		RegularHours: counts[auction.KindRegular], CommodityHours: counts[auction.KindCommodity],
	}); err != nil {
		return err
	}
	r.sum.Days++
	return nil
}

// dayParts is what a day is summed up from, by item.
type dayParts struct {
	samples map[analysis.Key][]analysis.Sample
	exits   map[analysis.Key][]analysis.Exit
}

// add adds one snapshot, taken in the given block of the day.
func (d dayParts) add(kind auction.Kind, block int, facts map[analysis.Key]analysis.HourFacts, exits []analysis.Exit) {
	for k, h := range facts {
		s := h.Sample(kind)
		s.Block = block
		d.samples[k] = append(d.samples[k], s)
	}
	for _, e := range exits {
		e.Block = block
		k := analysis.KeyOf(e.Listing)
		d.exits[k] = append(d.exits[k], e)
	}
}

// snapshotTimes returns one kind's snapshots, oldest first.
func (w work) snapshotTimes(kind auction.Kind) []analysis.SnapshotTime {
	var out []analysis.SnapshotTime
	for _, s := range w.snaps {
		if s.Kind == kind {
			out = append(out, analysis.SnapshotTime{ID: s.ID, At: s.ObservedAt})
		}
	}
	return out
}

// replay goes through the snapshots, stores the hours that are pending and, for a
// day, adds every item's facts and sales to it.
func (r *run) replay(ctx context.Context, w work, steps []store.PendingHour, versions []analysis.ListingVersion, day dayParts) error {
	pending := map[int64]bool{}
	for _, h := range w.hours {
		pending[h.Snapshot.ID] = true
	}
	var births analysis.Births
	if w.buildDay && len(steps) > 0 {
		first := steps[0].Previous
		births = analysis.BirthsOf(versions, w.snapshotTimes(first.Kind))
		versions = slices.DeleteFunc(versions, func(v analysis.ListingVersion) bool { return v.To != 0 && v.To <= first.ID })
	}
	// A step's snapshot is usually the next one's previous, so keep it.
	var lastID int64
	var last map[int64]auction.Listing
	for _, step := range steps {
		previous := last
		if step.Previous.ID != lastID {
			previous = analysis.At(versions, step.Previous.ID)
		}
		current := analysis.At(versions, step.Snapshot.ID)
		facts := analysis.Hour(previous, current)
		if pending[step.Snapshot.ID] {
			if err := r.derived.SaveHour(ctx, step.Snapshot, facts); err != nil {
				return fmt.Errorf("hour %s: %w", step.Snapshot.ObservedAt.Format(time.RFC3339), err)
			}
			r.sum.Hours++
		}
		if w.buildDay {
			kind := step.Snapshot.Kind
			block := analysis.BlockOf(step.Snapshot.ObservedAt, r.zone)
			day.add(kind, block, facts, analysis.Exits(kind, analysis.Moment{At: step.Previous.ObservedAt, Listings: previous},
				analysis.Moment{At: step.Snapshot.ObservedAt, Listings: current}, births))
		}
		lastID, last = step.Snapshot.ID, current
	}
	return nil
}
