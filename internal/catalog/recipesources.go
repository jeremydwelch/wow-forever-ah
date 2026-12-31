package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed recipe_sources.json
var recipeSourcesFile []byte

// The ways to learn a recipe.
const (
	FromProfession = "profession" // known as soon as the profession is learned
	FromTrainer    = "trainer"
	FromVendor     = "vendor" // a vendor sells the item that teaches it
	FromQuest      = "quest"  // a quest gives that item, or teaches the recipe
	FromDrop       = "drop"   // that item was looted from a mob, a chest or a container
)

// RecipeSource is one way to learn a recipe. Faction, Limited and Cost are only
// set for a vendor.
type RecipeSource struct {
	Kind    string  `json:"kind"`
	Faction string  `json:"faction,omitempty"` // Alliance or Horde, if every vendor seen selling it is on that side
	Limited bool    `json:"limited,omitempty"` // every vendor seen has it in limited stock
	Cost    string  `json:"cost,omitempty"`    // what it costs if not just money, such as "Merchant's Favor"
	Places  []Place `json:"places,omitempty"`  // who or what to go to, by zone and then name
}

// Place is a trainer, a vendor, a quest, or what drops the recipe: a mob, a
// boss, a chest or a container.
type Place struct {
	Name    string `json:"name"`
	Zone    string `json:"zone,omitempty"`    // where it was seen most; a dungeon for what's inside one
	Faction string `json:"faction,omitempty"` // Alliance or Horde, if known and not both
}

// RecipeSources returns where each recipe is learned, by recipe ID, as players
// recorded it (docs/discovery.md). A recipe nobody recorded is left out, so a
// missing recipe means "not known", not "nowhere".
func RecipeSources() (map[int32][]RecipeSource, error) {
	var file struct {
		Places  map[string]Place `json:"places"`
		Recipes map[int32][]struct {
			RecipeSource
			At []string `json:"at"` // keys of Places
		} `json:"recipes"`
	}
	if err := json.Unmarshal(recipeSourcesFile, &file); err != nil {
		return nil, fmt.Errorf("parsing recipe sources: %w", err)
	}
	out := make(map[int32][]RecipeSource, len(file.Recipes))
	for id, list := range file.Recipes {
		for _, s := range list {
			for _, key := range s.At {
				place, ok := file.Places[key]
				if !ok {
					return nil, fmt.Errorf("recipe sources: recipe %d is at %q, which isn't a place", id, key)
				}
				s.Places = append(s.Places, place)
			}
			out[id] = append(out[id], s.RecipeSource)
		}
	}
	return out, nil
}
