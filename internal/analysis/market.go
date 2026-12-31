package analysis

import "slices"

// MarketDays is how many finished days a market value covers.
const MarketDays = 14

// MarketDay is one item on one finished day.
type MarketDay struct {
	Low       *int64 // the day's usual lowest price; nil if none was listed with a buyout
	Listed    bool
	SalesDone bool   // whether sales were worked out; days analyzed by version 1 have none
	Sold      []Step // units sold at each price
	Sure      int64  // units sold for sure: a commodity listing shrank
	Relisted  int64  // of the units sold, those that may be relists
}

// MarketValue sums up an item's last MarketDays days.
type MarketValue struct {
	SaleMedian *int64 // what it's worth: half the units sold for this or less; nil if none sold
	UnitsSold  *int64 // nil if no day has sales worked out
	LowMedian  *int64 // what it's usually listed at
	DaysListed int
	Buyers     []Buyers // at SaleMedian and lower prices, highest first; nil if none sold or there are too few days
}

// MarketValueOf works out a market value. Each unit sold counts once, so a day
// with many sales weighs more than a quiet one. salesDays is how many of the
// house's days had sales worked out, whether or not the item was there.
func MarketValueOf(days []MarketDay, salesDays int, stackable bool) MarketValue {
	var v MarketValue
	var lows []int64
	var sold []Step
	for _, d := range days {
		if d.Listed {
			v.DaysListed++
		}
		if d.Low != nil {
			lows = append(lows, *d.Low)
		}
		if d.SalesDone && v.UnitsSold == nil {
			v.UnitsSold = new(int64)
		}
		sold = append(sold, d.Sold...)
	}
	slices.Sort(lows)
	v.LowMedian = middle(lows)
	for _, s := range sold {
		*v.UnitsSold += s.Units
	}
	v.SaleMedian = known(Facts{Ladder: mergeSteps(sold)}.Percentile(50))
	if v.SaleMedian != nil {
		v.Buyers = buyersOf(days, *v.SaleMedian, salesDays, stackable)
	}
	return v
}
