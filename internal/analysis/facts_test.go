package analysis

import (
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func ptr(v int64) *int64 { return &v }

func commodity(item, qty int32, price int64) auction.Listing {
	return auction.Listing{ItemID: item, Quantity: qty, UnitPrice: ptr(price)}
}

func TestSnapshotGroupsByItemAndVariant(t *testing.T) {
	got := Snapshot([]auction.Listing{
		commodity(1, 20, 500),
		commodity(1, 5, 300),
		commodity(1, 10, 500),
		{ItemID: 2, Quantity: 1, Buyout: ptr(900), BonusLists: []int32{7, 3}},
		{ItemID: 2, Quantity: 1, Buyout: ptr(800), BonusLists: []int32{3, 7}},
		{ItemID: 2, Quantity: 1, Buyout: ptr(700), BonusLists: []int32{4}},
		{ItemID: 2, Quantity: 1, Bid: ptr(10)}, // bid-only
		{ItemID: 3, Quantity: 3, Buyout: ptr(100)},
	})
	want := map[Key]Facts{
		{1, ""}:    {Listings: 3, Units: 35, Ladder: []Step{{300, 5}, {500, 30}}},
		{2, "3,7"}: {Listings: 2, Units: 2, Ladder: []Step{{800, 1}, {900, 1}}},
		{2, "4"}:   {Listings: 1, Units: 1, Ladder: []Step{{700, 1}}},
		{2, ""}:    {Listings: 1, Units: 1},
		{3, ""}:    {Listings: 1, Units: 3, Ladder: []Step{{34, 3}}}, // 33.3 rounds up
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestKeyOfKeepsListing(t *testing.T) {
	l := auction.Listing{BonusLists: []int32{10, 9}}
	if got := KeyOf(l).Variant; got != "9,10" {
		t.Errorf("variant %q, want numeric order", got)
	}
	if l.BonusLists[0] != 10 {
		t.Error("KeyOf reordered the listing's own bonus lists")
	}
}

// One unit at 50s and ten at 50g: the lowest price alone would mislead.
var outlier = Facts{Ladder: []Step{{5_000, 1}, {500_000, 10}}}

func TestPercentile(t *testing.T) {
	even := Facts{Ladder: []Step{{10, 10}, {20, 15}, {30, 25}, {40, 50}}}
	for _, tt := range []struct {
		name string
		f    Facts
		p    int64
		want int64
	}{
		{"lowest", even, 0, 10},
		{"10th, exactly the first step", even, 10, 10},
		{"25th, exactly the second", even, 25, 20},
		{"median", even, 50, 30},
		{"just past the median", even, 51, 40},
		{"outlier lowest", outlier, 0, 5_000},
		{"outlier 10th", outlier, 10, 500_000},
		{"one unit", Facts{Ladder: []Step{{7, 1}}}, 50, 7},
	} {
		if got, ok := tt.f.Percentile(tt.p); !ok || got != tt.want {
			t.Errorf("%s: got %d %v, want %d", tt.name, got, ok, tt.want)
		}
	}
}

func TestCost(t *testing.T) {
	for _, tt := range []struct {
		n, want int64
		ok      bool
	}{
		{1, 5_000, true},
		{10, 450_500, true},
		{11, 455_000, true},
		{12, 0, false},
		{0, 0, false},
	} {
		if got, ok := outlier.Cost(tt.n); got != tt.want || ok != tt.ok {
			t.Errorf("Cost(%d) = %d %v, want %d %v", tt.n, got, ok, tt.want, tt.ok)
		}
	}
}

func TestUnitsNearLow(t *testing.T) {
	f := Facts{Ladder: []Step{{100, 1}, {110, 2}, {111, 4}}}
	if got := f.UnitsNearLow(); got != 3 {
		t.Errorf("got %d, want 3: 110 is within 10%%, 111 isn't", got)
	}
}

func TestDepth(t *testing.T) {
	f := Facts{Ladder: []Step{{100, 1}, {102, 2}, {105, 4}, {110, 8}, {125, 64}, {150, 16}, {200, 32}, {201, 5}}}
	want := Depth{Within2: 3, Within5: 7, Within25: 79, Within50: 95, Within100: 127, Largest: 64, Steps: 8}
	if got := f.Depth(); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := (Facts{Listings: 1, Units: 1}).Depth(); got != (Depth{}) {
		t.Errorf("without a buyout: got %+v, want nothing", got)
	}
}

func TestNoPrice(t *testing.T) {
	f := Facts{Listings: 1, Units: 1}
	if _, ok := f.Low(); ok {
		t.Error("Low without a buyout: want false")
	}
	if _, ok := f.Percentile(50); ok {
		t.Error("Percentile without a buyout: want false")
	}
	if _, ok := f.Cost(1); ok {
		t.Error("Cost without a buyout: want false")
	}
	if n := f.UnitsNearLow(); n != 0 {
		t.Errorf("UnitsNearLow = %d, want 0", n)
	}
}
