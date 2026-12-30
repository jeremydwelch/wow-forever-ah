package catalogsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
)

// Conversions from API documents to catalog types. They are pure, and fail
// only when a number doesn't fit its column.

// errOutOfRange means a document has a number too big for its column: a
// bad document, skipped rather than retried.
var errOutOfRange = errors.New("out of range")

// conv narrows API numbers to column types, keeping the first error.
type conv struct{ err error }

func (c *conv) i16(v int64, field string) int16 {
	if v < math.MinInt16 || v > math.MaxInt16 {
		c.fail(field, v)
		return 0
	}
	return int16(v)
}

func (c *conv) i32(v int64, field string) int32 {
	if v < math.MinInt32 || v > math.MaxInt32 {
		c.fail(field, v)
		return 0
	}
	return int32(v)
}

func (c *conv) fail(field string, v int64) {
	if c.err == nil {
		c.err = fmt.Errorf("%s %d: %w", field, v, errOutOfRange)
	}
}

// toItem converts an item document found in namespace ns, with its icon URL.
func toItem(d *blizzard.ItemDoc, ns, icon string) (catalog.Item, error) {
	var c conv
	it := catalog.Item{
		ID:      c.i32(d.ID, "id"),
		Name:    d.Name,
		Quality: d.Quality.Type,
		ClassID: c.i16(d.ItemClass.ID, "item_class.id"), Class: d.ItemClass.Name,
		SubclassID: c.i16(d.ItemSubclass.ID, "item_subclass.id"), Subclass: d.ItemSubclass.Name,
		ItemLevel:        c.i16(d.Level, "level"),
		RequiredLevel:    c.i16(d.RequiredLevel, "required_level"),
		Stackable:        d.IsStackable,
		SellPrice:        d.SellPrice,
		PurchasePrice:    d.PurchasePrice,
		PurchaseQuantity: c.i32(d.PurchaseQuantity, "purchase_quantity"),
		IconURL:          icon,
		Preview:          preview(d.Preview),
		Namespace:        ns,
		Build:            d.Build(),
	}
	return it, c.err
}

// preview is an item's preview_item, or {} if it has none, so that the item
// doesn't look like one fetched before previews were kept.
func preview(p json.RawMessage) json.RawMessage {
	if len(p) == 0 || string(p) == "null" {
		return json.RawMessage("{}")
	}
	return p
}

// toProfession converts a profession document.
func toProfession(d *blizzard.ProfessionDoc) (catalog.Profession, error) {
	var c conv
	p := catalog.Profession{ID: c.i32(d.ID, "id"), Name: d.Name, Type: d.Type.Type, Build: d.Build()}
	return p, c.err
}

// toSkillTier converts a skill tier document of profession professionID.
func toSkillTier(d *blizzard.SkillTierDoc, professionID int32) (catalog.SkillTier, error) {
	var c conv
	st := catalog.SkillTier{
		ID:           c.i32(d.ID, "id"),
		ProfessionID: professionID,
		Name:         d.Name,
		MinSkill:     c.i16(d.MinimumSkillLevel, "minimum_skill_level"),
		MaxSkill:     c.i16(d.MaximumSkillLevel, "maximum_skill_level"),
		Build:        d.Build(),
	}
	return st, c.err
}

// toRecipe converts a recipe document listed under category in skill tier
// tierID.
func toRecipe(d *blizzard.RecipeDoc, tierID int32, category string) (catalog.Recipe, error) {
	var c conv
	r := catalog.Recipe{
		ID:          c.i32(d.ID, "id"),
		SkillTierID: tierID,
		Category:    category,
		Name:        d.Name,
		Crafted:     crafted(&c, d),
		Reagents:    reagents(&c, d.Reagents),
		Build:       d.Build(),
	}
	return r, c.err
}

// crafted is what a recipe makes, or nil if it makes no item. The quantity
// is a fixed value or a range; with neither given it's 1.
func crafted(c *conv, d *blizzard.RecipeDoc) *catalog.Crafted {
	if d.CraftedItem == nil || d.CraftedItem.ID == 0 {
		return nil
	}
	q := d.CraftedQuantity
	lo, hi := round(q.Minimum), round(q.Maximum)
	if v := round(q.Value); v > 0 {
		lo, hi = v, v
	}
	lo = max(lo, 1)
	hi = max(hi, lo)
	return &catalog.Crafted{ItemID: c.i32(d.CraftedItem.ID, "crafted_item.id"), Min: c.i16(lo, "crafted min"), Max: c.i16(hi, "crafted max")}
}

// round converts an API decimal (1.0) to a whole number, clamped to the
// int64 range so out-of-range values still fail narrowing.
func round(f float64) int64 {
	switch r := math.Round(f); {
	case r >= math.MaxInt64:
		return math.MaxInt64
	case r <= math.MinInt64:
		return math.MinInt64
	default:
		return int64(r)
	}
}

// splitReagents separates the reagents a recipe uses from those listed with a
// quantity of 0 or less, which Blizzard sometimes sends.
func splitReagents(in []blizzard.RecipeReagent) (used, unused []blizzard.RecipeReagent) {
	for _, r := range in {
		if r.Quantity > 0 {
			used = append(used, r)
		} else {
			unused = append(unused, r)
		}
	}
	return used, unused
}

// reagents converts a recipe's reagents, adding up an item listed twice so
// each item appears once.
func reagents(c *conv, in []blizzard.RecipeReagent) []catalog.Reagent {
	var ids []int64 // in first-seen order
	total := map[int64]int64{}
	for _, r := range in {
		if _, ok := total[r.Reagent.ID]; !ok {
			ids = append(ids, r.Reagent.ID)
		}
		total[r.Reagent.ID] += r.Quantity
	}
	var out []catalog.Reagent
	for _, id := range ids {
		out = append(out, catalog.Reagent{ItemID: c.i32(id, "reagent.id"), Quantity: c.i16(total[id], "reagent quantity")})
	}
	return out
}

// isTestProfession reports whether a profession is a developer placeholder
// such as "Test Profession [DNT]" (do not translate), which is never fetched.
func isTestProfession(name string) bool { return strings.Contains(name, "[DNT]") }
