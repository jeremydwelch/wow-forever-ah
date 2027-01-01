package analysis

import "testing"

func TestFlipOf(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	// Each makes an item worth 100 that one seller can sell 10 of in a day at 100,
	// and 20 at 80.
	resale := func(ladder ...Step) Resale {
		return Resale{Ladder: ladder, Worth: p(100), Buyers: []Buyers{{100, 40, 14}, {80, 80, 14}}, SalesDays: 14, SellPrice: 10, Stackable: true}
	}
	with := func(r Resale, change func(*Resale)) Resale { change(&r); return r }
	ten := Demand{Units: 10, SoldDays: 14, OutOf: 14}
	twenty := Demand{Units: 20, SoldDays: 14, OutOf: 14}

	for _, tt := range []struct {
		name    string
		resale  Resale
		faction string
		want    *Flip // nil if there's none
	}{
		// 5 × 95 - 200, and a deposit of 60% of 50, lost a quarter of the time.
		{"cheap units, then others above its worth", resale(Step{40, 5}, Step{120, 50}), "Horde",
			&Flip{Units: 5, Dearest: 40, Cost: 200, SalePrice: 100, Deposits: 8, Profit: 267, Demand: ten}},
		{"nothing else for sale", resale(Step{40, 5}), "Horde",
			&Flip{Units: 5, Dearest: 40, Cost: 200, SalePrice: 100, Deposits: 8, Profit: 267, Demand: ten}},
		{"the neutral house takes more", resale(Step{40, 5}), "Blackwater",
			&Flip{Units: 5, Dearest: 40, Cost: 200, SalePrice: 100, Deposits: 38, Profit: 187, Demand: ten}},
		{"gear is listed again more often", with(resale(Step{40, 5}), func(r *Resale) { r.Stackable = false }), "Horde",
			&Flip{Units: 5, Dearest: 40, Cost: 200, SalePrice: 100, Deposits: 20, Profit: 255, Demand: ten}},
		// Buying the 80s too would leave 11 to sell in a day for 100: one too many.
		{"sells for the price of what it can't buy", resale(Step{40, 5}, Step{80, 6}), "Horde",
			&Flip{Units: 5, Dearest: 40, Cost: 200, SalePrice: 80, Deposits: 8, Profit: 172, Demand: twenty}},
		{"buys up to its worth if that earns more", resale(Step{40, 5}, Step{60, 5}), "Horde",
			&Flip{Units: 10, Dearest: 60, Cost: 500, SalePrice: 100, Deposits: 15, Profit: 435, Demand: ten}},
		{"more than sells in a day", resale(Step{40, 21}), "Horde", nil},
		{"the cut eats it", resale(Step{96, 5}), "Horde", nil},
		{"the deposit eats it", with(resale(Step{40, 5}), func(r *Resale) { r.SellPrice = 1000 }), "Horde", nil},
		{"not known what's above the last step", with(resale(Step{40, 5}), func(r *Resale) { r.More = true }), "Horde", nil},
		{"never sold", with(resale(Step{40, 5}, Step{120, 1}), func(r *Resale) { r.Worth, r.Buyers = nil, nil }), "Horde", nil},
		{"too few days of sales", with(resale(Step{40, 5}), func(r *Resale) { r.SalesDays = 6 }), "Horde", nil},
		{"nothing for sale", resale(), "Horde", nil},
	} {
		got, ok := FlipOf(tt.resale, tt.faction)
		if ok != (tt.want != nil) || ok && got != *tt.want {
			t.Errorf("%s: got %+v, %v; want %+v", tt.name, got, ok, tt.want)
		}
	}
}
