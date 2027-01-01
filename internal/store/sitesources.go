package store

import (
	"cmp"
	"context"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// Sources is how to get an item, other than buying it at auction.
type Sources struct {
	VendorPrice *int64            `json:"vendorPrice"` // for one; null if vendors don't sell it
	Recipes     []Source          `json:"recipes"`     // cheapest per unit first
	Unpriced    int               `json:"unpriced"`    // more recipes, with a reagent that can't be bought now
	Drops       catalog.ItemDrops `json:"drops"`       // what it's looted from, as players recorded it
}

// Source is a recipe that makes the item, and what one craft costs.
type Source struct {
	RecipeID   int32                  `json:"recipeId"`
	Profession string                 `json:"profession"`
	Makes      int64                  `json:"makes"`  // units one craft makes
	Varies     bool                   `json:"varies"` // makes is an average
	Cost       int64                  `json:"cost"`   // of one craft's reagents
	Reagents   []CraftBuy             `json:"reagents"`
	Cooldown   *catalog.Cooldown      `json:"cooldown"`  // null if there's none
	Skill      *catalog.Skill         `json:"skill"`     // null if not known
	LearnFrom  []catalog.RecipeSource `json:"learnFrom"` // empty if not known
}

// Sources returns how to get an item in a house.
func (s *Site) Sources(ctx context.Context, houseID, itemID int32) (*Sources, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	vendorItems, err := s.vendorItems(ctx, house)
	if err != nil {
		return nil, err
	}
	vendor, err := s.q.VendorPrice(ctx, db.VendorPriceParams{VendorItems: vendorItems, ItemID: itemID})
	if err != nil {
		return nil, notFound(err)
	}
	rows, err := s.q.RecipesMaking(ctx, itemID)
	if err != nil {
		return nil, err
	}
	recipes, err := s.sources(ctx, house, rows)
	if err != nil {
		return nil, err
	}
	drops, err := catalog.DropsOf(itemID)
	if err != nil {
		return nil, err
	}
	return &Sources{VendorPrice: nonZero(vendor), Recipes: recipes, Unpriced: len(rows) - len(recipes), Drops: drops}, nil
}

// sources prices recipes, leaving out those with a reagent that can't be bought now.
func (s *Site) sources(ctx context.Context, house int16, rows []db.RecipesMakingRow) ([]Source, error) {
	ids := make([]int32, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	buys, err := s.craftBuys(ctx, house, ids)
	if err != nil {
		return nil, err
	}
	cooldowns, err := catalog.Cooldowns()
	if err != nil {
		return nil, err
	}
	skills, err := catalog.RecipeSkills()
	if err != nil {
		return nil, err
	}
	learnFrom, err := catalog.RecipeSources()
	if err != nil {
		return nil, err
	}
	out := []Source{}
	for _, r := range rows {
		if reagents, ok := buys[r.ID]; ok {
			out = append(out, Source{
				RecipeID: r.ID, Profession: r.Profession, Makes: r.Makes, Varies: r.MakesVaries,
				Cost: totalCost(reagents), Reagents: reagents,
				Cooldown: find(cooldowns, r.ID), Skill: find(skills, r.ID), LearnFrom: orNone(learnFrom[r.ID]),
			})
		}
	}
	slices.SortStableFunc(out, func(a, b Source) int {
		return cmp.Compare(a.Cost*b.Makes, b.Cost*a.Makes) // cost per unit, without rounding
	})
	return out, nil
}

// orNone returns an empty list for nil, so the site gets [] and not null.
func orNone[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
