package analysis

import (
	"slices"
	"time"
)

// Sales sums up what left the market in a day, for one item. It's a guess
// (docs/sales-inference.md).
type Sales struct {
	Sold         []Step // units sold at each price, cheapest first
	SureUnits    int64  // of those sold, the ones from a commodity listing that shrank
	UnsoldUnits  int64  // expired or cancelled
	UnsoldValue  int64  // what the unsold units were listed for, in copper
	UnknownUnits int64
	SellTime     time.Duration // median, from first seen to sold; 0 if unknown
	Relisted     int64         // units of those sold that may be relists
	Endings      []Ending      // all units that left, by how
}

// SalesOf sums up one item's exits.
func SalesOf(exits []Exit) Sales {
	s := Sales{Endings: endingsOf(exits)}
	var times []time.Duration
	for _, e := range exits {
		price, _ := UnitPrice(e.Listing) // without one, the outcome is unknown
		units := int64(e.Units)
		switch e.Outcome {
		case Sold:
			s.Sold = append(s.Sold, Step{Price: price, Units: units})
			if e.Confidence == High {
				s.SureUnits += units
			}
			if e.Relisted {
				s.Relisted += units
			}
			if e.Listed > 0 {
				times = append(times, e.Listed)
			}
		case NotSold:
			s.UnsoldUnits += units
			s.UnsoldValue += units * price
		case Unknown:
			s.UnknownUnits += units
		}
	}
	s.Sold = mergeSteps(s.Sold)
	if len(times) > 0 {
		slices.Sort(times)
		s.SellTime = times[(len(times)-1)/2]
	}
	return s
}

// SoldUnits returns the units sold at any price.
func (s Sales) SoldUnits() int64 {
	var units int64
	for _, step := range s.Sold {
		units += step.Units
	}
	return units
}
