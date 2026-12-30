package analysis

import (
	"reflect"
	"testing"
)

func TestBuyReagents(t *testing.T) {
	vendor := func(v int64) *int64 { return &v }
	cloth := Reagent{PerCraft: 2, Ladder: []Step{{10, 3}, {15, 5}}}
	thread := Reagent{PerCraft: 1, Vendor: vendor(100)}
	for _, tt := range []struct {
		name     string
		reagents []Reagent
		crafts   int64
		want     []Purchase // nil if the cost isn't known
		total    int64
	}{
		{"one craft", []Reagent{cloth, thread}, 1,
			[]Purchase{{AuctionUnits: 2, AuctionCost: 20}, {VendorUnits: 1, VendorCost: 100}}, 120},
		{"more crafts climb the price steps", []Reagent{cloth, thread}, 2,
			[]Purchase{{AuctionUnits: 4, AuctionCost: 45}, {VendorUnits: 2, VendorCost: 200}}, 245},
		{"every unit listed", []Reagent{cloth}, 4, []Purchase{{AuctionUnits: 8, AuctionCost: 105}}, 105},
		{"too few listed", []Reagent{thread, cloth}, 5, nil, 0},
		{"none listed", []Reagent{{PerCraft: 1}}, 1, nil, 0},
		{"auction first, then the vendor once it's no dearer", []Reagent{{PerCraft: 6, Ladder: []Step{{10, 2}, {12, 9}}, Vendor: vendor(12)}}, 1,
			[]Purchase{{AuctionUnits: 2, AuctionCost: 20, VendorUnits: 4, VendorCost: 48}}, 68},
		{"vendor covers what the auction house lacks", []Reagent{{PerCraft: 6, Ladder: []Step{{10, 2}}, Vendor: vendor(12)}}, 1,
			[]Purchase{{AuctionUnits: 2, AuctionCost: 20, VendorUnits: 4, VendorCost: 48}}, 68},
		{"no reagents isn't free", nil, 1, nil, 0},
		{"no crafts", []Reagent{cloth}, 0, nil, 0},
	} {
		got, ok := BuyReagents(tt.reagents, tt.crafts)
		if ok != (tt.want != nil) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, %v, want %+v", tt.name, got, ok, tt.want)
		}
		if total := TotalCost(got); total != tt.total {
			t.Errorf("%s: total %d, want %d", tt.name, total, tt.total)
		}
	}
}
