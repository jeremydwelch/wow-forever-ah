package store

import (
	"context"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

const (
	minVendorProfit = 5 // copper per unit; web/src/pages/VendorPage.tsx says so too
	maxVendorDeals  = 100
)

// VendorDeals is what a house lists for less than a vendor pays.
type VendorDeals struct {
	UpdatedAt *time.Time   `json:"updatedAt"` // null if there are no deals
	Deals     []VendorDeal `json:"deals"`     // most profit first
}

// VendorDeal is an item that can be bought and sold to any vendor for more.
type VendorDeal struct {
	ItemBase
	Variant     string `json:"variant"`     // "" for no bonus stats
	VendorPrice int64  `json:"vendorPrice"` // what a vendor pays for one
	Low         int64  `json:"low"`
	Units       int64  `json:"units"` // cheap enough to gain from
	Cost        int64  `json:"cost"`  // to buy all of those
	Profit      int64  `json:"profit"`
}

// VendorDeals finds what a house lists for less than a vendor pays.
func (s *Site) VendorDeals(ctx context.Context, houseID int32) (*VendorDeals, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.VendorDeals(ctx, db.VendorDealsParams{HouseKey: house, MinProfit: minVendorProfit, MaxDeals: maxVendorDeals})
	if err != nil {
		return nil, err
	}
	out := &VendorDeals{Deals: make([]VendorDeal, len(rows))}
	for i, r := range rows {
		out.UpdatedAt = &r.ObservedAt // the same for the whole house
		out.Deals[i] = VendorDeal{
			ItemBase: ItemBase{ID: r.ID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl},
			Variant:  r.VariantKey, VendorPrice: r.VendorPays, Low: r.Low,
			Units: r.Units, Cost: r.Cost, Profit: r.Units*r.VendorPays - r.Cost,
		}
	}
	return out, nil
}
