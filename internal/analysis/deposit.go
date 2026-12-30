package analysis

import "time"

// minDeposit is the least a deposit can be, in copper.
const minDeposit = 1

// Deposit returns what it costs to list a stack for 2, 8 or 24 hours, in
// copper. The seller gets it back if the stack sells, and loses it if not.
// sellPrice is catalog.items.sell_price for the whole stack, not vendor_pays: even
// what vendors refuse has a deposit. The normal houses' rates match real deposits;
// the neutral ones' haven't been checked. False means auctions can't last that long.
func Deposit(sellPrice int64, duration time.Duration, faction string) (int64, bool) {
	var percent int64
	switch duration {
	case 2 * time.Hour:
		percent = 5
	case 8 * time.Hour:
		percent = 20
	case 24 * time.Hour:
		percent = 60
	default:
		return 0, false
	}
	if faction == neutral {
		percent *= 5
	}
	return max(minDeposit, sellPrice*percent/100), true
}
