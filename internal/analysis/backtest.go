package analysis

import (
	"fmt"
	"log/slog"
	"time"
)

// Backtest compares the sales a day the site would have shown with what then sold
// (docs/design/analyzer.md#backtest).
type Backtest struct {
	Days             int // tested
	Stackable, Other DemandTest
}

// DemandTest is how sales a day did for one kind of item.
type DemandTest struct {
	Reached  Score // items with buyers on a dependable day: did that many units sell?
	Slow     Score // items that may not sell in a day: did any?
	Sure     Score // like Reached, but at any price and counting only units that sold for sure
	Relisted Score // units sold: are they maybe relists?

	Shown     PostScore // listings of no more units than the site shows
	Shares    [len(shareLimits) + 1]PostScore
	SlowPosts PostScore // listings of items that may not sell in a day
}

// Of returns the test for one kind of item.
func (b *Backtest) Of(stackable bool) *DemandTest {
	if stackable {
		return &b.Stackable
	}
	return &b.Other
}

// shareLimits divide listings by their size, in percent of the item's buyers on a
// dependable day. The last group is for bigger ones.
var shareLimits = [...]int64{5, 10, 25, 50, 100}

// Score counts how often something was true.
type Score struct{ Tests, True int64 }

func (s *Score) add(ok bool) {
	s.Tests++
	if ok {
		s.True++
	}
}

// PostScore counts what became of listings.
type PostScore struct {
	Listings int64
	Sold     int64 // all of it within a day
	Pulled   int64 // left early without selling out: cancelled, or it isn't clear
	Relisted int64 // of those sold, the ones that may be relists
}

func (s *PostScore) add(p Post) {
	s.Listings++
	switch {
	case p.Sold >= p.Units:
		s.Sold++
		if p.Relisted {
			s.Relisted++
		}
	case p.Pulled:
		s.Pulled++
	}
}

// AddDay tests an item on one day. before is the days product comes from, and its
// Lowest is the usual lowest price of the last of them.
func (t *DemandTest) AddDay(product Product, before []MarketDay, stackable bool, day MarketDay) {
	var sold int64
	for _, s := range day.Sold {
		sold += s.Units
	}
	t.Relisted.Tests += sold
	t.Relisted.True += day.Relisted

	sure := make([]int64, len(before))
	for i, d := range before {
		sure[i] = d.Sure
	}
	if b := buyersAt(0, sure, enoughDays(product.SalesDays, stackable)); b.Units > 0 {
		t.Sure.add(day.Sure >= b.Units)
	}

	price, asking, ok := product.SalePrice()
	if asking || !ok {
		return
	}
	var reached int64
	for _, s := range day.Sold {
		if s.Price >= price {
			reached += s.Units
		}
	}
	if b := product.buyers(); b.Units > 0 {
		t.Reached.add(reached >= b.Units)
	} else {
		t.Slow.add(reached > 0)
	}
}

// AddPost tests a listing. One above the item's worth is left out: the site wouldn't
// have suggested that price.
func (t *DemandTest) AddPost(product Product, p Post) {
	if product.Worth == nil || p.Price > *product.Worth {
		return
	}
	product.Lowest = &p.Price
	demand, known := product.Demand()
	if !known {
		return
	}
	buyers := product.buyers().Units
	if buyers == 0 {
		t.SlowPosts.add(p)
		return
	}
	if p.Units <= demand.Units {
		t.Shown.add(p)
	}
	group := 0
	for group < len(shareLimits) && p.Units*100 > shareLimits[group]*buyers {
		group++
	}
	t.Shares[group].add(p)
}

// Post is a 24-hour listing that was its item's cheapest when it was first seen,
// and what became of it.
type Post struct {
	Key      Key
	Price    int64 // per unit
	Units    int64
	Sold     int64
	Pulled   bool
	Relisted bool
}

// Posts are the listings a backtest follows, by ID.
type Posts map[int64]*Post

const (
	veryLong = 4 // the time left of a new 24-hour auction

	// A listing that's gone after this long may have expired.
	fullDay = 24*time.Hour - maxGap/2
)

// Add starts to follow the listings first seen in now that count as a Post. births
// must have price bands.
func (p Posts) Add(now Moment, births Births) {
	for id, l := range now.Listings {
		birth := births[id]
		price, priced := UnitPrice(l)
		if !priced || l.Bid != nil || !birth.known() || !birth.Seen.Equal(now.At) || birth.Band != AtLowest || birth.TimeLeft != veryLong {
			continue
		}
		p[id] = &Post{Key: KeyOf(l), Price: price, Units: int64(l.Quantity)}
	}
}

// Leave records what left.
func (p Posts) Leave(exits []Exit) {
	for _, e := range exits {
		post := p[e.Listing.ID]
		switch {
		case post == nil:
		case e.Outcome == Sold:
			post.Sold += int64(e.Units)
			post.Relisted = post.Relisted || e.Relisted
		case e.Listed < fullDay:
			post.Pulled = true
		}
	}
}

// LogValue makes a Backtest one JSON object in the log.
func (b Backtest) LogValue() slog.Value {
	return slog.GroupValue(slog.Int("days", b.Days), slog.Any("stackable", b.Stackable), slog.Any("other", b.Other))
}

// LogValue names the results. "of" is how many were tested.
func (t DemandTest) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.Any("reached", t.Reached), slog.Any("slow_sold_any", t.Slow), slog.Any("sure_reached", t.Sure),
		slog.Any("units_maybe_relists", t.Relisted), slog.Any("listings_as_shown", t.Shown),
	}
	for i, s := range t.Shares {
		name := "listings_over_100_percent"
		if i < len(shareLimits) {
			name = fmt.Sprintf("listings_to_%d_percent", shareLimits[i])
		}
		attrs = append(attrs, slog.Any(name, s))
	}
	return slog.GroupValue(append(attrs, slog.Any("listings_slow", t.SlowPosts))...)
}

// LogValue gives the percentage, to a tenth.
func (s Score) LogValue() slog.Value {
	return slog.GroupValue(slog.Int64("of", s.Tests), slog.Float64("percent", percentOf(s.True, s.Tests)))
}

// LogValue gives percentages, to a tenth. The rest was still listed after a day.
func (s PostScore) LogValue() slog.Value {
	return slog.GroupValue(slog.Int64("of", s.Listings), slog.Float64("sold_percent", percentOf(s.Sold, s.Listings)),
		slog.Float64("pulled_percent", percentOf(s.Pulled, s.Listings)), slog.Float64("maybe_relists_percent", percentOf(s.Relisted, s.Listings)))
}

func percentOf(part, all int64) float64 {
	if all == 0 {
		return 0
	}
	return float64(part*1000/all) / 10
}
