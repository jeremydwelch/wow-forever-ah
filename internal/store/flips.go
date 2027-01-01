package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

const (
	minFlipProfit = 1000 // copper; web/src/pages/FlipsPage.tsx says so too
	maxFlips      = 100
)

// Flips is what a house lists that can be sold there again for more.
type Flips struct {
	UpdatedAt *time.Time `json:"updatedAt"` // null if there are no flips
	Flips     []Flip     `json:"flips"`     // most profit first
}

// Flip is an item's cheapest units, to buy and sell again (analysis.FlipOf).
type Flip struct {
	ItemBase
	Variant   string `json:"variant"` // "" for no bonus stats
	Units     int64  `json:"units"`
	Low       int64  `json:"low"`       // what the cheapest of them costs
	Dearest   int64  `json:"dearest"`   // and the dearest
	Cost      int64  `json:"cost"`      // of all of them
	SalePrice int64  `json:"salePrice"` // for one, before the cut
	Deposits  int64  `json:"deposits"`  // expected to be lost
	Profit    int64  `json:"profit"`
}

// Flips finds what a house lists that can be sold there again for more.
func (s *Site) Flips(ctx context.Context, houseID int32) (*Flips, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	faction, err := s.q.HouseFaction(ctx, house)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.FlipCandidates(ctx, house)
	if err != nil {
		return nil, err
	}
	out := &Flips{Flips: []Flip{}}
	for _, r := range rows {
		f, ok := analysis.FlipOf(resale(r), faction)
		if !ok || f.Profit < minFlipProfit {
			continue
		}
		out.UpdatedAt = &r.ObservedAt // the same for the whole house
		out.Flips = append(out.Flips, Flip{
			ItemBase: ItemBase{ID: r.ID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl}, Variant: r.VariantKey,
			Units: f.Units, Low: r.LadderPrice[0], Dearest: f.Dearest, Cost: f.Cost,
			SalePrice: f.SalePrice, Deposits: f.Deposits, Profit: f.Profit,
		})
	}
	slices.SortFunc(out.Flips, func(a, b Flip) int {
		return cmp.Or(cmp.Compare(b.Profit, a.Profit), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Variant, b.Variant))
	})
	out.Flips = out.Flips[:min(len(out.Flips), maxFlips)]
	return out, nil
}

func resale(r db.FlipCandidatesRow) analysis.Resale {
	out := analysis.Resale{
		Ladder: priceSteps(r.LadderPrice, r.LadderUnits), More: len(r.LadderPrice) == maxLadder,
		Worth: r.SaleMedian, Buyers: buyers(r.BuyerPrices, r.BuyerUnits, r.BuyerDays),
		SellPrice: r.SellPrice, Stackable: r.IsStackable,
	}
	if r.SalesDays != nil {
		out.SalesDays = int(*r.SalesDays)
	}
	return out
}
