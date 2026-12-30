package analysis

import (
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestAt(t *testing.T) {
	versions := []ListingVersion{
		{Listing: commodity(1, 20, 500), From: 10, To: 12},
		{Listing: commodity(1, 15, 500), From: 12},
		{Listing: commodity(2, 5, 70), From: 11, To: 12},
	}
	for i, id := range []int64{1, 1, 2} {
		versions[i].Listing.ID = id
	}
	for snapshot, want := range map[int64]map[int64]int32{ // listing ID to quantity
		9:  {},
		10: {1: 20},
		11: {1: 20, 2: 5},
		12: {1: 15},
	} {
		got := map[int64]int32{}
		for id, l := range At(versions, snapshot) {
			got[id] = l.Quantity
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("snapshot %d: got %v, want %v", snapshot, got, want)
		}
	}
}

func hour(low int64, units int64, listings int32) Sample {
	return Sample{
		Prices: Prices{Low: &low, P10: &low, P25: &low, Median: &low},
		Units:  units, UnitsNearLow: 1, UnitsNew: 2, Listings: listings,
	}
}

func TestDay(t *testing.T) {
	c10 := int64(45)
	enough := hour(40, 30, 3)
	enough.Cost10 = &c10
	bidOnly := Sample{Units: 1, Listings: 1}
	ranOut := Sample{}

	// A cheap listing that lasts an hour sets low_min but not low.
	got, ok := Day([]Sample{hour(50, 10, 2), enough, hour(1, 5, 1), hour(60, 20, 4), bidOnly, ranOut}, nil)
	if !ok {
		t.Fatal("not listed")
	}
	if *got.Low != 40 || *got.LowMin != 1 || *got.LowMax != 60 || *got.Median != 40 {
		t.Errorf("low %d (%d to %d), median %d; want 40 (1 to 60), 40", *got.Low, *got.LowMin, *got.LowMax, *got.Median)
	}
	if *got.Cost10 != 45 || got.Cost100 != nil {
		t.Errorf("costs %v %v, want the only known one and nil", *got.Cost10, got.Cost100)
	}
	if got.HoursListed != 5 || got.Units != 10 || got.Listings != 2 || got.UnitsNew != 8 {
		t.Errorf("got %+v, want 5 hours, medians 10 units and 2 listings, 8 new", got)
	}

	if got, ok := Day([]Sample{bidOnly}, nil); !ok || got.Low != nil || got.LowMin != nil || got.Units != 1 {
		t.Errorf("bid-only: %+v %v, want supply without prices", got, ok)
	}
	if _, ok := Day([]Sample{ranOut}, nil); ok {
		t.Error("an item without listings or sales all day should have no facts")
	}
	left := Exit{Listing: commodity(1, 5, 70), Units: 5, Outcome: Sold}
	if got, ok := Day([]Sample{ranOut}, []Exit{left}); !ok || got.HoursListed != 0 || got.Sales.SoldUnits() != 5 {
		t.Errorf("sold in the first hour: %+v %v, want its sale", got, ok)
	}
}

func TestDayLowSpread(t *testing.T) {
	for _, tt := range []struct{ lows, want []int64 }{ // want p25, low, p75
		{[]int64{7}, []int64{7, 7, 7}},
		{[]int64{20, 10}, []int64{10, 10, 20}},
		{[]int64{50, 10, 40, 20, 30}, []int64{20, 30, 40}},
	} {
		var hours []Sample
		for _, low := range tt.lows {
			hours = append(hours, hour(low, 1, 1))
		}
		d, _ := Day(hours, nil)
		if got := []int64{*d.LowP25, *d.Low, *d.LowP75}; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("lows %v: got %v, want %v", tt.lows, got, tt.want)
		}
	}
}

func TestDayUndercut(t *testing.T) {
	some, more := hour(10, 9, 1), hour(10, 9, 1)
	some.UnitsUndercut, more.UnitsUndercut = 3, 4
	if d, _ := Day([]Sample{some, hour(10, 9, 1), more}, nil); d.UnitsUndercut != 7 || d.HoursUndercut != 2 {
		t.Errorf("got %d units in %d hours, want 7 in 2", d.UnitsUndercut, d.HoursUndercut)
	}
}

func TestDayDepth(t *testing.T) {
	one, two, three := hour(10, 5, 1), hour(10, 5, 2), hour(10, 5, 3)
	one.Depth = Depth{Within2: 5, Within100: 5, Largest: 5, Steps: 1}
	two.Depth = Depth{Within2: 1, Within100: 9, Largest: 8, Steps: 2}
	three.Depth = Depth{Within2: 3, Within100: 7, Largest: 4, Steps: 3}

	d, _ := Day([]Sample{one, two, three, {}}, nil)
	if want := (Depth{Within2: 3, Within100: 7, Largest: 5, Steps: 2}); d.Depth != want || !d.SeveralPrices {
		t.Errorf("got %+v %v, want the medians %+v of several prices", d.Depth, d.SeveralPrices, want)
	}
	if d, _ := Day([]Sample{one, one}, nil); d.SeveralPrices {
		t.Error("one price every hour: want SeveralPrices false")
	}
}

func TestSampleCost(t *testing.T) {
	h := HourFacts{Facts: Facts{Listings: 1, Units: 10, Ladder: []Step{{70, 10}}}}
	if s := h.Sample(auction.KindCommodity); s.Cost10 == nil || *s.Cost10 != 70 || s.Cost100 != nil {
		t.Errorf("commodity: %+v, want a cost for 10 only", s.Prices)
	}
	if s := h.Sample(auction.KindRegular); s.Cost10 != nil || s.Low == nil {
		t.Errorf("gear: %+v, want prices without a cost", s.Prices)
	}
}
