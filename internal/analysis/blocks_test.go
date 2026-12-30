package analysis

import (
	"testing"
	"time"
)

func TestBlockOf(t *testing.T) {
	zone := time.FixedZone("", -8*3600)
	for at, want := range map[string]int{
		"2027-01-02T07:59:59Z": 3, // still 23:59 the day before
		"2027-01-02T08:00:00Z": 0,
		"2027-01-02T13:59:59Z": 0,
		"2027-01-02T14:00:00Z": 1,
		"2027-01-02T20:00:00Z": 2,
	} {
		when, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		if got := BlockOf(when, zone); got != want {
			t.Errorf("%s: block %d, want %d", at, got, want)
		}
	}
}

func TestDayBlocks(t *testing.T) {
	in := func(block int, h Sample) Sample { h.Block = block; return h }
	exit := func(block int, units int32, o Outcome) Exit {
		return Exit{Listing: commodity(1, units, 70), Units: units, Outcome: o, Block: block}
	}
	d, _ := Day(
		[]Sample{in(0, hour(50, 1, 1)), in(0, hour(1, 1, 1)), in(0, hour(60, 1, 1)), in(2, hour(40, 1, 1)), in(3, Sample{Units: 1, Listings: 1})},
		[]Exit{exit(0, 5, Sold), exit(0, 2, Sold), exit(1, 3, Sold), exit(2, 9, NotSold)})
	low := func(b BlockFacts) int64 {
		if b.Low == nil {
			return -1
		}
		return *b.Low
	}
	want := [Blocks][2]int64{{50, 7}, {-1, 3}, {40, 0}, {-1, 0}} // low and units sold
	for i, b := range d.Blocks {
		if got := [2]int64{low(b), b.Sold}; got != want[i] {
			t.Errorf("block %d: got %v, want %v", i, got, want[i])
		}
	}
}
