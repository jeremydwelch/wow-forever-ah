package analyzer

import (
	"context"
	"fmt"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// crafterShare is how many percent of an item's sales one crafter gets. It's a
// guess until sell odds are measured (docs/briefs.md).
const crafterShare = 25

// craftProfits rewrites what every recipe earns in each house, from the house's
// current prices and what its items were worth after the last run.
func (r *run) craftProfits(ctx context.Context, houses []int16) error {
	vendorItems, err := vendorItemIDs()
	if err != nil {
		return err
	}
	recipes, err := r.derived.CraftRecipes(ctx, vendorItems)
	if err != nil {
		return fmt.Errorf("reading recipes: %w", err)
	}
	factions, err := r.raw.HouseFactions(ctx)
	if err != nil {
		return fmt.Errorf("reading factions: %w", err)
	}
	items := recipeItems(recipes)
	return r.eachHouse(ctx, houses, func(ctx context.Context, key int16) error {
		markets, observedAt, err := r.derived.ItemMarkets(ctx, key, items)
		if err != nil {
			return fmt.Errorf("craft profits: %w", err)
		}
		var profits map[int32]analysis.Profit
		if !observedAt.IsZero() { // worth alone, without current prices, is out of date
			profits = profitsOf(recipes, markets, termsFor(factions[key]))
		}
		if err := r.derived.ReplaceCraftProfits(ctx, key, observedAt, profits); err != nil {
			return err
		}
		r.sum.Profits += len(profits)
		return nil
	})
}

func vendorItemIDs() ([]int32, error) {
	list, err := catalog.LoadVendorItems("")
	if err != nil {
		return nil, err
	}
	ids := make([]int32, len(list.Items))
	for i, it := range list.Items {
		ids[i] = int32(it.ID) //nolint:gosec // the list is compiled in, and its IDs are small
	}
	return ids, nil
}

// termsFor returns the terms at a faction's houses. Blackwater, the neutral one,
// keeps more of each sale.
func termsFor(faction string) analysis.Terms {
	terms := analysis.Terms{CutPercent: 5, SharePercent: crafterShare}
	if faction == "Blackwater" {
		terms.CutPercent = 15
	}
	return terms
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
func profitsOf(recipes []store.CraftRecipe, markets map[int32]store.ItemMarket, terms analysis.Terms) map[int32]analysis.Profit {
	out := map[int32]analysis.Profit{}
	for _, recipe := range recipes {
		reagents := make([]analysis.Reagent, len(recipe.Reagents))
		for i, g := range recipe.Reagents {
			reagents[i] = analysis.Reagent{PerCraft: g.PerCraft, Ladder: markets[g.ItemID].Ladder, Vendor: g.Vendor}
		}
		m := markets[recipe.ProductID]
		product := analysis.Product{Makes: recipe.Makes, Worth: m.Worth, Lowest: m.Low, UnitsSold: m.UnitsSold}
		if p, ok := analysis.ProfitOf(product, reagents, terms); ok {
			out[recipe.ID] = p
		}
	}
	return out
}
