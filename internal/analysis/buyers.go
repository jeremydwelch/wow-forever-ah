package analysis

import (
	"cmp"
	"maps"
	"slices"
)

// How many of the days must reach a number of units before we count on it, in
// percent. Sales of what doesn't stack are weaker guesses (docs/sales-inference.md).
const (
	highPercent   = 80
	mediumPercent = 60
)

// minSalesDays is how many days it takes to say what sells on most of them.
const minSalesDays = 7

// Buyers is how many units were bought for a price or more. Whoever paid that
// much would have bought a listing at that price first.
type Buyers struct {
	Price int64
	Units int64 // at least this many, on enough of the days; 0 if too few days had any
	Days  int   // days with at least one
}

// buyersOf returns an item's buyers at worth and at lower prices, highest price
// first. A price that adds little to the one before is left out, so the numbers
// can be up to a tenth too low, never too high. salesDays counts the house's days,
// also those without this item. Nil if they're too few.
func buyersOf(days []MarketDay, worth int64, salesDays int, stackable bool) []Buyers {
	if salesDays < minSalesDays {
		return nil
	}
	percent := mediumPercent
	if stackable {
		percent = highPercent
	}
	enough := int(divUp(int64(salesDays*percent), 100))

	byPrice := map[int64]map[int]int64{} // units by price and day
	for i, d := range days {
		for _, s := range d.Sold {
			price := min(s.Price, worth)
			if byPrice[price] == nil {
				byPrice[price] = map[int]int64{}
			}
			byPrice[price][i] += s.Units
		}
	}
	var out []Buyers
	sold := make([]int64, len(days)) // each day, at price or more
	for _, price := range slices.Backward(slices.Sorted(maps.Keys(byPrice))) {
		for i, units := range byPrice[price] {
			sold[i] += units
		}
		b := buyersAt(price, sold, enough)
		if last := len(out) - 1; last < 0 || b.Days > out[last].Days || b.Units*10 > out[last].Units*11 {
			out = append(out, b)
		}
	}
	return out
}

func buyersAt(price int64, sold []int64, enough int) Buyers {
	best := slices.SortedFunc(slices.Values(sold), func(a, b int64) int { return cmp.Compare(b, a) })
	b := Buyers{Price: price}
	if len(best) >= enough {
		b.Units = best[enough-1]
	}
	for _, units := range best {
		if units > 0 {
			b.Days++
		}
	}
	return b
}
