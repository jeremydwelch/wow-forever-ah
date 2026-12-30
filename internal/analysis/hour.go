package analysis

import "github.com/jeremydwelch/wow-forever-ah/internal/auction"

// Version is raised when the logic here changes, so stored rows say which
// logic made them. 0 is taken: it marks rows to rebuild.
const Version int16 = 5

// HourFacts is what one item did in one hour.
type HourFacts struct {
	Facts
	UnitsNew      int64 // units in listings that weren't in the previous snapshot
	UnitsUndercut int64 // of those, the ones below the previous snapshot's lowest price
}

// Hour compares a snapshot with the one before it, both keyed by listing ID. An
// item that was only in the previous one gets an entry without units, to show
// that it ran out.
func Hour(previous, current map[int64]auction.Listing) map[Key]HourFacts {
	out := map[Key]HourFacts{}
	lows := map[Key]int64{}
	for _, l := range previous {
		k := KeyOf(l)
		out[k] = HourFacts{}
		if price, ok := UnitPrice(l); ok {
			keepLowest(lows, k, price)
		}
	}
	listings := make([]auction.Listing, 0, len(current))
	for _, l := range current {
		listings = append(listings, l)
	}
	for k, f := range Snapshot(listings) {
		out[k] = HourFacts{Facts: f}
	}
	for id, l := range current {
		if _, listed := previous[id]; !listed {
			k := KeyOf(l)
			h := out[k]
			h.UnitsNew += int64(l.Quantity)
			if low, priced := lows[k]; priced && cheaperThan(l, low) {
				h.UnitsUndercut += int64(l.Quantity)
			}
			out[k] = h
		}
	}
	return out
}

// keepLowest lowers an item's price in lows, or adds it.
func keepLowest(lows map[Key]int64, k Key, price int64) {
	if low, seen := lows[k]; !seen || price < low {
		lows[k] = price
	}
}

func cheaperThan(l auction.Listing, price int64) bool {
	p, ok := UnitPrice(l)
	return ok && p < price
}
