package blizzard

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestBuildFromNamespace(t *testing.T) {
	for ns, want := range map[string]string{
		"static-1.60.1_70399-forever-us":   "1.60.1_70399",
		"static-1.15.9_68185-classic1x-us": "1.15.9_68185",
		"static-forever-us":                "",
		"static":                           "",
		"":                                 "",
	} {
		if got := BuildFromNamespace(ns); got != want {
			t.Errorf("BuildFromNamespace(%q) = %q, want %q", ns, got, want)
		}
	}
}

func TestBuildFromHref(t *testing.T) {
	for href, want := range map[string]string{
		"https://us.api.blizzard.com/data/wow/item/1?namespace=static-1.60.1_70399-forever-us": "1.60.1_70399",
		"https://us.api.blizzard.com/data/wow/item/1":                                          "",
		"%zz": "",
	} {
		if got := BuildFromHref(href); got != want {
			t.Errorf("BuildFromHref(%q) = %q, want %q", href, got, want)
		}
	}
}

// staticAPI serves the static fixtures at their real paths.
func staticAPI(t *testing.T) *Client {
	t.Helper()
	files := map[string]string{
		"/data/wow/item/10285":                     "static_item.json",
		"/data/wow/media/item/10285":               "static_media_item.json",
		"/data/wow/profession/index":               "static_profession_index.json",
		"/data/wow/profession/129":                 "static_profession.json",
		"/data/wow/profession/129/skill-tier/2942": "static_skill_tier.json",
		"/data/wow/recipe/1838":                    "static_recipe.json",
	}
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		name, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if ns := r.URL.Query().Get("namespace"); ns != "static-forever-us" {
			t.Errorf("%s: namespace %q", r.URL.Path, ns)
		}
		_, _ = w.Write(fixture(t, name))
	})
	return f.client(t, "secret")
}

func TestItem(t *testing.T) {
	c := staticAPI(t)
	got, err := c.Item(context.Background(), c.StaticNamespace(), 10285)
	if err != nil {
		t.Fatal(err)
	}
	want := ItemDoc{
		ID: 10285, Name: "Shadow Silk", Quality: TypeName{"COMMON", "Common"},
		ItemClass: Ref{7, "Trade Goods"}, ItemSubclass: Ref{5, "Cloth"}, Level: 40, IsStackable: true,
		SellPrice: 1000, PurchasePrice: 4000, PurchaseQuantity: 1, Media: &Ref{ID: 10285},
	}
	if !strings.Contains(string(got.Preview), `"crafting_reagent"`) {
		t.Errorf("preview = %s", got.Preview)
	}
	want.Doc, want.Preview = got.Doc, got.Preview
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("got  %+v\nwant %+v", *got, want)
	}
	if b := got.Build(); b != "1.60.1_70399" {
		t.Errorf("build = %q", b)
	}
}

func TestItemIcon(t *testing.T) {
	c := staticAPI(t)
	got, err := c.ItemIcon(context.Background(), c.StaticNamespace(), 10285)
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://render.worldofwarcraft.com/forever-us/icons/56/136113.jpg"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestItemNotFound(t *testing.T) {
	c := staticAPI(t)
	d, err := c.Item(context.Background(), c.StaticNamespace(), 1)
	if !IsNotFound(err) || d != nil {
		t.Errorf("got %v, %v; want nil and a 404", d, err)
	}
	if IsNotFound(errors.New("x")) || IsNotFound(&StatusError{Status: 500}) {
		t.Error("IsNotFound true for other errors")
	}
}

func TestProfessionWalk(t *testing.T) {
	c := staticAPI(t)
	ctx := context.Background()

	idx, err := c.Professions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Ref{{129, "First Aid"}, {2933, "Test Profession [DNT]"}}; !reflect.DeepEqual(idx.Professions, want) {
		t.Errorf("professions = %+v", idx.Professions)
	}
	if idx.Build() != "1.60.1_70399" {
		t.Errorf("index build = %q", idx.Build())
	}

	p, err := c.Profession(ctx, 129)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "First Aid" || p.Type.Type != "SECONDARY" || !reflect.DeepEqual(p.SkillTiers, []Ref{{2942, "First Aid"}}) {
		t.Errorf("profession = %+v", p)
	}

	st, err := c.SkillTier(ctx, 129, 2942)
	if err != nil {
		t.Fatal(err)
	}
	if st.MinimumSkillLevel != 1 || st.MaximumSkillLevel != 75 || len(st.Categories) != 2 ||
		st.Categories[0].Name != "Bandages" || st.Categories[0].Recipes[0] != (Ref{1838, "Linen Bandage"}) {
		t.Errorf("skill tier = %+v", st)
	}

	r, err := c.Recipe(ctx, 1838)
	if err != nil {
		t.Fatal(err)
	}
	want := []RecipeReagent{{Reagent: Ref{2589, "Linen Cloth"}, Quantity: 1}}
	if r.Name != "Linen Bandage" || *r.CraftedItem != (Ref{1251, "Linen Bandage"}) ||
		r.CraftedQuantity.Value != 1 || !reflect.DeepEqual(r.Reagents, want) {
		t.Errorf("recipe = %+v", r)
	}
}

func TestStaticClassicNamespace(t *testing.T) {
	if ns := staticAPI(t).StaticClassicNamespace(); ns != "static-classic1x-us" {
		t.Errorf("got %q", ns)
	}
}
