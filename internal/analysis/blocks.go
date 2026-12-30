package analysis

import "time"

// Blocks is how many parts a local day is cut in, to see time-of-day patterns.
const Blocks = 4

// BlockOf returns which block of the local day t is in, from 0.
func BlockOf(t time.Time, zone *time.Location) int { return t.In(zone).Hour() * Blocks / 24 }

// BlockFacts is one block of an item's day.
type BlockFacts struct {
	Low  *int64 // median of the hourly lows
	Sold int64  // units
}

func blocksOf(listed []Sample, exits []Exit) [Blocks]BlockFacts {
	var hours [Blocks][]Sample
	for _, h := range listed {
		hours[h.Block] = append(hours[h.Block], h)
	}
	var out [Blocks]BlockFacts
	for i := range out {
		out[i].Low = middle(prices(hours[i], func(h Sample) *int64 { return h.Low }))
	}
	for _, e := range exits {
		if e.Outcome == Sold {
			out[e.Block].Sold += int64(e.Units)
		}
	}
	return out
}
