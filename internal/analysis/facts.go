// Package analysis works out what the market looked like from listings. It is
// pure: no database, no clock.
package analysis

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// Key identifies an item and its variant within a house.
type Key struct {
	ItemID  int32
	Variant string // bonus lists, sorted and joined with commas; "" for none
}

// KeyOf returns the key a listing is counted under.
func KeyOf(l auction.Listing) Key {
	ids := slices.Sorted(slices.Values(l.BonusLists))
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(int(id))
	}
	return Key{ItemID: l.ItemID, Variant: strings.Join(parts, ",")}
}

// Step is how many units are for sale at one price.
type Step struct {
	Price int64 // copper per unit
	Units int64
}

// Facts is the price and supply of one item in one snapshot.
type Facts struct {
	Listings int32
	Units    int64  // includes listings without a buyout
	Ladder   []Step // cheapest first, one step per price; empty if nothing has a buyout
}

// Snapshot returns the facts for every item in one snapshot's listings.
func Snapshot(listings []auction.Listing) map[Key]Facts {
	out := map[Key]Facts{}
	for _, l := range listings {
		k := KeyOf(l)
		f := out[k]
		f.Listings++
		f.Units += int64(l.Quantity)
		if price, ok := UnitPrice(l); ok {
			f.Ladder = append(f.Ladder, Step{Price: price, Units: int64(l.Quantity)})
		}
		out[k] = f
	}
	for k, f := range out {
		f.Ladder = mergeSteps(f.Ladder)
		out[k] = f
	}
	return out
}

// UnitPrice returns a listing's price per unit in copper, or false if it can
// only be bid on.
func UnitPrice(l auction.Listing) (int64, bool) {
	switch {
	case l.Quantity <= 0:
		return 0, false
	case l.UnitPrice != nil:
		return *l.UnitPrice, true
	case l.Buyout != nil:
		return divUp(*l.Buyout, int64(l.Quantity)), true
	}
	return 0, false
}

// mergeSteps sorts steps by price and joins those with the same price.
func mergeSteps(steps []Step) []Step {
	slices.SortFunc(steps, func(a, b Step) int { return cmp.Compare(a.Price, b.Price) })
	out := steps[:0]
	for _, s := range steps {
		if n := len(out); n > 0 && out[n-1].Price == s.Price {
			out[n-1].Units += s.Units
			continue
		}
		out = append(out, s)
	}
	return out
}

// Percentile returns the price that at least p percent of the units with a
// buyout cost no more than, so 0 is the lowest price and 50 the median. It is
// always a price someone is asking. False means there is no price.
func (f Facts) Percentile(p int64) (int64, bool) {
	var total int64
	for _, s := range f.Ladder {
		total += s.Units
	}
	want := divUp(total*p, 100)
	var seen int64
	for _, s := range f.Ladder {
		seen += s.Units
		if seen >= want {
			return s.Price, true
		}
	}
	return 0, false
}

// Low returns the lowest price per unit.
func (f Facts) Low() (int64, bool) { return f.Percentile(0) }

// UnitsNearLow counts the units priced within 10% of the lowest.
func (f Facts) UnitsNearLow() int64 { return f.UnitsWithin(10) }

// UnitsWithin counts the units priced at most percent above the lowest.
func (f Facts) UnitsWithin(percent int64) int64 {
	low, _ := f.Low()
	var units int64
	for _, s := range f.Ladder {
		if s.Price*100 <= low*(100+percent) {
			units += s.Units
		}
	}
	return units
}

// Depth is how the units with a buyout are spread over prices.
type Depth struct {
	Within2, Within5, Within25, Within50, Within100 int64 // units at most that many percent above the lowest price

	Largest int64 // units at the price that has the most
	Steps   int32 // different prices
}

// Depth returns the spread. UnitsNearLow completes it with the 10% step.
func (f Facts) Depth() Depth {
	d := Depth{
		Within2: f.UnitsWithin(2), Within5: f.UnitsWithin(5), Within25: f.UnitsWithin(25),
		Within50: f.UnitsWithin(50), Within100: f.UnitsWithin(100),
	}
	for _, s := range f.Ladder {
		d.Largest = max(d.Largest, s.Units)
		d.Steps++
	}
	return d
}

// Cost returns the average price per unit when buying the n cheapest, or
// false if fewer are for sale. It assumes a listing can be bought in part, as
// commodities can.
func (f Facts) Cost(n int64) (int64, bool) {
	if n <= 0 {
		return 0, false
	}
	units, spent := takeCheapest(f.Ladder, n)
	if units < n {
		return 0, false
	}
	return divUp(spent, n), true
}

// takeCheapest takes up to n units from the cheapest steps, and returns how many
// it got and what they cost in all.
func takeCheapest(ladder []Step, n int64) (units, spent int64) {
	for _, s := range ladder {
		take := min(n-units, s.Units)
		units += take
		spent += take * s.Price
	}
	return units, spent
}

// divUp divides rounding up, so a price per unit is never shown as less than
// what a buyer would pay.
func divUp(a, b int64) int64 { return (a + b - 1) / b }
