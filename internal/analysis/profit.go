package analysis

import (
	"math"
	"sort"
	"time"
)

// maxCrafts is where counting profitable crafts stops: reagents that only come
// from a vendor never run out.
const maxCrafts = 1000

// Product is what a recipe makes and how it sells.
type Product struct {
	Makes     int64         // units one craft makes
	Worth     *int64        // MarketValue.SaleMedian; nil if none sold
	Lowest    *int64        // lowest price now; nil if none is listed
	UnitsSold *int64        // over MarketDays days; nil if sales weren't worked out
	Buyers    []Buyers      // MarketValue.Buyers
	SalesDays int           // the house's days with sales worked out
	Cooldown  time.Duration // between two crafts; 0 if there's none
}

// SalePrice returns the price to expect for one unit: what it's worth, or the
// lowest listing if that's less. Asking means nothing sold, so it's only what
// sellers ask. False means there is no price at all.
func (p Product) SalePrice() (price int64, asking, ok bool) {
	switch {
	case p.Worth != nil && p.Lowest != nil:
		return min(*p.Worth, *p.Lowest), false, true
	case p.Worth != nil:
		return *p.Worth, false, true
	case p.Lowest != nil:
		return *p.Lowest, true, true
	}
	return 0, false, false
}

// neutral is the faction whose auction houses take a bigger cut and deposit.
const neutral = "Blackwater"

// CutPercent returns what the auction house keeps of a sale at a faction's houses.
func CutPercent(faction string) int64 {
	if faction == neutral {
		return 15
	}
	return 5
}

// Profit is what a recipe earns, in copper, without the deposit.
type Profit struct {
	SalePrice int64   // per unit, before the cut
	Asking    bool    // SalePrice is only an asking price
	PerCraft  int64   // for the first craft, which has the cheapest reagents; negative is a loss
	Crafts    int64   // how many crafts in a row each earn something, up to maxCrafts
	Demand    *Demand // for the product; nil if there are too few days of sales to say
	PerDay    *int64  // on the units one crafter sells in a day, or fewer with a cooldown; nil like Demand
}

// ProfitOf works out a recipe's profit. False means the sale price or the cost
// of one craft isn't known.
func ProfitOf(product Product, reagents []Reagent, cutPercent int64) (Profit, bool) {
	price, asking, ok := product.SalePrice()
	if !ok {
		return Profit{}, false
	}
	earned := price * product.Makes * (100 - cutPercent) / 100
	first, ok := profitFor(reagents, 1, earned)
	if !ok {
		return Profit{}, false
	}
	p := Profit{SalePrice: price, Asking: asking, PerCraft: first, Crafts: profitableCrafts(reagents, earned)}
	if demand, known := product.Demand(); known {
		perDay := dayProfit(product, reagents, demand.Units, earned, p.Crafts)
		p.Demand, p.PerDay = &demand, &perDay
	}
	return p, true
}

// profitFor returns the profit on a number of crafts that each earn the same.
func profitFor(reagents []Reagent, crafts, earned int64) (int64, bool) {
	bought, ok := BuyReagents(reagents, crafts)
	return crafts*earned - TotalCost(bought), ok
}

// profitableCrafts counts the crafts that each earn more than their reagents
// cost. Each craft costs at least as much as the one before, so once one
// doesn't pay, no later one does, and a binary search finds it.
func profitableCrafts(reagents []Reagent, earned int64) int64 {
	return int64(sort.Search(maxCrafts, func(done int) bool {
		var before int64
		if done > 0 {
			before, _ = profitFor(reagents, int64(done), earned)
		}
		after, ok := profitFor(reagents, int64(done)+1, earned)
		return !ok || after <= before
	}))
}

// dayProfit returns the profit on the units sold in a day, making no more than the
// crafts that pay or the cooldown allows. That can be a part of a craft, when one
// makes more than a day's sales. Reagents are priced for whole crafts, rounded up.
func dayProfit(product Product, reagents []Reagent, units, earned, crafts int64) int64 {
	perDay := float64(units) / float64(product.Makes)
	if product.Cooldown > 0 {
		perDay = min(perDay, float64(24*time.Hour)/float64(product.Cooldown))
	}
	batch := min(int64(math.Ceil(perDay)), crafts)
	if batch == 0 {
		return 0
	}
	profit, _ := profitFor(reagents, batch, earned)
	return int64(float64(profit) * min(perDay, float64(batch)) / float64(batch))
}
