package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// CraftRecipe is a recipe that makes an item.
type CraftRecipe struct {
	ID        int32
	ProductID int32
	Makes     int64 // units one craft makes
	Reagents  []CraftReagent
}

// CraftReagent is one ingredient of a recipe.
type CraftReagent struct {
	ItemID   int32
	PerCraft int64
	Vendor   *int64 // copper per unit; nil if vendors don't sell it
}

// CraftRecipes returns every recipe that makes an item. vendorItems are the items
// that vendors sell.
func (d *Derived) CraftRecipes(ctx context.Context, vendorItems []int32) ([]CraftRecipe, error) {
	rows, err := d.q.CraftRecipes(ctx, vendorItems)
	if err != nil {
		return nil, err
	}
	var out []CraftRecipe
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].ID != r.ID {
			out = append(out, CraftRecipe{ID: r.ID, ProductID: r.ProductID, Makes: r.Makes})
		}
		recipe := &out[len(out)-1]
		recipe.Reagents = append(recipe.Reagents, CraftReagent{
			ItemID: r.ReagentID, PerCraft: int64(r.Quantity), Vendor: nonZero(r.VendorPrice),
		})
	}
	return out, nil
}

// ItemMarket is what one house knows about an item without bonus stats.
type ItemMarket struct {
	Low       *int64          // lowest price now; nil if none is listed
	Ladder    []analysis.Step // the cheapest price steps now, up to 50
	Worth     *int64          // nil if none sold
	UnitsSold *int64          // over analysis.MarketDays days; nil if sales weren't worked out
	Buyers    []analysis.Buyers
	SalesDays int // the house's days with sales worked out
}

// ItemMarkets returns what a house knows about some items, and when its prices
// were observed: the zero time if it has none.
func (d *Derived) ItemMarkets(ctx context.Context, houseKey int16, items []int32) (map[int32]ItemMarket, time.Time, error) {
	return itemMarkets(ctx, d.q, houseKey, items)
}

// itemMarkets returns what a house knows about some items, and when its prices
// were observed: the zero time if it has none.
func itemMarkets(ctx context.Context, q *db.Queries, houseKey int16, items []int32) (map[int32]ItemMarket, time.Time, error) {
	var observedAt time.Time
	prices, err := q.PlainPrices(ctx, db.PlainPricesParams{HouseKey: houseKey, ItemIds: items})
	if err != nil {
		return nil, observedAt, fmt.Errorf("reading item_now: %w", err)
	}
	worth, err := q.PlainWorth(ctx, db.PlainWorthParams{HouseKey: houseKey, ItemIds: items})
	if err != nil {
		return nil, observedAt, fmt.Errorf("reading market_values: %w", err)
	}
	out := make(map[int32]ItemMarket, len(prices))
	for _, p := range prices {
		observedAt = p.ObservedAt // the same for the whole house
		out[p.ItemID] = ItemMarket{Low: p.Low, Ladder: priceSteps(p.LadderPrice, p.LadderUnits)}
	}
	for _, w := range worth {
		m := out[w.ItemID]
		m.Worth, m.UnitsSold, m.Buyers = w.SaleMedian, w.UnitsSold, buyers(w)
		if w.SalesDays != nil {
			m.SalesDays = int(*w.SalesDays)
		}
		out[w.ItemID] = m
	}
	return out, observedAt, nil
}

// buyers joins market_values' three buyer columns, which the table checks are as long.
func buyers(w db.PlainWorthRow) []analysis.Buyers {
	out := make([]analysis.Buyers, len(w.BuyerPrices))
	for i, price := range w.BuyerPrices {
		out[i] = analysis.Buyers{Price: price, Units: w.BuyerUnits[i], Days: int(w.BuyerDays[i])}
	}
	return out
}

// priceSteps joins item_now's two ladder columns, which the table checks are as long.
func priceSteps(prices, units []int64) []analysis.Step {
	out := make([]analysis.Step, len(prices))
	for i, price := range prices {
		out[i] = analysis.Step{Price: price, Units: units[i]}
	}
	return out
}

// ReplaceCraftProfits makes profits, by recipe, the house's current ones, in one
// transaction.
func (d *Derived) ReplaceCraftProfits(ctx context.Context, houseKey int16, observedAt time.Time, profits map[int32]analysis.Profit) error {
	rows := make([]db.InsertCraftProfitsParams, 0, len(profits))
	for id, p := range profits {
		row := db.InsertCraftProfitsParams{
			ObservedAt: observedAt, HouseKey: houseKey, RecipeID: id,
			SalePrice: p.SalePrice, Asking: p.Asking, PerCraft: p.PerCraft, PerDay: p.PerDay,
			Crafts: int32(p.Crafts), //nolint:gosec // at most 1000
		}
		if d := p.Demand; d != nil {
			soldDays, salesDays := int16(d.SoldDays), int16(d.OutOf) //nolint:gosec // at most MarketDays
			row.Sells, row.SoldDays, row.SalesDays = &d.Units, &soldDays, &salesDays
		}
		rows = append(rows, row)
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := d.q.WithTx(tx)
		if err := q.DeleteCraftProfits(ctx, houseKey); err != nil {
			return fmt.Errorf("deleting craft_profits: %w", err)
		}
		if _, err := q.InsertCraftProfits(ctx, rows); err != nil {
			return fmt.Errorf("copying craft_profits: %w", err)
		}
		return nil
	})
}
