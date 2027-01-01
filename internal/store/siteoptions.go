package store

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// maxOptions is how many options the site gets: leather leads to over 600 things.
const maxOptions = 100

// Options is what to do with an item: sell it, or craft it into something else.
type Options struct {
	Options  []Option        `json:"options"`  // what sells in a day first, then what may not, then losses; most earned first in each
	More     int             `json:"more"`     // options left out because there are too many
	Unpriced int             `json:"unpriced"` // more recipes that use the item, but can't be made or sold now
	Reagents []UsefulReagent `json:"reagents"` // what the recipes need besides the item and vendors don't sell, most used first
	Inside   *Inside         `json:"inside"`   // what opening it gives; null if it doesn't open, or nobody recorded it
}

// UsefulReagent is one the visitor may already have.
type UsefulReagent struct {
	ItemBase
	Uses int `json:"uses"` // how many options need it, if the visitor has none; one with 0 can still open up another
}

// Option is one thing to do with an item. The item counts as free.
type Option struct {
	Each       float64     `json:"each"`       // copper earned per unit of the item, without the deposit; negative is a loss
	Vendor     bool        `json:"vendor"`     // sold to a vendor, not at auction
	SalePrice  int64       `json:"salePrice"`  // per unit of what's sold, before the auction house's cut
	AfterCut   float64     `json:"afterCut"`   // salePrice less that cut; vendors take none
	Asking     bool        `json:"asking"`     // nothing sold, so salePrice is only what sellers ask
	Sells      *int64      `json:"sells"`      // units of what's sold that one seller can expect to sell in a day; 0 if maybe none, null for a vendor or if there are too few days to say
	Confidence string      `json:"confidence"` // in sells: "high" or "medium"
	SoldDays   int         `json:"soldDays"`   // days any sold for salePrice or more
	SalesDays  int         `json:"salesDays"`  // out of this many
	Crafts     []CraftStep `json:"crafts"`     // in order; empty to sell the item itself
}

// CraftStep is one recipe of an option, for one craft.
type CraftStep struct {
	RecipeID   int32             `json:"recipeId"`
	Profession string            `json:"profession"`
	Product    ItemBase          `json:"product"`
	Uses       int64             `json:"uses"`     // units of the item, or of the step before's product
	Makes      int64             `json:"makes"`    // units of the product
	Varies     bool              `json:"varies"`   // makes is an average
	Others     []OtherReagent    `json:"others"`   // reagents besides that item
	Cooldown   *catalog.Cooldown `json:"cooldown"` // null if there's none
	Skill      *catalog.Skill    `json:"skill"`    // null if not known
}

// OtherReagent is a reagent to buy, unless the visitor has it.
type OtherReagent struct {
	CraftBuy
	Have bool `json:"have"` // costs nothing
}

// recipeUse is a recipe with what the site shows about it.
type recipeUse struct {
	analysis.Recipe
	profession string
	varies     bool
}

// optionData is what the options of one item are made from.
type optionData struct {
	recipes   map[int32]recipeUse
	items     map[int32]db.VendorPricesRow
	cooldowns map[int32]catalog.Cooldown
	skills    map[int32]catalog.Skill
}

// Options returns what to do with an item in a house. The reagents in have cost
// nothing, and recipes of the professions in without are left out.
func (s *Site) Options(ctx context.Context, houseID, itemID int32, have, without []int32) (*Options, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	data, err := s.optionData(ctx, house, itemID, without)
	if err != nil {
		return nil, err
	}
	if _, ok := data.items[itemID]; !ok {
		return nil, ErrNotFound
	}
	faction, err := s.q.HouseFaction(ctx, house)
	if err != nil {
		return nil, err
	}
	markets, _, err := itemMarkets(ctx, s.q, house, data.itemIDs(itemID))
	if err != nil {
		return nil, err
	}
	market := analysis.Market{
		Trades: data.trades(markets), Uses: data.uses(), Have: map[int32]bool{}, CutPercent: analysis.CutPercent(faction),
	}
	inside, err := s.inside(ctx, house, market.CutPercent, itemID)
	if err != nil {
		return nil, err
	}
	all := market.Options(itemID)
	found := analysis.Top(all, maxOptions)
	// Ranked as if the visitor had none, so that ticking one doesn't move the others.
	uses := market.ReagentUses(itemID, found)
	if len(have) > 0 {
		for _, id := range have {
			market.Have[id] = true
		}
		all = market.Options(itemID)
		found = analysis.Top(all, maxOptions)
	}
	return &Options{
		Options: data.options(itemID, found), More: len(all) - len(found),
		Unpriced: len(market.Blocked(itemID)), Reagents: data.reagents(itemID, uses), Inside: inside,
	}, nil
}

// optionData reads the recipes an item leads to, and their items.
func (s *Site) optionData(ctx context.Context, house int16, itemID int32, without []int32) (d optionData, err error) {
	if d.cooldowns, err = catalog.Cooldowns(); err != nil {
		return d, err
	}
	if d.skills, err = catalog.RecipeSkills(); err != nil {
		return d, err
	}
	vendorItems, err := s.vendorItems(ctx, house)
	if err != nil {
		return d, err
	}
	rows, err := s.q.RecipesFrom(ctx, db.RecipesFromParams{ItemID: itemID, Without: without})
	if err != nil {
		return d, fmt.Errorf("reading recipes: %w", err)
	}
	d.recipes = recipeUses(rows)
	items, err := s.q.VendorPrices(ctx, db.VendorPricesParams{VendorItems: vendorItems, ItemIds: d.itemIDs(itemID)})
	if err != nil {
		return d, fmt.Errorf("reading items: %w", err)
	}
	d.items = make(map[int32]db.VendorPricesRow, len(items))
	for _, i := range items {
		d.items[i.ID] = i
	}
	return d, nil
}

