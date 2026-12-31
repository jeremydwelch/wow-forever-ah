package catalog

import "testing"

func TestRecipeSkills(t *testing.T) {
	skills, err := RecipeSkills()
	if err != nil {
		t.Fatal(err)
	}
	for id, s := range skills {
		if s.Level < 1 || s.Level > 300 && !s.Estimated {
			t.Errorf("recipe %d: %+v", id, s)
		}
	}
	for _, tt := range []struct {
		name string
		id   int32
		want Skill
	}{
		{"Transmute: Mithril to Truesilver, from a scroll", 6021, Skill{Level: 225}},
		{"Heavy Silk Bandage, whose book names the skill tier", 4415, Skill{Level: 180}},
		{"Healing Potion, which a trainer teaches at 110", 54193, Skill{Level: 110}},
		{"a recipe an item teaches at 50 and a trainer at 35", 55423, Skill{Level: 35}},
		{"a recipe an item teaches at 140 and a trainer at 150", 55481, Skill{Level: 140}},
		{"a recipe with no known trainer, yellow at 100", 1384, Skill{Level: 80, Estimated: true}},
	} {
		if got := skills[tt.id]; got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
	if got, ok := skills[1]; ok {
		t.Errorf("a recipe that doesn't exist: got %+v", got)
	}
}
