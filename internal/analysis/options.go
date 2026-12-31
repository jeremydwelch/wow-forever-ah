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
	Demand    *Demand // for what's sold; nil if there are too few days of sales to say, or for a vendor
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

// Sells returns what the option sells, given the item it's for.
func (o Option) Sells(item int32) int32 {
	if len(o.Crafts) == 0 {
		return item
	}
	return o.Crafts[len(o.Crafts)-1].Recipe.Product
}

// The classes options are listed in, best first.
const (
	sellsInADay = iota // or a vendor buys it
	unknownSales
	mayNotSell // in a day
	loses
)

func (o Option) class() int {
	switch {
	case o.Each <= 0:
		return loses
	case o.Vendor || o.Demand != nil && o.Demand.Units > 0:
		return sellsInADay
	case o.Demand == nil:
		return unknownSales
	}
	return mayNotSell
}

// score ranks the options of a class: by Each, or by how much and how often for
// those that may not sell in a day.
func (o Option) score() float64 {
	if o.class() == mayNotSell {
		return o.Each * float64(o.Demand.SoldDays)
	}
	return o.Each
}

// Options returns what one unit of an item earns by each use, best first: selling
// it, and selling each thing that can be made from it in any number of steps, by
// the best way to make and sell it. A recipe is left out if a reagent isn't for sale.
func (m Market) Options(item int32) []Option {
	made := m.made(item, nil)
	slices.SortStableFunc(made, compareOptions)
	out := m.sales(item)
	seen := map[int32]bool{}
	for _, o := range made {
		product := o.Sells(item)
		if !seen[product] {
			seen[product] = true
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, compareOptions)
	return out
}

// Top returns the first n of some sorted options, and always those that sell the
// item as it is.
func Top(options []Option, n int) []Option {
	var out []Option
	for i, o := range options {
		if i < n || len(o.Crafts) == 0 {
			out = append(out, o)
		}
	}
	return out
}

// made returns every way to make something from an item and sell it. It leaves out
// recipes that make something in before, the items already used, because some
// recipes go in circles.
func (m Market) made(item int32, before []int32) []Option {
	var out []Option
	used := append(slices.Clip(before), item)
	for _, recipe := range m.Uses[item] {
		if !slices.Contains(used, recipe.Product) {
			out = append(out, m.craft(item, recipe, used)...)
		}
	}
	return out
}

// compareOptions sorts by class, and in a class by score. An option with only an
// asking price comes last in its class.
func compareOptions(a, b Option) int {
	asking := func(o Option) int {
		if o.Asking {
			return 1
		}
		return 0
	}
	return cmp.Or(cmp.Compare(a.class(), b.class()), cmp.Compare(asking(a), asking(b)), cmp.Compare(b.score(), a.score()))
}

// sales returns the ways to sell an item as it is.
func (m Market) sales(item int32) []Option {
	var out []Option
	t := m.Trades[item]
	if price, asking, ok := t.SalePrice(); ok {
		each := float64(price*(100-m.CutPercent)) / 100
		o := Option{Each: each, SalePrice: price, AfterCut: each, Asking: asking}
		if demand, known := t.Demand(); known {
			o.Demand = &demand
		}
		out = append(out, o)
	}
	if t.VendorPays > 0 {
		out = append(out, Option{Each: float64(t.VendorPays), Vendor: true, SalePrice: t.VendorPays, AfterCut: float64(t.VendorPays)})
	}
	return out
}

// Sale returns the way to sell an item as it is that earns the most. False if it
// has no price and vendors don't buy it.
func (m Market) Sale(item int32) (Option, bool) {
	sales := m.sales(item)
	if len(sales) == 0 {
		return Option{}, false
	}
	return slices.MaxFunc(sales, func(a, b Option) int { return cmp.Compare(a.Each, b.Each) }), true
}

// craft returns the options that start with a recipe: the sales of its product, and
// everything made from that. None if a reagent isn't for sale.
func (m Market) craft(item int32, recipe Recipe, used []int32) []Option {
	others, cost, ok := m.buyOthers(item, recipe)
	if !ok {
		return nil
	}
	next := append(m.sales(recipe.Product), m.made(recipe.Product, used)...)
	for i, o := range next {
		next[i].Each = (o.Each*float64(recipe.Makes) - float64(cost)) / float64(recipe.UnitsOf(item))
		next[i].Crafts = append([]Craft{{Recipe: recipe, Others: others}}, o.Crafts...)
	}
	return next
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
	for _, recipe := range m.Blocked(item) {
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

// Blocked returns the recipes that use an item but lead to no option, except any
// that only make the item again.
func (m Market) Blocked(item int32) []Recipe {
	var out []Recipe
	for _, r := range m.Uses[item] {
		if r.Product != item && len(m.craft(item, r, []int32{item})) == 0 {
			out = append(out, r)
		}
	}
	return out
}
