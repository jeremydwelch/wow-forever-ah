package analysis

// halfTrust is how many crafts' worth must sell a day for a profit to count half
// when ranking. It's a guess until sell odds are measured (docs/briefs.md).
const halfTrust = 50

// SalesFactor returns how much of a profit to count when ranking, from 0 to 1, by
// how many crafts' worth of the product sells a day. It levels off: going from 5
// to 50 a day matters a lot, from 500 to 5,000 hardly. unitsSold is over
// MarketDays days, and nil if sales weren't worked out.
func SalesFactor(unitsSold *int64, makes int64) float64 {
	if unitsSold == nil {
		return 0
	}
	perDay := float64(*unitsSold) / float64(MarketDays*makes)
	return perDay / (perDay + halfTrust)
}

// SellsSlowly reports whether a profit counts less than half. False if sales
// weren't worked out.
func SellsSlowly(unitsSold *int64, makes int64) bool {
	return unitsSold != nil && SalesFactor(unitsSold, makes) < 0.5
}
