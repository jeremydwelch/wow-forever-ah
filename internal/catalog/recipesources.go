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

// RecipeSource is one way to learn a recipe. The last three fields are only
// set for a vendor.
type RecipeSource struct {
	Kind    string `json:"kind"`
	Faction string `json:"faction,omitempty"` // Alliance or Horde, if every vendor seen selling it is on that side
	Limited bool   `json:"limited,omitempty"` // every vendor seen has it in limited stock
	Cost    string `json:"cost,omitempty"`    // what it costs if not just money, such as "Merchant's Favor"
}

// RecipeSources returns where each recipe is learned, by recipe ID, as players
// recorded it (docs/discovery.md). A recipe nobody recorded is left out, so a
// missing recipe means "not known", not "nowhere".
func RecipeSources() (map[int32][]RecipeSource, error) {
	var file struct {
		Recipes map[int32][]RecipeSource `json:"recipes"`
	}
	if err := json.Unmarshal(recipeSourcesFile, &file); err != nil {
		return nil, fmt.Errorf("parsing recipe sources: %w", err)
	}
	return file.Recipes, nil
}
