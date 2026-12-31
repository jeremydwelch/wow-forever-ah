package catalog

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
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
			if (s.Kind == FromTrainer || s.Kind == FromVendor) && len(s.Places) == 0 {
				t.Errorf("recipe %d: a %s with no name", id, s.Kind)
			}
			for _, p := range s.Places {
				if p.Name == "" {
					t.Errorf("recipe %d: a %s place with no name", id, s.Kind)
				}
				// EG Link keeps some names in the uploader's language.
				if strings.ContainsFunc(p.Name+p.Zone, func(r rune) bool { return r > unicode.MaxLatin1 }) {
					t.Errorf("recipe %d: %q in %q isn't English", id, p.Name, p.Zone)
				}
			}
		}
	}
	centaur := []Place{{Name: "Gorhak", Zone: "Desolace"}, {Name: "Molkar", Zone: "Desolace"}}
	for _, tt := range []struct {
		name string
		id   int32
		want []RecipeSource
	}{
		{"it comes with the profession", 1353, []RecipeSource{{Kind: FromProfession}}},
		{"a vendor and a quest", 6591, []RecipeSource{
			{Kind: FromVendor, Cost: "Carved Centaur Totem", Places: centaur},
			{Kind: FromQuest, Places: []Place{{Name: "I Need a Tailor", Zone: "Desolace"}}},
		}},
		{"a recipe that doesn't exist", 1, nil},
	} {
		if got := sources[tt.id]; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
	trainers := sources[54193][0]
	if trainers.Kind != FromTrainer || len(trainers.Places) != 13 || trainers.Places[0].Zone > trainers.Places[12].Zone {
		t.Errorf("a trainer recipe: got %+v, want its 13 trainers by zone", trainers)
	}
}
