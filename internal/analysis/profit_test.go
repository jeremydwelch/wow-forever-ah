package analysis

import (
	"reflect"
	"testing"
	"time"
)

func TestProfitOf(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	terms := Terms{CutPercent: 5, SharePercent: 25}
	// One craft uses one unit: 10, 10, 50, 95, then none left.
	climbing := []Reagent{{PerCraft: 1, Ladder: []Step{{10, 2}, {50, 1}, {95, 1}}}}
	vendor := []Reagent{{PerCraft: 1, Vendor: p(15)}}
	const oneADay = 14 * 4 // units sold in 14 days for a 25% share of one a day

	for _, tt := range []struct {
		name     string
		product  Product
		reagents []Reagent
		terms    Terms
		want     *Profit // nil if not known
	}{
		{"one a day", Product{Makes: 1, Worth: p(100), Lowest: p(120), UnitsSold: p(oneADay)}, climbing, terms,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, PerDay: p(85)}},
		{"listed below its worth", Product{Makes: 1, Worth: p(100), Lowest: p(40), UnitsSold: p(oneADay)}, climbing, terms,
			&Profit{SalePrice: 40, PerCraft: 28, Crafts: 2, PerDay: p(28)}},
		{"a day stops at the last craft that pays", Product{Makes: 1, Worth: p(100), UnitsSold: p(10 * oneADay)}, climbing, terms,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, PerDay: p(85 + 85 + 45)}},
		{"half a craft a day", Product{Makes: 2, Worth: p(100), UnitsSold: p(oneADay)}, vendor, terms,
			&Profit{SalePrice: 100, PerCraft: 175, Crafts: maxCrafts, PerDay: p(87)}},
		{"one and a half crafts pay for two crafts' reagents", Product{Makes: 1, Worth: p(100), UnitsSold: p(oneADay * 3 / 2)},
			[]Reagent{{PerCraft: 1, Ladder: []Step{{10, 1}, {50, 1}}}}, terms,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 2, PerDay: p((85 + 45) * 3 / 4)}},
		{"a cooldown of two days", Product{Makes: 1, Worth: p(100), UnitsSold: p(10 * oneADay), Cooldown: 48 * time.Hour}, climbing, terms,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, PerDay: p(42)}},
		{"sells slower than its cooldown", Product{Makes: 1, Worth: p(100), UnitsSold: p(oneADay), Cooldown: time.Hour}, climbing, terms,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, PerDay: p(85)}},
		{"neutral house", Product{Makes: 1, Worth: p(100), UnitsSold: p(oneADay)}, vendor, Terms{CutPercent: 15, SharePercent: 25},
			&Profit{SalePrice: 100, PerCraft: 70, Crafts: maxCrafts, PerDay: p(70)}},
		{"a loss", Product{Makes: 1, Worth: p(10), UnitsSold: p(oneADay)}, vendor, terms,
			&Profit{SalePrice: 10, PerCraft: -6, PerDay: p(0)}},
		{"nothing sold", Product{Makes: 1, Lowest: p(100), UnitsSold: p(0)}, vendor, terms,
			&Profit{SalePrice: 100, Asking: true, PerCraft: 80, Crafts: maxCrafts, PerDay: p(0)}},
		{"sales not worked out", Product{Makes: 1, Lowest: p(100)}, vendor, terms,
			&Profit{SalePrice: 100, Asking: true, PerCraft: 80, Crafts: maxCrafts}},
		{"no price", Product{Makes: 1, UnitsSold: p(0)}, vendor, terms, nil},
		{"reagent not for sale", Product{Makes: 1, Worth: p(100)}, []Reagent{{PerCraft: 1}}, terms, nil},
	} {
		got, ok := ProfitOf(tt.product, tt.reagents, tt.terms)
		if ok != (tt.want != nil) {
			t.Errorf("%s: known = %v", tt.name, ok)
			continue
		}
		if ok && !reflect.DeepEqual(got, *tt.want) {
			t.Errorf("%s: got %+v (a day %v), want %+v (a day %v)", tt.name, got, deref(got.PerDay), *tt.want, deref(tt.want.PerDay))
		}
	}
}

func deref(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}
