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

// Options returns what one unit of an item earns by each use, best first. Each
// recipe that uses it has an option that sells what it makes, and another that
// crafts further if that earns more. A recipe is left out if a reagent isn't for
// sale or its product can't be sold.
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
		out = append(out, m.craft(item, recipe, used)...)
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

// craft returns the options that start with a recipe: the best use of its product,
// and the best sale of it if that's another one. None if it can't be crafted or sold.
func (m Market) craft(item int32, recipe Recipe, used []int32) []Option {
	others, cost, ok := m.buyOthers(item, recipe)
	if !ok {
		return nil
	}
	next := bestAndSale(m.options(recipe.Product, used))
	for i, o := range next {
		next[i].Each = (o.Each*float64(recipe.Makes) - float64(cost)) / float64(recipe.UnitsOf(item))
		next[i].Crafts = append([]Craft{{Recipe: recipe, Others: others}}, o.Crafts...)
	}
	return next
}

// bestAndSale returns the first of some sorted options, and the first that crafts
// nothing if that's another one.
func bestAndSale(options []Option) []Option {
	sale := slices.IndexFunc(options, func(o Option) bool { return len(o.Crafts) == 0 })
	if sale <= 0 {
		return options[:min(1, len(options))]
	}
	return []Option{options[0], options[sale]}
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

// ReagentUse is a reagent and how many options need it.
type ReagentUse struct {
	Item int32
	Uses int
}

// ReagentUses returns the reagents most worth having: those that options need
// besides the item, and those that keep a recipe from being an option. Most used first, then by the best option. Not what vendors sell.
func (m Market) ReagentUses(item int32, options []Option) []ReagentUse {
	var out []ReagentUse
	count := func(reagents []int32) {
		slices.Sort(reagents)
		for _, id := range slices.Compact(reagents) {
			if id == item || m.Trades[id].VendorAsks != nil {
				continue
			}
			i := slices.IndexFunc(out, func(u ReagentUse) bool { return u.Item == id })
			if i < 0 {
				i = len(out)
				out = append(out, ReagentUse{Item: id})
			}
			out[i].Uses++
		}
	}
	for _, o := range options {
		count(o.reagents())
	}
	for _, recipe := range Unused(m.Uses[item], options) {
		count(m.missing(item, recipe))
	}
	slices.SortStableFunc(out, func(a, b ReagentUse) int { return cmp.Compare(b.Uses, a.Uses) })
	return out
}

// reagents returns what all the crafts need besides the item.
func (o Option) reagents() []int32 {
	var out []int32
	for _, c := range o.Crafts {
		for _, b := range c.Others {
			out = append(out, b.Item)
		}
	}
	return out
}

// missing returns a recipe's reagents with too few for sale, besides the item.
func (m Market) missing(item int32, recipe Recipe) []int32 {
	var out []int32
	for _, in := range recipe.Reagents {
		t := m.Trades[in.Item]
		if _, ok := (Reagent{Ladder: t.Ladder, Vendor: t.VendorAsks}).Buy(in.Units); !ok && in.Item != item {
			out = append(out, in.Item)
		}
	}
	return out
}

// Unused returns the recipes that no option starts with.
func Unused(recipes []Recipe, options []Option) []Recipe {
	started := map[int32]bool{}
	for _, o := range options {
		if len(o.Crafts) > 0 {
			started[o.Crafts[0].Recipe.ID] = true
		}
	}
	var out []Recipe
	for _, r := range recipes {
		if !started[r.ID] {
			out = append(out, r)
		}
	}
	return out
}
