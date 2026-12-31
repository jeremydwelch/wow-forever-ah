package analysis

import (
	"reflect"
	"testing"
	"time"
)

func TestProfitOf(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	// buyers bought units at 100 or more on every one of 14 days.
	buyers := func(units int64) []Buyers { return []Buyers{{100, units, 14}} }
	sells := func(units int64) *Demand { return &Demand{Units: units, SoldDays: 14, OutOf: 14} }
	// One craft uses one unit: 10, 10, 50, 95, then none left.
	climbing := []Reagent{{PerCraft: 1, Ladder: []Step{{10, 2}, {50, 1}, {95, 1}}}}
	vendor := []Reagent{{PerCraft: 1, Vendor: p(15)}}
	const oneADay = 4 // buyers, for a 25% share of one

	for _, tt := range []struct {
		name     string
		product  Product
		reagents []Reagent
		cut      int64
		want     *Profit // nil if not known
	}{
		{"one a day", Product{Makes: 1, Worth: p(100), Lowest: p(120), Buyers: buyers(oneADay), SalesDays: 14}, climbing, 5,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, Demand: sells(1), PerDay: p(85)}},
		{"listed below its worth", Product{Makes: 1, Worth: p(100), Lowest: p(40), Buyers: buyers(oneADay), SalesDays: 14}, climbing, 5,
			&Profit{SalePrice: 40, PerCraft: 28, Crafts: 2, Demand: sells(1), PerDay: p(28)}},
		{"a day stops at the last craft that pays", Product{Makes: 1, Worth: p(100), Buyers: buyers(10 * oneADay), SalesDays: 14}, climbing, 5,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, Demand: sells(10), PerDay: p(85 + 85 + 45)}},
		{"half a craft a day", Product{Makes: 2, Worth: p(100), Buyers: buyers(oneADay), SalesDays: 14}, vendor, 5,
			&Profit{SalePrice: 100, PerCraft: 175, Crafts: maxCrafts, Demand: sells(1), PerDay: p(87)}},
		{"one and a half crafts pay for two crafts' reagents", Product{Makes: 2, Worth: p(100), Buyers: buyers(3 * oneADay), SalesDays: 14},
			[]Reagent{{PerCraft: 1, Ladder: []Step{{10, 1}, {50, 1}}}}, 5,
			&Profit{SalePrice: 100, PerCraft: 180, Crafts: 2, Demand: sells(3), PerDay: p((180 + 140) * 3 / 4)}},
		{"a cooldown of two days", Product{Makes: 1, Worth: p(100), Buyers: buyers(10 * oneADay), SalesDays: 14, Cooldown: 48 * time.Hour}, climbing, 5,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, Demand: sells(10), PerDay: p(42)}},
		{"sells slower than its cooldown", Product{Makes: 1, Worth: p(100), Buyers: buyers(oneADay), SalesDays: 14, Cooldown: time.Hour}, climbing, 5,
			&Profit{SalePrice: 100, PerCraft: 85, Crafts: 3, Demand: sells(1), PerDay: p(85)}},
		{"neutral house", Product{Makes: 1, Worth: p(100), Buyers: buyers(oneADay), SalesDays: 14}, vendor, 15,
			&Profit{SalePrice: 100, PerCraft: 70, Crafts: maxCrafts, Demand: sells(1), PerDay: p(70)}},
		{"a loss", Product{Makes: 1, Worth: p(10), Buyers: buyers(oneADay), SalesDays: 14}, vendor, 5,
			&Profit{SalePrice: 10, PerCraft: -6, Demand: sells(1), PerDay: p(0)}},
		{"nothing sold", Product{Makes: 1, Lowest: p(100), SalesDays: 14}, vendor, 5,
			&Profit{SalePrice: 100, Asking: true, PerCraft: 80, Crafts: maxCrafts, Demand: &Demand{OutOf: 14}, PerDay: p(0)}},
		{"too few days of sales", Product{Makes: 1, Lowest: p(100), SalesDays: 6}, vendor, 5,
			&Profit{SalePrice: 100, Asking: true, PerCraft: 80, Crafts: maxCrafts}},
		{"no price", Product{Makes: 1, SalesDays: 14}, vendor, 5, nil},
		{"reagent not for sale", Product{Makes: 1, Worth: p(100)}, []Reagent{{PerCraft: 1}}, 5, nil},
	} {
		got, ok := ProfitOf(tt.product, tt.reagents, tt.cut)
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
