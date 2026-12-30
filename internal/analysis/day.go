package analysis

import (
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// ListingVersion is how a listing looked from one snapshot until just before
// another.
type ListingVersion struct {
	Listing  auction.Listing
	From, To int64 // snapshot IDs, which grow with time; To is 0 while it's still open
}

// At returns the listings in one snapshot, keyed by listing ID.
func At(versions []ListingVersion, snapshotID int64) map[int64]auction.Listing {
	out := map[int64]auction.Listing{}
	for _, v := range versions {
		if v.From <= snapshotID && (v.To == 0 || v.To > snapshotID) {
			out[v.Listing.ID] = v.Listing
		}
	}
	return out
}

// Prices are prices per unit in copper. A nil one is unknown.
type Prices struct {
	Low, P10, P25, Median     *int64
	Cost10, Cost100, Cost1000 *int64 // average when buying that many
}

// Sample is one item in one hour.
type Sample struct {
	Prices
	Units, UnitsNearLow, UnitsNew, UnitsUndercut int64
	Listings                                     int32
	Depth                                        Depth
	Block                                        int // of the local day, for Day
}

// Sample sums up an hour without its ladder. Only commodities can be bought in
// part, so only they have a cost.
func (h HourFacts) Sample(kind auction.Kind) Sample {
	s := Sample{
		Prices: Prices{
			Low: known(h.Percentile(0)), P10: known(h.Percentile(10)), P25: known(h.Percentile(25)), Median: known(h.Percentile(50)),
		},
		Units: h.Units, UnitsNearLow: h.UnitsNearLow(), UnitsNew: h.UnitsNew, UnitsUndercut: h.UnitsUndercut, Listings: h.Listings,
		Depth: h.Depth(),
	}
	if kind == auction.KindCommodity {
		s.Cost10, s.Cost100, s.Cost1000 = known(h.Cost(10)), known(h.Cost(100)), known(h.Cost(1000))
	}
	return s
}

func known(price int64, ok bool) *int64 {
	if !ok {
		return nil
	}
	return &price
}

// DayFacts is what one item did in one day. Prices, units and listings are
// medians of the hours it was listed; UnitsNew and UnitsUndercut are the day's
// totals, and Block isn't used.
type DayFacts struct {
	Sample
	LowMin, LowMax *int64 // range of the hourly lows
	LowP25, LowP75 *int64 // the hourly lows a quarter and three quarters of the way up
	SeveralPrices  bool   // in some hour; if not, Depth says no more than UnitsNearLow
	HoursListed    int
	HoursUndercut  int // hours with UnitsUndercut
	Blocks         [Blocks]BlockFacts
	Sales          Sales
}

// Day sums up an item's hours and what left the market. False means there was
// neither. An item can leave in the day's first hour, and then it was never listed.
func Day(hours []Sample, exits []Exit) (DayFacts, bool) {
	d := DayFacts{Sales: SalesOf(exits)}
	for _, h := range hours {
		d.UnitsNew += h.UnitsNew
		d.UnitsUndercut += h.UnitsUndercut
		if h.UnitsUndercut > 0 {
			d.HoursUndercut++
		}
	}
	listed := slices.DeleteFunc(slices.Clone(hours), func(h Sample) bool { return h.Listings == 0 })
	d.Blocks = blocksOf(listed, exits)
	if len(listed) == 0 {
		return d, len(exits) > 0
	}
	d.HoursListed = len(listed)
	d.Units = median(listed, func(h Sample) int64 { return h.Units })
	d.UnitsNearLow = median(listed, func(h Sample) int64 { return h.UnitsNearLow })
	d.Listings = median(listed, func(h Sample) int32 { return h.Listings })

	d.Depth = dayDepth(listed)
	d.SeveralPrices = slices.ContainsFunc(listed, func(h Sample) bool { return h.Depth.Steps > 1 })

	lows := prices(listed, func(h Sample) *int64 { return h.Low })
	d.Low = middle(lows)
	if len(lows) > 0 {
		last := len(lows) - 1
		d.LowMin, d.LowMax = &lows[0], &lows[last]
		d.LowP25, d.LowP75 = &lows[last/4], &lows[last-last/4]
	}
	d.P10 = middle(prices(listed, func(h Sample) *int64 { return h.P10 }))
	d.P25 = middle(prices(listed, func(h Sample) *int64 { return h.P25 }))
	d.Median = middle(prices(listed, func(h Sample) *int64 { return h.Median }))
	d.Cost10 = middle(prices(listed, func(h Sample) *int64 { return h.Cost10 }))
	d.Cost100 = middle(prices(listed, func(h Sample) *int64 { return h.Cost100 }))
	d.Cost1000 = middle(prices(listed, func(h Sample) *int64 { return h.Cost1000 }))
	return d, true
}

func dayDepth(listed []Sample) Depth {
	return Depth{
		Within2:   median(listed, func(h Sample) int64 { return h.Depth.Within2 }),
		Within5:   median(listed, func(h Sample) int64 { return h.Depth.Within5 }),
		Within25:  median(listed, func(h Sample) int64 { return h.Depth.Within25 }),
		Within50:  median(listed, func(h Sample) int64 { return h.Depth.Within50 }),
		Within100: median(listed, func(h Sample) int64 { return h.Depth.Within100 }),
		Largest:   median(listed, func(h Sample) int64 { return h.Depth.Largest }),
		Steps:     median(listed, func(h Sample) int32 { return h.Depth.Steps }),
	}
}

// median returns the middle value over one or more hours. Of two middle ones
// it takes the lower, so it's always a value that really occurred.
func median[T int32 | int64](hours []Sample, value func(Sample) T) T {
	all := make([]T, len(hours))
	for i, h := range hours {
		all[i] = value(h)
	}
	slices.Sort(all)
	return all[(len(all)-1)/2]
}

// prices returns the hours' known prices, lowest first.
func prices(hours []Sample, price func(Sample) *int64) []int64 {
	var out []int64
	for _, h := range hours {
		if p := price(h); p != nil {
			out = append(out, *p)
		}
	}
	slices.Sort(out)
	return out
}

// middle is median for sorted prices, or nil if there are none.
func middle(sorted []int64) *int64 {
	if len(sorted) == 0 {
		return nil
	}
	return &sorted[(len(sorted)-1)/2]
}
