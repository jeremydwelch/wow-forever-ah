package analysis

import "slices"

// Reagent is one ingredient of a recipe and where it can be bought.
type Reagent struct {
	PerCraft int64  // units one craft uses
	Ladder   []Step // for sale at auction, cheapest first
	Vendor   *int64 // copper per unit; nil if vendors don't sell it
}

// Purchase is the cheapest way to buy some units of a reagent. Costs are totals
// in copper.
type Purchase struct {
	AuctionUnits, AuctionCost int64
	VendorUnits, VendorCost   int64
}

// Cost returns what the purchase costs in all.
func (p Purchase) Cost() int64 { return p.AuctionCost + p.VendorCost }

// Buy buys the cheapest units: those listed below the vendor price, then the
// rest from the vendor, who never runs out. False means too few are for sale.
// Like Facts.Cost, it assumes a listing can be bought in part.
func (r Reagent) Buy(units int64) (Purchase, bool) {
	var p Purchase
	p.AuctionUnits, p.AuctionCost = takeCheapest(r.worthBuying(), units)
	left := units - p.AuctionUnits
	if left > 0 && r.Vendor == nil {
		return Purchase{}, false
	}
	if left > 0 {
		p.VendorUnits, p.VendorCost = left, left**r.Vendor
	}
	return p, true
}

// worthBuying returns the price steps below the vendor price.
func (r Reagent) worthBuying() []Step {
	if r.Vendor == nil {
		return r.Ladder
	}
	i := slices.IndexFunc(r.Ladder, func(s Step) bool { return s.Price >= *r.Vendor })
	if i < 0 {
		return r.Ladder
	}
	return r.Ladder[:i]
}

// BuyReagents buys what the given number of crafts needs, one purchase per
// reagent, in order. False means the cost isn't known: a reagent has too few
// for sale, or the recipe has no reagents, which would make it look free.
func BuyReagents(reagents []Reagent, crafts int64) ([]Purchase, bool) {
	if crafts <= 0 || len(reagents) == 0 {
		return nil, false
	}
	out := make([]Purchase, len(reagents))
	for i, r := range reagents {
		p, ok := r.Buy(r.PerCraft * crafts)
		if !ok {
			return nil, false
		}
		out[i] = p
	}
	return out, true
}

// TotalCost adds up purchases, in copper.
func TotalCost(purchases []Purchase) int64 {
	var total int64
	for _, p := range purchases {
		total += p.Cost()
	}
	return total
}
