package catalogsync

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/narrow"
)

func TestToItem(t *testing.T) {
	got, err := toItem(itemDoc(10285, "Shadow Silk"), forever, "https://icon")
	if err != nil {
		t.Fatal(err)
	}
	want := catalog.Item{ID: 10285, Name: "Shadow Silk", Quality: "COMMON", ClassID: 7, Class: "Trade Goods",
		SubclassID: 5, Subclass: "Cloth", ItemLevel: 40, Stackable: true, SellPrice: 1000, PurchasePrice: 4000,
		PurchaseQuantity: 1, IconURL: "https://icon", Preview: json.RawMessage(`{}`), Namespace: forever, Build: build1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestPreview(t *testing.T) {
	for in, want := range map[string]string{"": "{}", "null": "{}", `{"name":"x"}`: `{"name":"x"}`} {
		if got := string(preview(json.RawMessage(in))); got != want {
			t.Errorf("preview(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToItemOutOfRange(t *testing.T) {
	d := itemDoc(1, "x")
	d.Level = math.MaxInt16 + 1
	d.PurchaseQuantity = math.MaxInt32 + 1
	_, err := toItem(d, forever, "")
	if !errors.Is(err, narrow.ErrOutOfRange) {
		t.Fatalf("err = %v, want out of range", err)
	}
	if err.Error() != "level 32768: out of range" {
		t.Errorf("err = %q, want the first bad field", err)
	}
}

func TestToProfessionAndSkillTier(t *testing.T) {
	api := firstAid()
	p, err := toProfession(api.professions[129])
	if err != nil || p != (catalog.Profession{ID: 129, Name: "First Aid", Type: "SECONDARY", Build: build1}) {
		t.Errorf("profession = %+v, %v", p, err)
	}
	st, err := toSkillTier(api.tiers[2942], 129)
	if err != nil || st != (catalog.SkillTier{ID: 2942, ProfessionID: 129, Name: "First Aid", MinSkill: 1, MaxSkill: 75, Build: build1}) {
		t.Errorf("skill tier = %+v, %v", st, err)
	}
	if _, err := toSkillTier(&blizzard.SkillTierDoc{MaximumSkillLevel: 1 << 20}, 1); !errors.Is(err, narrow.ErrOutOfRange) {
		t.Errorf("err = %v, want out of range", err)
	}
}

func TestToRecipe(t *testing.T) {
	got, err := toRecipe(firstAid().recipes[1838], 2942, "Bandages")
	if err != nil {
		t.Fatal(err)
	}
	want := catalog.Recipe{ID: 1838, SkillTierID: 2942, Category: "Bandages", Name: "Linen Bandage",
		Crafted: &catalog.Crafted{ItemID: 1251, Min: 1, Max: 1}, Reagents: []catalog.Reagent{{ItemID: 2589, Quantity: 1}},
		Build: build1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestCrafted(t *testing.T) {
	item := &blizzard.Ref{ID: 7}
	tests := []struct {
		name string
		d    blizzard.RecipeDoc
		want *catalog.Crafted
	}{
		{"enchant", blizzard.RecipeDoc{}, nil},
		{"item ID 0", blizzard.RecipeDoc{CraftedItem: &blizzard.Ref{}}, nil},
		{"fixed", blizzard.RecipeDoc{CraftedItem: item, CraftedQuantity: blizzard.CraftedQuantity{Value: 5.0}}, &catalog.Crafted{ItemID: 7, Min: 5, Max: 5}},
		{"range", blizzard.RecipeDoc{CraftedItem: item, CraftedQuantity: blizzard.CraftedQuantity{Minimum: 2, Maximum: 4}}, &catalog.Crafted{ItemID: 7, Min: 2, Max: 4}},
		{"no quantity", blizzard.RecipeDoc{CraftedItem: item}, &catalog.Crafted{ItemID: 7, Min: 1, Max: 1}},
		{"max below min", blizzard.RecipeDoc{CraftedItem: item, CraftedQuantity: blizzard.CraftedQuantity{Minimum: 3}}, &catalog.Crafted{ItemID: 7, Min: 3, Max: 3}},
	}
	for _, tt := range tests {
		var c conv
		if got := crafted(&c, &tt.d); !reflect.DeepEqual(got, tt.want) || c.err != nil {
			t.Errorf("%s: got %+v, %v; want %+v", tt.name, got, c.err, tt.want)
		}
	}
}

func TestCraftedOutOfRange(t *testing.T) {
	for _, v := range []float64{1e30, 40000} {
		var c conv
		crafted(&c, &blizzard.RecipeDoc{CraftedItem: &blizzard.Ref{ID: 7}, CraftedQuantity: blizzard.CraftedQuantity{Value: v}})
		if !errors.Is(c.err, narrow.ErrOutOfRange) {
			t.Errorf("value %v: err = %v, want out of range", v, c.err)
		}
	}
}

func TestReagentsMergesRepeats(t *testing.T) {
	in := []blizzard.RecipeReagent{
		{Reagent: blizzard.Ref{ID: 2996}, Quantity: 1},
		{Reagent: blizzard.Ref{ID: 2320}, Quantity: 1},
		{Reagent: blizzard.Ref{ID: 2996}, Quantity: 2},
	}
	var c conv
	got := reagents(&c, in)
	want := []catalog.Reagent{{ItemID: 2996, Quantity: 3}, {ItemID: 2320, Quantity: 1}}
	if !reflect.DeepEqual(got, want) || c.err != nil {
		t.Errorf("got %+v, %v; want %+v", got, c.err, want)
	}
	reagents(&c, []blizzard.RecipeReagent{{Reagent: blizzard.Ref{ID: 1}, Quantity: math.MaxInt16}, {Reagent: blizzard.Ref{ID: 1}, Quantity: 1}})
	if !errors.Is(c.err, narrow.ErrOutOfRange) {
		t.Errorf("sum past int16: err = %v", c.err)
	}
}

func TestIsTestProfession(t *testing.T) {
	if !isTestProfession("Test Profession [DNT]") || isTestProfession("First Aid") {
		t.Error("wrong")
	}
}
