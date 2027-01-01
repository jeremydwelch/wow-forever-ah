package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed recipe_items.json
var recipeItemsFile []byte

// RecipeItems returns the items that teach each recipe, such as a pattern or a
// scroll, by recipe ID. A recipe that no item teaches is left out.
func RecipeItems() (map[int32][]int32, error) {
	var file struct {
		Items map[int32][]int32 `json:"items"`
	}
	if err := json.Unmarshal(recipeItemsFile, &file); err != nil {
		return nil, fmt.Errorf("parsing recipe items: %w", err)
	}
	return file.Items, nil
}

// RecipesTaughtBy returns the recipes an item teaches, by ID. Nearly always one or none.
func RecipesTaughtBy(itemID int32) ([]int32, error) {
	items, err := RecipeItems()
	if err != nil {
		return nil, err
	}
	var recipes []int32
	for recipe, teaching := range items {
		if slices.Contains(teaching, itemID) {
			recipes = append(recipes, recipe)
		}
	}
	slices.Sort(recipes)
	return recipes, nil
}
