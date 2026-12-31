package store

import (
	"context"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// Profession is one that makes items.
type Profession struct {
	ID      int32  `json:"id"`
	Name    string `json:"name"`
	Recipes int64  `json:"recipes"` // that make an item
}

// Crafts is what a profession's recipes earn in a house. Recipes without a known
// cost or sale price are left out.
type Crafts struct {
	UpdatedAt *time.Time `json:"updatedAt"` // null if there are no crafts
	Crafts    []Craft    `json:"crafts"`    // most profit a day first, and those that may not sell in a day last
}

// Craft is a recipe and what it earns, without the deposit.
type Craft struct {
	RecipeID   int32                  `json:"recipeId"`
	Product    ItemBase               `json:"product"`
	Makes      int64                  `json:"makes"`      // units one craft makes
	Varies     bool                   `json:"varies"`     // makes is an average
	SalePrice  int64                  `json:"salePrice"`  // expected per unit, before the auction house's cut
	Asking     bool                   `json:"asking"`     // nothing sold, so salePrice is only what sellers ask
	Cost       int64                  `json:"cost"`       // of one craft's reagents
	Profit     int64                  `json:"profit"`     // on one craft; negative is a loss
	Profitable int32                  `json:"profitable"` // how many crafts in a row each earn something, up to 1000
	Sells      *int64                 `json:"sells"`      // units one seller can expect to sell in a day; 0 if maybe none, null if there are too few days to say
	Confidence string                 `json:"confidence"` // in sells: "high" or "medium"
	SoldDays   int16                  `json:"soldDays"`   // days any sold for salePrice or more
	SalesDays  int16                  `json:"salesDays"`  // out of this many
	PerDay     *int64                 `json:"perDay"`     // profit on what sells in a day, or less with a cooldown; null like sells
	Reagents   []CraftBuy             `json:"reagents"`
	Cooldown   *catalog.Cooldown      `json:"cooldown"`  // null if there's none
	Skill      *catalog.Skill         `json:"skill"`     // null if not known
	LearnFrom  []catalog.RecipeSource `json:"learnFrom"` // empty if not known
}

// CraftBuy is the cheapest way to buy a reagent for one craft.
type CraftBuy struct {
	ItemBase
	Units       int64 `json:"units"`
	VendorUnits int64 `json:"vendorUnits"` // how many of the units to buy from a vendor
	Cost        int64 `json:"cost"`        // of all the units
}

// Professions lists the professions that make items.
func (s *Site) Professions(ctx context.Context) ([]Profession, error) {
	rows, err := s.q.Professions(ctx)
	out := make([]Profession, len(rows))
	for i, r := range rows {
		out[i] = Profession{ID: r.ID, Name: r.Name, Recipes: r.Recipes}
	}
	return out, err
}

// Crafts returns what a profession's recipes earn in a house.
func (s *Site) Crafts(ctx context.Context, houseID, professionID int32) (*Crafts, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.SiteCrafts(ctx, db.SiteCraftsParams{HouseKey: house, ProfessionID: professionID})
	if err != nil {
		return nil, err
	}
	recipes := make([]int32, len(rows))
	for i, r := range rows {
		recipes[i] = r.RecipeID
	}
	buys, err := s.craftBuys(ctx, house, recipes)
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
	out := &Crafts{Crafts: make([]Craft, 0, len(rows))}
	for _, r := range rows {
		// The analyzer saves prices just before profits, so for a moment a reagent
		// can be sold out while its recipe still has a profit.
		reagents, ok := buys[r.RecipeID]
		if !ok {
			continue
		}
		out.UpdatedAt = &r.ObservedAt // the same for the whole house
		out.Crafts = append(out.Crafts, Craft{
			RecipeID: r.RecipeID,
			Product:  ItemBase{ID: r.ProductID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl},
			Makes:    r.Makes, Varies: r.MakesVaries, SalePrice: r.SalePrice, Asking: r.Asking,
			Sells: r.Sells, Confidence: confidence(r.Stackable), SoldDays: orZero(r.SoldDays), SalesDays: orZero(r.SalesDays),
			Cost: totalCost(reagents), Profit: r.PerCraft, Profitable: r.Crafts, PerDay: r.PerDay, Reagents: reagents,
			Cooldown: find(cooldowns, r.RecipeID), Skill: find(skills, r.RecipeID), LearnFrom: orNone(learnFrom[r.RecipeID]),
		})
	}
	return out, nil
}

// confidence is how sure the units sold in a day are (docs/design/analyzer.md#sales-a-day).
func confidence(stackable bool) string {
	if stackable {
		return "high"
	}
	return "medium"
}

func orZero(n *int16) int16 {
	if n == nil {
		return 0
	}
	return *n
}

// find returns a recipe's value, or nil if it has none.
func find[T any](byRecipe map[int32]T, recipe int32) *T {
	if v, ok := byRecipe[recipe]; ok {
		return &v
	}
	return nil
}

// orNone returns an empty list for nil, so the site gets [] and not null.
func orNone[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func totalCost(buys []CraftBuy) int64 {
	var total int64
	for _, b := range buys {
		total += b.Cost
	}
	return total
}

// craftBuys returns what to buy for one craft of each recipe, by recipe. Recipes
// with a reagent that can't be bought now are left out.
func (s *Site) craftBuys(ctx context.Context, house int16, recipes []int32) (map[int32][]CraftBuy, error) {
	vendorItems, err := catalog.VendorItemIDs()
	if err != nil {
		return nil, err
	}
	rows, err := s.q.SiteReagents(ctx, db.SiteReagentsParams{VendorItems: vendorItems, RecipeIds: recipes})
	if err != nil {
		return nil, err
	}
	ladders, err := s.ladders(ctx, house, rows)
	if err != nil {
		return nil, err
	}
	out := map[int32][]CraftBuy{}
	soldOut := map[int32]bool{}
	for _, r := range rows {
		units := int64(r.Quantity)
		bought, ok := analysis.Reagent{PerCraft: units, Ladder: ladders[r.ItemID], Vendor: nonZero(r.VendorPrice)}.Buy(units)
		if !ok {
			soldOut[r.RecipeID] = true
		}
		out[r.RecipeID] = append(out[r.RecipeID], CraftBuy{
			ItemBase: ItemBase{ID: r.ItemID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl},
			Units:    units, VendorUnits: bought.VendorUnits, Cost: bought.Cost(),
		})
	}
	for id := range soldOut {
		delete(out, id)
	}
	return out, nil
}

// ladders returns the current price steps of some reagents, by item.
func (s *Site) ladders(ctx context.Context, house int16, reagents []db.SiteReagentsRow) (map[int32][]analysis.Step, error) {
	ids := make([]int32, len(reagents))
	for i, r := range reagents {
		ids[i] = r.ItemID
	}
	slices.Sort(ids)
	prices, err := s.q.PlainPrices(ctx, db.PlainPricesParams{HouseKey: house, ItemIds: slices.Compact(ids)})
	if err != nil {
		return nil, err
	}
	out := make(map[int32][]analysis.Step, len(prices))
	for _, p := range prices {
		out[p.ItemID] = priceSteps(p.LadderPrice, p.LadderUnits)
	}
	return out, nil
}
