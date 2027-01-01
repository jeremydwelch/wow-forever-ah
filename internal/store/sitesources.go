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
	Unpriced    []Source          `json:"unpriced"`    // more recipes, with a reagent that's sold out; their cost leaves it out
	Drops       catalog.ItemDrops `json:"drops"`       // what it's looted from, as players recorded it
	Teaches     []Taught          `json:"teaches"`     // the recipes it teaches; empty for most items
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
	TaughtBy   []RecipeItem           `json:"taughtBy"`  // the items that teach it; empty if none do, or the catalog doesn't have them
}

// Taught is a recipe that the item teaches.
type Taught struct {
	Source
	Name    string    `json:"name"`    // of the recipe
	Product *ItemBase `json:"product"` // null if it makes no item, such as an enchant, or the catalog doesn't have it
}

// RecipeItem is an item that teaches a recipe, such as a pattern.
type RecipeItem struct {
	ItemBase
	Drops catalog.ItemDrops `json:"drops"` // what it's looted from, as players recorded it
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
	recipes, unpriced, err := s.sources(ctx, house, rows)
	if err != nil {
		return nil, err
	}
	drops, err := catalog.DropsOf(itemID)
	if err != nil {
		return nil, err
	}
	teaches, err := s.teaches(ctx, house, itemID)
	if err != nil {
		return nil, err
	}
	return &Sources{VendorPrice: nonZero(vendor), Recipes: recipes, Unpriced: unpriced, Drops: drops, Teaches: teaches}, nil
}

// teaches returns the recipes an item teaches, leaving out those the catalog doesn't have.
func (s *Site) teaches(ctx context.Context, house int16, itemID int32) ([]Taught, error) {
	ids, err := catalog.RecipesTaughtBy(itemID)
	if err != nil || len(ids) == 0 {
		return []Taught{}, err
	}
	rows, err := s.q.RecipesTaught(ctx, ids)
	if err != nil {
		return nil, err
	}
	recipes := make([]db.RecipesMakingRow, len(rows))
	for i, r := range rows {
		recipes[i] = db.RecipesMakingRow{ID: r.ID, Profession: r.Profession, Makes: r.Makes, MakesVaries: r.MakesVaries}
	}
	priced, unpriced, err := s.sources(ctx, house, recipes)
	if err != nil {
		return nil, err
	}
	byID := make(map[int32]Source, len(rows))
	for _, source := range slices.Concat(priced, unpriced) {
		byID[source.RecipeID] = source
	}
	out := make([]Taught, len(rows))
	for i, r := range rows {
		out[i] = Taught{Source: byID[r.ID], Name: r.Name}
		if r.ProductID != nil {
			out[i].Product = &ItemBase{ID: *r.ProductID, Name: r.ProductName, Quality: r.Quality, IconURL: r.IconUrl}
		}
	}
	return out, nil
}

// sources prices recipes, cheapest per unit first. Those with a reagent that
// can't be bought now are unpriced.
func (s *Site) sources(ctx context.Context, house int16, rows []db.RecipesMakingRow) (priced, unpriced []Source, err error) {
	ids := make([]int32, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	buys, err := s.craftBuys(ctx, house, ids)
	if err != nil {
		return nil, nil, err
	}
	taughtBy, err := s.taughtBy(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	cooldowns, err := catalog.Cooldowns()
	if err != nil {
		return nil, nil, err
	}
	skills, err := catalog.RecipeSkills()
	if err != nil {
		return nil, nil, err
	}
	learnFrom, err := catalog.RecipeSources()
	if err != nil {
		return nil, nil, err
	}
	priced, unpriced = []Source{}, []Source{}
	for _, r := range rows {
		reagents := buys[r.ID]
		source := Source{
			RecipeID: r.ID, Profession: r.Profession, Makes: r.Makes, Varies: r.MakesVaries,
			Cost: totalCost(reagents), Reagents: orNone(reagents),
			Cooldown: find(cooldowns, r.ID), Skill: find(skills, r.ID),
			LearnFrom: orNone(learnFrom[r.ID]), TaughtBy: orNone(taughtBy[r.ID]),
		}
		if len(reagents) == 0 || anySoldOut(reagents) {
			unpriced = append(unpriced, source)
		} else {
			priced = append(priced, source)
		}
	}
	slices.SortStableFunc(priced, func(a, b Source) int {
		return cmp.Compare(a.Cost*b.Makes, b.Cost*a.Makes) // cost per unit, without rounding
	})
	return priced, unpriced, nil
}

// taughtBy returns the items that teach some recipes, by recipe, leaving out
// items the catalog doesn't have: their pages wouldn't open.
func (s *Site) taughtBy(ctx context.Context, recipes []int32) (map[int32][]RecipeItem, error) {
	teaching, err := catalog.RecipeItems()
	if err != nil {
		return nil, err
	}
	var ids []int32
	for _, r := range recipes {
		ids = append(ids, teaching[r]...)
	}
	rows, err := s.q.ItemBases(ctx, ids)
	if err != nil {
		return nil, err
	}
	items := make(map[int32]RecipeItem, len(rows))
	for _, r := range rows {
		drops, err := catalog.DropsOf(r.ID)
		if err != nil {
			return nil, err
		}
		items[r.ID] = RecipeItem{ItemBase: ItemBase{ID: r.ID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl}, Drops: drops}
	}
	out := map[int32][]RecipeItem{}
	for _, r := range recipes {
		for _, id := range teaching[r] {
			if item, ok := items[id]; ok {
				out[r] = append(out[r], item)
			}
		}
	}
	return out, nil
}

// orNone returns an empty list for nil, so the site gets [] and not null.
func orNone[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
