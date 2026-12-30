package analysis

import (
	"cmp"
	"slices"
)

// Recipe turns reagents into units of one item.
type Recipe struct {
	ID       int32
	Product  int32
	Makes    int64 // units one craft makes
	Reagents []Ingredient
}

// Ingredient is what one craft uses of an item.
type Ingredient struct {
	Item  int32
	Units int64
}

// Trade is what one auction house and the vendors know about an item.
type Trade struct {
	Product           // Makes and Cooldown aren't used
	Ladder     []Step // for sale at auction, cheapest first
	VendorAsks *int64 // copper per unit; nil if vendors don't sell it
	VendorPays int64  // copper per unit; 0 if vendors don't buy it
}

// Market is what's needed to compare the uses of an item.
type Market struct {
	Trades     map[int32]Trade
	Uses       map[int32][]Recipe // by reagent
	Have       map[int32]bool     // reagents that cost nothing, because the visitor has them
	CutPercent int64              // what the auction house keeps of a sale
}

// Option is one thing to do with an item: sell it, or craft it into something
// that is then sold.
type Option struct {
	Each      float64 // copper earned per unit of the item, which itself counts as free; negative is a loss
	Crafts    []Craft // in order; empty to sell the item itself
	Vendor    bool    // sold to a vendor, not at auction
	SalePrice int64   // per unit of what's sold, before the auction house's cut
	AfterCut  float64 // SalePrice less that cut; vendors take none
	Asking    bool    // nothing sold lately, so SalePrice is only what sellers ask
	UnitsSold *int64  // of what's sold, over MarketDays days; nil if sales weren't worked out, or for a vendor
}

// Craft is one step of an option, with what to buy for a single craft.
type Craft struct {
	Recipe Recipe
	Others []Bought // the reagents besides the item, in the recipe's order
}

// Bought is a reagent and how to buy it. One the visitor has costs nothing.
type Bought struct {
	Ingredient
	Purchase
	Have bool
}

// Options returns what one unit of an item earns by each use, best first. There's
// one option for each recipe that uses it, with the best use of what it makes. A
// recipe is left out if a reagent isn't for sale or its product can't be sold.
func (m Market) Options(item int32) []Option {
	return m.options(item, nil)
}

// options leaves out recipes that make something in before, the items already
// used, because some recipes go in circles.
func (m Market) options(item int32, before []int32) []Option {
	out := m.sales(item)
	used := append(slices.Clip(before), item)
	for _, recipe := range m.Uses[item] {
		if slices.Contains(used, recipe.Product) {
			continue
		}
		if o, ok := m.craft(item, recipe, used); ok {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, compareOptions)
	return out
}

// compareOptions puts the most earned first, but any option with only an asking
// price after all the others.
func compareOptions(a, b Option) int {
	if a.Asking != b.Asking {
		if a.Asking {
			return 1
		}
		return -1
	}
	return cmp.Compare(b.Each, a.Each)
}

// sales returns the ways to sell an item as it is.
func (m Market) sales(item int32) []Option {
	var out []Option
	t := m.Trades[item]
	if price, asking, ok := t.SalePrice(); ok {
		each := float64(price*(100-m.CutPercent)) / 100
		out = append(out, Option{Each: each, SalePrice: price, AfterCut: each, Asking: asking, UnitsSold: t.UnitsSold})
	}
	if t.VendorPays > 0 {
		out = append(out, Option{Each: float64(t.VendorPays), Vendor: true, SalePrice: t.VendorPays, AfterCut: float64(t.VendorPays)})
	}
	return out
}

// craft returns the option that starts with a recipe and goes on with the best
// use of its product. False means it can't be crafted or sold.
func (m Market) craft(item int32, recipe Recipe, used []int32) (Option, bool) {
	others, cost, ok := m.buyOthers(item, recipe)
	if !ok {
		return Option{}, false
	}
	next := m.options(recipe.Product, used)
	if len(next) == 0 {
		return Option{}, false
	}
	o := next[0]
	o.Each = (o.Each*float64(recipe.Makes) - float64(cost)) / float64(recipe.UnitsOf(item))
	o.Crafts = append([]Craft{{Recipe: recipe, Others: others}}, o.Crafts...)
	return o, true
}

// buyOthers buys one craft's reagents, besides the item. False means one of them
// has too few for sale.
func (m Market) buyOthers(item int32, recipe Recipe) (others []Bought, cost int64, ok bool) {
	for _, in := range recipe.Reagents {
		if in.Item == item {
			continue
		}
		b := Bought{Ingredient: in, Have: m.Have[in.Item]}
		if !b.Have {
			t := m.Trades[in.Item]
			if b.Purchase, ok = (Reagent{Ladder: t.Ladder, Vendor: t.VendorAsks}).Buy(in.Units); !ok {
				return nil, 0, false
			}
		}
		others = append(others, b)
		cost += b.Cost()
	}
	return others, cost, true
}

// UnitsOf returns how many units of one of its reagents a craft uses.
func (r Recipe) UnitsOf(item int32) int64 {
	i := slices.IndexFunc(r.Reagents, func(in Ingredient) bool { return in.Item == item })
	return r.Reagents[i].Units
}
