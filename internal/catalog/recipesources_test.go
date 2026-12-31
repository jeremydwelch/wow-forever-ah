package catalog

import (
	"reflect"
	"testing"
)

func TestRecipeSources(t *testing.T) {
	sources, err := RecipeSources()
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{FromProfession: true, FromTrainer: true, FromVendor: true, FromQuest: true, FromDrop: true}
	for id, list := range sources {
		if len(list) == 0 {
			t.Errorf("recipe %d has an empty list: leave it out instead", id)
		}
		for _, s := range list {
			if !kinds[s.Kind] {
				t.Errorf("recipe %d: unknown kind %q", id, s.Kind)
			}
			if s.Kind != FromVendor && (s.Faction != "" || s.Limited || s.Cost != "") {
				t.Errorf("recipe %d: vendor details on a %s", id, s.Kind)
			}
		}
	}
	for _, tt := range []struct {
		name string
		id   int32
		want []RecipeSource
	}{
		{"Handstitched Leather Boots", 1353, []RecipeSource{{Kind: FromProfession}}},
		{"Healing Potion", 54193, []RecipeSource{{Kind: FromTrainer}}},
		{"Stormcloth Gloves", 6591, []RecipeSource{{Kind: FromVendor, Cost: "Carved Centaur Totem"}, {Kind: FromQuest}}},
		{"a recipe that doesn't exist", 1, nil},
	} {
		if got := sources[tt.id]; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
