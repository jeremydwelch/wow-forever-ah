package store_test

import (
	"errors"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

func TestSources(t *testing.T) {
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }
	exec(`INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen) VALUES ('us', 114, 'Horde', now(), now()), ('us', 111, 'Alliance', now(), now())`)
	exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now())`)
	exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now())`)
	// Vendors sell the thread (2320), 5 for 50, and the Alliance's sell the ale (2686).
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 7, '', 0, '', 1, 0, true, 1, 50, 5, 'n', 'b', now()
		FROM (VALUES (2320, 'Coarse Thread'), (2589, 'Linen Cloth'), (500, 'Bandage'), (2686, 'Thunder Ale')) v (id, name)`)
	exec(`INSERT INTO catalog.recipes VALUES
		(1, 1, '', 'Bandage', 500, 1, 1, 'b', now()),
		(2, 1, '', 'Pile of Bandages', 500, 2, 4, 'b', now()),
		(3, 1, '', 'Reagent sold out', 500, 1, 1, 'b', now()),
		(4, 1, '', 'Bandage from a bandage', 500, 1, 1, 'b', now()),
		(5, 1, '', 'Something else', 501, 1, 1, 'b', now())`)
	exec(`INSERT INTO catalog.recipe_reagents VALUES (1, 2589, 1), (2, 2589, 2), (2, 2320, 1), (3, 999, 1), (4, 500, 1), (5, 2589, 1)`)
	exec(`INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		VALUES (now(), 20, 20, 20, 20, 9, 1, '{20}', '{9}', 2589, 2, 1, '')`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")

	const cloth = `{"id":2589,"name":"Linen Cloth","quality":"COMMON","iconUrl":null,`
	for _, tt := range []struct {
		name string
		item int32
		want string
	}{
		// The pile costs 50 for 3, so less for each than the one for 20.
		{"cheapest per unit first", 500, `{"vendorPrice":null,"recipes":[` +
			`{"recipeId":2,"profession":"Tailoring","makes":3,"varies":true,"cost":50,"reagents":[` +
			`{"id":2320,"name":"Coarse Thread","quality":"COMMON","iconUrl":null,"units":1,"vendorUnits":1,"cost":10},` +
			cloth + `"units":2,"vendorUnits":0,"cost":40}],"cooldown":null,"skill":null,"learnFrom":[],"taughtBy":[]},` +
			`{"recipeId":1,"profession":"Tailoring","makes":1,"varies":false,"cost":20,"reagents":[` +
			cloth + `"units":1,"vendorUnits":0,"cost":20}],"cooldown":null,"skill":null,"learnFrom":[],"taughtBy":[]}],"unpriced":[{"recipeId":3,"profession":"Tailoring","makes":1,"varies":false,"cost":0,"reagents":[` +
			`{"id":999,"name":"Item 999","quality":"COMMON","iconUrl":null,"units":1,"vendorUnits":0,"cost":0,"soldOut":true}],` +
			`"cooldown":null,"skill":null,"learnFrom":[],"taughtBy":[]}],"drops":{"from":[],"more":0},"teaches":[]}`},
		{"sold by vendors", 2320, `{"vendorPrice":10,"recipes":[],"unpriced":[],"drops":{"from":[],"more":0},"teaches":[]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := site.Sources(t.Context(), 114, tt.item)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON(t, got, tt.want)
		})
	}
	for house, sold := range map[int32]bool{111: true, 114: false} {
		if ale, err := site.Sources(t.Context(), house, 2686); err != nil || (ale.VendorPrice != nil) != sold {
			t.Errorf("ale in house %d: got %+v, %v, want a vendor price: %v", house, ale, err, sold)
		}
	}
	// Linen Cloth drops from many mobs: the file keeps the best five, and four chests.
	if cloth, err := site.Sources(t.Context(), 114, 2589); err != nil || len(cloth.Drops.From) != 9 || cloth.Drops.More == 0 {
		t.Errorf("drops of cloth: got %+v, %v, want nine and more", cloth, err)
	}
	for _, id := range [][2]int32{{999, 500}, {114, 999}} {
		if _, err := site.Sources(t.Context(), id[0], id[1]); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("house %d item %d: got %v, want ErrNotFound", id[0], id[1], err)
		}
	}
}

// Recipe 1359 is taught by item 2406, which drops, and 5149 by 7678 and 18160.
func TestSourcesTaughtBy(t *testing.T) {
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }
	exec(`INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen) VALUES ('us', 114, 'Horde', now(), now())`)
	exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now())`)
	exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now())`)
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, 'Item', 'COMMON', 4, '', 0, '', 1, 0, false, 1, 1, 1, 'n', 'b', now() FROM unnest('{600, 2406, 7678}'::integer[]) id`)
	exec(`INSERT INTO catalog.recipes VALUES (1359, 1, '', 'Dropped', 600, 1, 1, 'b', now()), (5149, 1, '', 'Not stored', 600, 1, 1, 'b', now())`)
	exec(`INSERT INTO catalog.recipe_reagents VALUES (1359, 999, 1), (5149, 999, 1)`)
	got, err := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us").Sources(t.Context(), 114, 600)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Unpriced) != 2 {
		t.Fatalf("got %+v, want two recipes with a sold out reagent", got)
	}
	if by := got.Unpriced[0].TaughtBy; len(by) != 1 || by[0].ID != 2406 || len(by[0].Drops.From) == 0 {
		t.Errorf("recipe 1359: got %+v, want item 2406 with its drops", by)
	}
	if by := got.Unpriced[1].TaughtBy; len(by) != 1 || by[0].ID != 7678 {
		t.Errorf("recipe 5149: got %+v, want item 7678 without 18160, which isn't stored", by)
	}
}

// Item 2406 teaches recipe 1359, and 7678 teaches 5149.
func TestSourcesTeaches(t *testing.T) {
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }
	exec(`INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen) VALUES ('us', 114, 'Horde', now(), now())`)
	exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now())`)
	exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now())`)
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, 'Item', 'COMMON', 9, '', 0, '', 1, 0, false, 1, 1, 1, 'n', 'b', now() FROM unnest('{600, 2406, 7678}'::integer[]) id`)
	exec(`INSERT INTO catalog.recipes VALUES (1359, 1, '', 'Robe', 600, 1, 1, 'b', now()), (5149, 1, '', 'Enchant', NULL, NULL, NULL, 'b', now())`)
	exec(`INSERT INTO catalog.recipe_reagents VALUES (1359, 999, 2)`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")
	for item, want := range map[int32]struct {
		name    string
		product int32 // 0 for none
	}{2406: {"Robe", 600}, 7678: {"Enchant", 0}} {
		got, err := site.Sources(t.Context(), 114, item)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Teaches) != 1 || got.Teaches[0].Name != want.name || got.Teaches[0].Profession != "Tailoring" {
			t.Fatalf("item %d: got %+v, want it to teach %s", item, got.Teaches, want.name)
		}
		if p := got.Teaches[0].Product; (p == nil) != (want.product == 0) || p != nil && p.ID != want.product {
			t.Errorf("item %d: got product %+v, want %d", item, p, want.product)
		}
	}
}
