package analysis

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"
)

// PriceBand is how far a listing's price was above its item's lowest when it was
// first seen. The values are stored: don't renumber them.
type PriceBand int16

// The price bands. AtLowest includes a listing that set a new lowest price.
const (
	BandUnknown PriceBand = iota
	AtLowest
	Above0 // up to 5% above
	Above5
	Above10
	Above25
)

func bandOf(price, low int64) PriceBand {
	switch {
	case price <= low:
		return AtLowest
	case price*100 <= low*105:
		return Above0
	case price*100 <= low*110:
		return Above5
	case price*100 <= low*125:
		return Above10
	}
	return Above25
}

// SetBands sets the price band of every listing first seen in one of snaps, which
// are as for BirthsOf. versions must hold everything listed in them.
func (b Births) SetBands(versions []ListingVersion, snaps []SnapshotTime) {
	lows := lowsBySnapshot(versions, snaps)
	for _, v := range versions {
		birth, seen := b[v.Listing.ID]
		price, priced := UnitPrice(v.Listing)
		if !seen || !priced || birth.Band != BandUnknown {
			continue
		}
		i, found := slices.BinarySearchFunc(snaps, birth.Seen, func(s SnapshotTime, at time.Time) int { return s.At.Compare(at) })
		if !found {
			continue
		}
		birth.Band = bandOf(price, lows[KeyOf(v.Listing)][i])
		b[v.Listing.ID] = birth
	}
}

// lowsBySnapshot returns each item's lowest price in each of snaps, or the
// highest number where it had none.
func lowsBySnapshot(versions []ListingVersion, snaps []SnapshotTime) map[Key][]int64 {
	out := map[Key][]int64{}
	index := func(id int64) int {
		i, _ := slices.BinarySearchFunc(snaps, id, func(s SnapshotTime, id int64) int { return cmp.Compare(s.ID, id) })
		return i
	}
	for _, v := range versions {
		price, ok := UnitPrice(v.Listing)
		if !ok {
			continue
		}
		k := KeyOf(v.Listing)
		lows := out[k]
		if lows == nil {
			lows = slices.Repeat([]int64{math.MaxInt64}, len(snaps))
			out[k] = lows
		}
		end := len(snaps)
		if v.To != 0 {
			end = index(v.To)
		}
		for i := index(v.From); i < end; i++ {
			lows[i] = min(lows[i], price)
		}
	}
	return out
}

// Ending is how many units left in one way. Its code has four digits: the
// outcome, the price band, the age and the duration (docs/design/data-model.md).
type Ending struct {
	Code  int16
	Units int64
}

// endingCode returns an exit's code. Without a known age, only the outcome is
// known.
func endingCode(e Exit) int16 {
	code := map[Outcome]int16{Sold: 1000, NotSold: 2000, Unknown: 3000}[e.Outcome]
	if !e.Birth.known() {
		return code
	}
	return code + int16(e.Birth.Band)*100 + ageDigit(e.Listed)*10 + durationDigit(e.Birth.TimeLeft)
}

func ageDigit(age time.Duration) int16 {
	switch hours := age.Round(time.Hour).Hours(); {
	case hours <= 1:
		return 1
	case hours <= 4:
		return 2
	case hours <= 8:
		return 3
	}
	return 4
}

func durationDigit(timeLeft int16) int16 {
	return map[time.Duration]int16{2 * time.Hour: 1, 8 * time.Hour: 2, 24 * time.Hour: 3}[durations[timeLeft]]
}

// endingsOf adds up the units by code, lowest code first.
func endingsOf(exits []Exit) []Ending {
	units := map[int16]int64{}
	for _, e := range exits {
		units[endingCode(e)] += int64(e.Units)
	}
	var out []Ending
	for _, code := range slices.Sorted(maps.Keys(units)) {
		out = append(out, Ending{Code: code, Units: units[code]})
	}
	return out
}

// markRelists marks the whole listings guessed as sold for which the same item
// and quantity was newly listed for no more. Each new listing explains one.
func markRelists(exits []Exit, previous, current Moment) {
	type lot struct {
		key      Key
		quantity int32
	}
	added := map[lot][]int64{} // prices
	for id, l := range current.Listings {
		if _, before := previous.Listings[id]; before {
			continue
		}
		if price, ok := UnitPrice(l); ok {
			k := lot{KeyOf(l), l.Quantity}
			added[k] = append(added[k], price)
		}
	}
	for _, prices := range added {
		slices.Sort(prices)
	}
	// Cheapest first, so that as many as possible find a match.
	for _, i := range soldWhole(exits, current) {
		price, _ := UnitPrice(exits[i].Listing)
		k := lot{KeyOf(exits[i].Listing), exits[i].Units}
		if prices := added[k]; len(prices) > 0 && prices[0] <= price {
			exits[i].Relisted, added[k] = true, prices[1:]
		}
	}
}

// soldWhole returns the indexes of the sold exits whose listing is gone, cheapest
// first.
func soldWhole(exits []Exit, current Moment) []int {
	var out []int
	for i, e := range exits {
		if _, listed := current.Listings[e.Listing.ID]; e.Outcome == Sold && !listed {
			out = append(out, i)
		}
	}
	price := func(i int) int64 { p, _ := UnitPrice(exits[i].Listing); return p }
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(price(a), price(b)) })
	return out
}

// listedBetween returns the snapshots from one time to another.
func listedBetween(snaps []SnapshotTime, from, to time.Time) []SnapshotTime {
	return slices.DeleteFunc(slices.Clone(snaps), func(s SnapshotTime) bool { return s.At.Before(from) || s.At.After(to) })
}

// maxListed is how long a listing can be seen for (docs/discovery.md), rounded up.
const maxListed = 25 * time.Hour

// BirthsForDay returns when the listings of a day were first seen, and their
// price bands. first and last are the times of its snapshots, the one before it
// included.
func BirthsForDay(versions []ListingVersion, snaps []SnapshotTime, first, last time.Time) Births {
	births := BirthsOf(versions, snaps)
	births.SetBands(versions, listedBetween(snaps, first.Add(-maxListed), last))
	return births
}
