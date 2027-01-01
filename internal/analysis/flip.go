package analysis

import "time"

// Resale is an item to buy at auction and sell there again.
type Resale struct {
	Ladder    []Step   // for sale now, cheapest first
	More      bool     // more is for sale above the ladder's last step
	Worth     *int64   // MarketValue.SaleMedian; nil if none sold
	Buyers    []Buyers // MarketValue.Buyers
	SalesDays int      // the house's days with sales worked out
	SellPrice int64    // catalog.items.sell_price for one, which the deposit is a share of
	Stackable bool
}

// Flip is the cheapest units of an item, to sell again for more. Amounts are
// for all the units together, in copper.
type Flip struct {
	Units     int64
	Dearest   int64 // the most any of them costs
	Cost      int64
	SalePrice int64 // for one, before the cut
	Deposits  int64 // what listings that don't sell can be expected to lose
	Profit    int64
	Demand    Demand // at SalePrice
}

// FlipOf returns the flip that earns the most, out of those one seller can expect
// to sell in a day. It buys every unit below the price it sells for, because any
// left would sell first. False means no such flip earns anything.
func FlipOf(r Resale, faction string) (Flip, bool) {
	var best, f Flip
	for i, step := range r.Ladder {
		f.Units += step.Units
		f.Dearest = step.Price
		f.Cost += step.Units * step.Price
		next, known := r.after(i)
		if !known {
			break
		}
		product := Product{Worth: r.Worth, Lowest: next, Buyers: r.Buyers, SalesDays: r.SalesDays}
		if !f.sell(product, r, faction) {
			continue
		}
		if f.Profit > best.Profit {
			best = f
		}
	}
	return best, best.Profit > 0
}

// after returns the lowest price left once the steps up to i are bought, nil if
// nothing is left. False means the ladder doesn't say.
func (r Resale) after(i int) (*int64, bool) {
	if i+1 < len(r.Ladder) {
		return &r.Ladder[i+1].Price, true
	}
	return nil, !r.More
}

// sell fills in what selling the units earns. False means they may not all sell
// in a day.
func (f *Flip) sell(product Product, r Resale, faction string) bool {
	demand, known := product.Demand()
	if !known || demand.Units < f.Units {
		return false
	}
	f.Demand = demand
	f.SalePrice, _, _ = product.SalePrice()
	f.Deposits = lostDeposits(r.SellPrice*f.Units, r.Stackable, faction)
	f.Profit = f.Units*f.SalePrice*(100-CutPercent(faction))/100 - f.Cost - f.Deposits
	return true
}

// lostDeposits is what a stack can be expected to lose until it sells, listed again
// for 24 hours each time it doesn't. Demand is what sells on sellPercent of days, so
// each sale comes with (100 - sellPercent) / sellPercent failed listings.
func lostDeposits(sellPrice int64, stackable bool, faction string) int64 {
	deposit, _ := Deposit(sellPrice, 24*time.Hour, faction)
	percent := sellPercent(stackable)
	return divUp(deposit*(100-percent), percent)
}
