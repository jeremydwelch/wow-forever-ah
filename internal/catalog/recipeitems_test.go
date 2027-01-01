package catalog

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRecipeItems(t *testing.T) {
	items, err := RecipeItems()
	if err != nil {
		t.Fatal(err)
	}
	for id, list := range items {
		if len(list) == 0 {
			t.Errorf("recipe %d has no items: leave it out instead", id)
		}
	}
	for _, tt := range []struct {
		name string
		id   int32
		want []int32
	}{
		{"Thistle Tea, from either of two", 5149, []int32{7678, 18160}},
		{"Guardian Cloak, without the leftover", 4164, []int32{5974}},
		{"Healing Potion, from a trainer", 54193, nil},
	} {
		if got := items[tt.id]; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}

	// Both come from the item that teaches the recipe, so they have the same
	// recipes. Recipe 1382's only item is a leftover.
	var skills struct {
		Learn map[int32]int32 `json:"learn"`
	}
	if err := json.Unmarshal(recipeSkillsFile, &skills); err != nil {
		t.Fatal(err)
	}
	for id := range skills.Learn {
		if _, ok := items[id]; !ok && id != 1382 {
			t.Errorf("recipe %d has the skill an item asks, but no item", id)
		}
	}
}
