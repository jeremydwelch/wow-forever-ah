package analyzer

import (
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

// backtestDays is how many days a backtest tests.
const backtestDays = 7

// Backtest checks sales a day against what sold in a house on its last days, newest
// first, until budget is used up. house is Blizzard's ID. It writes nothing.
func Backtest(ctx context.Context, raw *store.Raw, derived *store.Derived, zone *time.Location, now time.Time, budget time.Duration, house int) (analysis.Backtest, error) {
	var out analysis.Backtest
	stopAt := time.Now().Add(budget)
	key, err := raw.HouseKey(ctx, int64(house))
	if err != nil {
		return out, err
	}
	b := backtest{raw: raw, derived: derived, zone: zone, house: key}
	days, err := b.days(ctx, now)
	if err != nil {
		return out, err
	}
	for _, day := range days {
		if !time.Now().Before(stopAt) {
			break
		}
		tested, err := b.test(ctx, day, &out)
		if err != nil {
			return out, fmt.Errorf("day %s: %w", day.Format(time.DateOnly), err)
		}
		if !tested {
			break // the days before it have even less history
		}
		out.Days++
	}
	if out.Days == 0 {
		return out, errors.New("no day to test: it takes 7 days with sales, then the day to test and one more")
	}
	return out, nil
}

type backtest struct {
	raw     *store.Raw
	derived *store.Derived
	zone    *time.Location
	house   int16
	snaps   []store.Snapshot
}

// days returns the days to test, newest first. A listing posted on one can still
// sell on the next, so that one must be finished too.
func (b *backtest) days(ctx context.Context, now time.Time) ([]time.Time, error) {
	since, err := historyStart(ctx, b.derived, now, store.DailyRetention)
	if err != nil {
		return nil, err
	}
	if b.snaps, err = b.raw.UsableSnapshots(ctx, b.house, since); err != nil {
		return nil, fmt.Errorf("finding snapshots: %w", err)
	}
	built, err := b.derived.BuiltDays(ctx, b.house)
	if err != nil {
		return nil, fmt.Errorf("finding built days: %w", err)
	}
	finished := finishedDays(b.snaps, b.zone, since)
	days := slices.DeleteFunc(slices.Clone(finished), func(d time.Time) bool {
		return !built[d] || !slices.ContainsFunc(finished, d.AddDate(0, 0, 1).Equal)
	})
	slices.Reverse(days)
	return days[:min(len(days), backtestDays)], nil
}

// test adds one day to out, or returns false if too few days came before it.
func (b *backtest) test(ctx context.Context, day time.Time, out *analysis.Backtest) (bool, error) {
	yesterday := day.AddDate(0, 0, -1)
	before, err := b.derived.MarketDays(ctx, b.house, yesterday, analysis.MarketDays)
	if err != nil {
		return false, fmt.Errorf("reading the days before: %w", err)
	}
	if before.SalesDays < analysis.MinSalesDays {
		return false, nil
	}
	lows, err := b.derived.MarketDays(ctx, b.house, yesterday, 1)
	if err != nil {
		return false, fmt.Errorf("reading the day before: %w", err)
	}
	result, err := b.derived.MarketDays(ctx, b.house, day, 1)
	if err != nil {
		return false, fmt.Errorf("reading the day: %w", err)
	}

	products := make(map[analysis.Key]analysis.Product, len(before.Days))
	for k, days := range before.Days {
		stackable := before.Stackable[k.ItemID]
		v := analysis.MarketValueOf(days, before.SalesDays, stackable)
		p := analysis.Product{Worth: v.SaleMedian, Buyers: v.Buyers, SalesDays: before.SalesDays, Lowest: only(lows.Days[k]).Low}
		products[k] = p
		out.Of(stackable).AddDay(p, days, stackable, only(result.Days[k]))
	}
	posts, err := b.posts(ctx, day)
	if err != nil {
		return false, err
	}
	for _, p := range posts {
		out.Of(before.Stackable[p.Key.ItemID]).AddPost(products[p.Key], *p)
	}
	return true, nil
}

// only returns an item's one day, or an empty one if it wasn't there.
func only(days []analysis.MarketDay) analysis.MarketDay {
	if len(days) == 0 {
		return analysis.MarketDay{}
	}
	return days[0]
}

// posts follows the listings posted on a day until the end of the next. It reads one
// kind at a time, to need less memory.
func (b *backtest) posts(ctx context.Context, day time.Time) ([]*analysis.Post, error) {
	var out []*analysis.Post
	for _, kind := range auction.Kinds {
		w := work{house: b.house, day: day, buildDay: true, snaps: b.snaps}
		next := w
		next.day = day.AddDate(0, 0, 1)
		posted := w.steps(kind, b.zone)
		steps := slices.Concat(posted, next.steps(kind, b.zone))
		if len(steps) == 0 {
			continue
		}
		first, last := steps[0].Previous, steps[len(steps)-1].Snapshot
		read, err := b.raw.ListingVersions(ctx, []store.Window{{First: first, Last: last, Ages: true}})
		if err != nil {
			return nil, fmt.Errorf("reading listings: %w", err)
		}
		versions := read[store.Series{HouseKey: b.house, Kind: kind}]
		births := analysis.BirthsForDay(versions, w.snapshotTimes(kind), first.ObservedAt, last.ObservedAt)
		posts := analysis.Posts{}
		previous := analysis.Moment{At: first.ObservedAt, Listings: analysis.At(versions, first.ID)}
		for i, step := range steps {
			current := analysis.Moment{At: step.Snapshot.ObservedAt, Listings: analysis.At(versions, step.Snapshot.ID)}
			posts.Leave(analysis.Exits(kind, previous, current, births))
			if i < len(posted) {
				posts.Add(current, births)
			}
			previous = current
		}
		out = slices.AppendSeq(out, maps.Values(posts))
	}
	return out, nil
}
