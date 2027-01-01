package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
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