// recipeUses joins the rows of each recipe, by recipe.
func recipeUses(rows []db.RecipesFromRow) map[int32]recipeUse {
	out := map[int32]recipeUse{}
	for _, r := range rows {
		u, ok := out[r.ID]
		if !ok {
			u = recipeUse{Recipe: analysis.Recipe{ID: r.ID, Product: r.ProductID, Makes: r.Makes}, profession: r.Profession, varies: r.MakesVaries}
		}
		u.Reagents = append(u.Reagents, analysis.Ingredient{Item: r.ReagentID, Units: int64(r.Quantity)})
		out[r.ID] = u
	}
	return out
}

// itemIDs returns an item and all that its recipes use or make, once each.
func (d optionData) itemIDs(itemID int32) []int32 {
	ids := []int32{itemID}
	for _, r := range d.recipes {
		ids = append(ids, r.Product)
		for _, g := range r.Reagents {
			ids = append(ids, g.Item)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// trades joins what the house and the vendors know about each item.
func (d optionData) trades(markets map[int32]ItemMarket) map[int32]analysis.Trade {
	out := make(map[int32]analysis.Trade, len(d.items))
	for id, m := range markets {
		out[id] = analysis.Trade{Product: analysis.Product{Worth: m.Worth, Lowest: m.Low, Buyers: m.Buyers, SalesDays: m.SalesDays}, Ladder: m.Ladder}
	}
	for id, i := range d.items {
		t := out[id]
		t.VendorAsks, t.VendorPays = nonZero(i.VendorPrice), i.VendorPays
		out[id] = t
	}
	return out
}

// uses returns the recipes by reagent, in the same order every time.
func (d optionData) uses() map[int32][]analysis.Recipe {
	out := map[int32][]analysis.Recipe{}
	for _, id := range slices.Sorted(maps.Keys(d.recipes)) {
		r := d.recipes[id].Recipe
		for _, g := range r.Reagents {
			out[g.Item] = append(out[g.Item], r)
		}
	}
	return out
}

// reagents returns what the visitor may already have: the ones in uses, then by
// name every other reagent that vendors don't sell, but not the item itself.
func (d optionData) reagents(itemID int32, uses []analysis.ReagentUse) []UsefulReagent {
	seen := map[int32]bool{itemID: true}
	out := []UsefulReagent{}
	for _, u := range uses {
		seen[u.Item] = true
		out = append(out, UsefulReagent{ItemBase: d.base(u.Item), Uses: u.Uses})
	}
	for _, r := range d.recipes {
		for _, g := range r.Reagents {
			if !seen[g.Item] && d.items[g.Item].VendorPrice == 0 {
				seen[g.Item] = true
				out = append(out, UsefulReagent{ItemBase: d.base(g.Item)})
			}
		}
	}
	slices.SortFunc(out[len(uses):], func(a, b UsefulReagent) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return out
}

// base returns what the site shows of an item, even one the catalog doesn't have.
func (d optionData) base(id int32) ItemBase {
	i, ok := d.items[id]
	if !ok {
		return ItemBase{ID: id, Name: fmt.Sprintf("Item %d", id), Quality: "COMMON"}
	}
	return ItemBase{ID: id, Name: i.Name, Quality: i.Quality, IconURL: i.IconUrl}
}

func (d optionData) options(itemID int32, found []analysis.Option) []Option {
	out := make([]Option, len(found))
	for i, o := range found {
		out[i] = Option{
			Each: roundCents(o.Each), Vendor: o.Vendor, SalePrice: o.SalePrice, AfterCut: o.AfterCut, Asking: o.Asking,
			Confidence: confidence(d.stackable(o.Sells(itemID))), Crafts: d.steps(itemID, o.Crafts),
		}
		if o.Demand != nil {
			out[i].Sells, out[i].SoldDays, out[i].SalesDays = &o.Demand.Units, o.Demand.SoldDays, o.Demand.OutOf
		}
	}
	return out
}

// stackable is also true for an item the catalog doesn't have, as in MarketDays.
func (d optionData) stackable(id int32) bool {
	i, ok := d.items[id]
	return !ok || i.IsStackable
}

// steps describes an option's crafts, the first of which uses the item.
func (d optionData) steps(itemID int32, crafts []analysis.Craft) []CraftStep {
	out := make([]CraftStep, len(crafts))
	for i, c := range crafts {
		r := d.recipes[c.Recipe.ID]
		out[i] = CraftStep{
			RecipeID: r.ID, Profession: r.profession, Product: d.base(r.Product),
			Uses: r.UnitsOf(itemID), Makes: r.Makes, Varies: r.varies, Others: d.others(c.Others),
			Cooldown: find(d.cooldowns, r.ID), Skill: find(d.skills, r.ID),
		}
		itemID = r.Product
	}
	return out
}

func (d optionData) others(bought []analysis.Bought) []OtherReagent {
	out := make([]OtherReagent, len(bought))
	for i, b := range bought {
		out[i] = OtherReagent{
			CraftBuy: CraftBuy{ItemBase: d.base(b.Item), Units: b.Units, VendorUnits: b.VendorUnits, Cost: b.Cost()},
			Have:     b.Have,
		}
	}
	return out
}
