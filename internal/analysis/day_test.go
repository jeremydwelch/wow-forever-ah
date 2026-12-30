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

func TestSampleCost(t *testing.T) {
	h := HourFacts{Facts: Facts{Listings: 1, Units: 10, Ladder: []Step{{70, 10}}}}
	if s := h.Sample(auction.KindCommodity); s.Cost10 == nil || *s.Cost10 != 70 || s.Cost100 != nil {
		t.Errorf("commodity: %+v, want a cost for 10 only", s.Prices)
	}
	if s := h.Sample(auction.KindRegular); s.Cost10 != nil || s.Low == nil {
		t.Errorf("gear: %+v, want prices without a cost", s.Prices)
	}
}
