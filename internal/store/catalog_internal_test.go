package store

import (
	"math"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
)

func TestItemParams(t *testing.T) {
	at := time.Unix(100, 0)
	it := catalog.Item{ID: 1, Name: "n", Quality: "q", ClassID: 2, Class: "c", SubclassID: 3, Subclass: "s", ItemLevel: 4,
		RequiredLevel: 5, Stackable: true, SellPrice: 6, PurchasePrice: 7, PurchaseQuantity: 8, Namespace: "ns", Build: "b"}
	p := itemParams(it, at)
	if p.ID != 1 || p.Name != "n" || p.ItemSubclassID != 3 || p.PurchaseQuantity != 8 || !p.IsStackable ||
		p.SourceNamespace != "ns" || p.StaticBuild != "b" || !p.FetchedAt.Equal(at) {
		t.Errorf("got %+v", p)
	}
	if p.IconUrl != nil {
		t.Error("empty icon URL should be NULL")
	}
	it.IconURL = "u"
	if p := itemParams(it, at); p.IconUrl == nil || *p.IconUrl != "u" {
		t.Error("icon URL lost")
	}
}

func TestRecipeParams(t *testing.T) {
	r := catalog.Recipe{ID: 1, SkillTierID: 2, Category: "c", Name: "n", Build: "b"}
	p := recipeParams(r, time.Unix(1, 0))
	if p.CraftedItemID != nil || p.CraftedMin != nil || p.CraftedMax != nil {
		t.Error("no crafted item: columns should be NULL")
	}
	r.Crafted = &catalog.Crafted{ItemID: 9, Min: 1, Max: 3}
	p = recipeParams(r, time.Unix(1, 0))
	if p.CraftedItemID == nil || *p.CraftedItemID != 9 || *p.CraftedMin != 1 || *p.CraftedMax != 3 {
		t.Errorf("crafted = %v %v %v", p.CraftedItemID, p.CraftedMin, p.CraftedMax)
	}
}

func TestClampInt32(t *testing.T) {
	for n, want := range map[int]int32{-5: 0, 0: 0, 7: 7, math.MaxInt32 + 10: math.MaxInt32} {
		if got := clampInt32(n); got != want {
			t.Errorf("clampInt32(%d) = %d, want %d", n, got, want)
		}
	}
}
