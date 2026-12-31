package store

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// Inside is what opening a container gives, as players recorded it, and what
// that sells for now.
type Inside struct {
	Opened int          `json:"opened"` // how many were opened; few says little
	Coins  int64        `json:"coins"`  // copper in an average one
	Each   float64      `json:"each"`   // what an average one's contents sell for, coins included
	Items  []InsideItem `json:"items"`  // what adds the most to each first
	Others int          `json:"others"` // more kinds of item found, which the catalog doesn't have
}

// InsideItem is one item found in a container.
type InsideItem struct {
	ItemBase
	Seen   int      `json:"seen"`   // containers that had it
	Units  float64  `json:"units"`  // in an average container
	Each   *float64 `json:"each"`   // what one sells for, after the auction house's cut; null if it has no price
	Adds   float64  `json:"adds"`   // what it adds to an average container; 0 with no price
	Vendor bool     `json:"vendor"` // sold to a vendor, not at auction
	Asking bool     `json:"asking"` // none sold, so it's only what sellers ask
}

// inside prices what's in a container, selling each item the way that earns
// most. Nil if nobody recorded opening the item.
func (s *Site) inside(ctx context.Context, house int16, cutPercent int64, itemID int32) (*Inside, error) {
	containers, err := catalog.Containers()
	if err != nil {
		return nil, err
	}
	container, ok := containers[itemID]
	if !ok {
		return nil, nil
	}
	ids := make([]int32, len(container.Items))
	for i, c := range container.Items {
		ids[i] = c.ID
	}
	vendorItems, err := catalog.VendorItemIDs()
	if err != nil {
		return nil, err
	}
	items, err := s.q.VendorPrices(ctx, db.VendorPricesParams{VendorItems: vendorItems, ItemIds: ids})
	if err != nil {
		return nil, fmt.Errorf("reading items: %w", err)
	}
	data := optionData{items: make(map[int32]db.VendorPricesRow, len(items))}
	for _, i := range items {
		data.items[i.ID] = i
	}
	markets, _, err := itemMarkets(ctx, s.q, house, ids)
	if err != nil {
		return nil, err
	}
	return data.inside(container, analysis.Market{Trades: data.trades(markets), CutPercent: cutPercent}), nil
}

func (d optionData) inside(container catalog.Container, market analysis.Market) *Inside {
	in := &Inside{Opened: container.Opened, Coins: container.Coins, Each: float64(container.Coins), Items: []InsideItem{}}
	earns := map[int32]float64{} // what each item adds to an average container
	for _, c := range container.Items {
		if _, known := d.items[c.ID]; !known {
			in.Others++
			continue
		}
		units := float64(c.Units) / float64(container.Opened)
		item := InsideItem{ItemBase: d.base(c.ID), Seen: c.Seen, Units: roundCents(units)}
		if sale, ok := market.Sale(c.ID); ok {
			each := roundCents(sale.Each)
			item.Each, item.Vendor, item.Asking = &each, sale.Vendor, sale.Asking
			earns[c.ID] = sale.Each * units
			item.Adds = roundCents(earns[c.ID])
			in.Each += earns[c.ID]
		}
		in.Items = append(in.Items, item)
	}
	slices.SortStableFunc(in.Items, func(a, b InsideItem) int { return cmp.Compare(earns[b.ID], earns[a.ID]) })
	in.Each = roundCents(in.Each)
	return in
}

func roundCents(v float64) float64 { return math.Round(v*100) / 100 }
