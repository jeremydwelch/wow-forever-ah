package catalog

import "encoding/json"

// Item is one item's static data, as stored in catalog.items.
type Item struct {
	ID               int32
	Name             string
	Quality          string // COMMON, UNCOMMON, RARE, ...
	ClassID          int16
	Class            string
	SubclassID       int16
	Subclass         string
	ItemLevel        int16
	RequiredLevel    int16
	Stackable        bool
	SellPrice        int64 // copper
	PurchasePrice    int64 // copper, for PurchaseQuantity items
	PurchaseQuantity int32
	IconURL          string          // "" until the media lookup succeeds
	Preview          json.RawMessage // the API's preview_item (tooltip contents); {} if it sent none
	Namespace        string          // which static namespace answered
	Build            string
}

// UnitPurchasePrice is the vendor price of one item, rounded down
// (purchase_price is for purchase_quantity items: vials come in 5s).
func (it Item) UnitPurchasePrice() int64 {
	if it.PurchaseQuantity <= 0 {
		return it.PurchasePrice
	}
	return it.PurchasePrice / int64(it.PurchaseQuantity)
}

// Profession is a profession, e.g. First Aid.
type Profession struct {
	ID    int32
	Name  string
	Type  string // PRIMARY, SECONDARY
	Build string
}

// SkillTier is one tier of a profession; Classic professions have one each.
type SkillTier struct {
	ID           int32
	ProfessionID int32
	Name         string
	MinSkill     int16
	MaxSkill     int16
	Build        string
}

// Recipe is one recipe with its reagents.
type Recipe struct {
	ID          int32
	SkillTierID int32
	Category    string // e.g. "Bandages"
	Name        string
	Crafted     *Crafted // nil when the recipe makes no item (enchants)
	Reagents    []Reagent
	Build       string
}

// Crafted is what a recipe makes: Min to Max of one item (usually Min = Max).
type Crafted struct {
	ItemID int32
	Min    int16
	Max    int16
}

// Reagent is one ingredient of a recipe.
type Reagent struct {
	ItemID   int32
	Quantity int16
}
