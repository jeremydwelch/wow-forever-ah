package analyzer

import (
	"context"
	"fmt"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// craftProfits rewrites what every recipe earns in each house, from the house's
// current prices and what its items were worth after the last run.
func (r *run) craftProfits(ctx context.Context, houses []int16) error {
	cooldowns, err := catalog.Cooldowns()
	if err != nil {
		return err
	}
	factions, err := r.raw.HouseFactions(ctx)
	if err != nil {
		return fmt.Errorf("reading factions: %w", err)
	}
	recipes, err := r.recipesByFaction(ctx, factions)
	if err != nil {
		return err
	}
	return r.eachHouse(ctx, houses, func(ctx context.Context, key int16) error {
		recipes := recipes[factions[key]]
		markets, observedAt, err := r.derived.ItemMarkets(ctx, key, recipeItems(recipes))
		if err != nil {
			return fmt.Errorf("craft profits: %w", err)
		}
		var profits map[int32]analysis.Profit
		if !observedAt.IsZero() { // worth alone, without current prices, is out of date
			profits = profitsOf(recipes, cooldowns, markets, analysis.CutPercent(factions[key]))
		}
		if err := r.derived.ReplaceCraftProfits(ctx, key, observedAt, profits); err != nil {
			return err
		}
		r.sum.Profits += len(profits)
		return nil
	})
}

// recipesByFaction returns the recipes for each faction that has a house. They
// differ in what vendors sell to that side.
func (r *run) recipesByFaction(ctx context.Context, factions map[int16]string) (map[string][]store.CraftRecipe, error) {
	out := map[string][]store.CraftRecipe{}
	for _, faction := range factions {
		if _, done := out[faction]; done {
			continue
		}
		vendorItems, err := catalog.VendorItemIDs(faction)
		if err != nil {
			return nil, err
		}
		if out[faction], err = r.derived.CraftRecipes(ctx, vendorItems); err != nil {
			return nil, fmt.Errorf("reading recipes: %w", err)
		}
	}
	return out, nil
}

// recipeItems returns every item the recipes use or make, once each.
func recipeItems(recipes []store.CraftRecipe) []int32 {
	var ids []int32
	for _, recipe := range recipes {
		ids = append(ids, recipe.ProductID)
		for _, g := range recipe.Reagents {
			ids = append(ids, g.ItemID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// profitsOf returns the profit of each recipe whose cost and sale price are known.
func profitsOf(recipes []store.CraftRecipe, cooldowns map[int32]catalog.Cooldown, markets map[int32]store.ItemMarket, cutPercent int64) map[int32]analysis.Profit {
	out := map[int32]analysis.Profit{}
	for _, recipe := range recipes {
		reagents := make([]analysis.Reagent, len(recipe.Reagents))
		for i, g := range recipe.Reagents {
			reagents[i] = analysis.Reagent{PerCraft: g.PerCraft, Ladder: markets[g.ItemID].Ladder, Vendor: g.Vendor}
		}
		m := markets[recipe.ProductID]
		product := analysis.Product{
			Makes: recipe.Makes, Worth: m.Worth, Lowest: m.Low, Buyers: m.Buyers, SalesDays: m.SalesDays,
			Cooldown: cooldowns[recipe.ID].Duration(),
		}
		if p, ok := analysis.ProfitOf(product, reagents, cutPercent); ok {
			out[recipe.ID] = p
		}
	}
	return out
}
