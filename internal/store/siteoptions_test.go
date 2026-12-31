package store_test

import (
	"errors"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

func TestOptions(t *testing.T) {
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }
	exec(`INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen) VALUES ('us', 114, 'Blackwater', now(), now())`)
	exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now())`)
	exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now())`)
	// Vendors sell the thread (2320), 5 for 50.
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 7, '', 0, '', 1, 0, true, pays, 50, 5, 'n', 'b', now()
		FROM (VALUES (2320, 'Coarse Thread', 1), (500, 'Cloth', 13), (501, 'Bolt', 0), (502, 'Bag', 0), (503, 'Pearl', 0)) v (id, name, pays)`)
	exec(`UPDATE catalog.items SET is_stackable = false WHERE id = 500`)
	// Vendors don't really buy the bolt: its tooltip has no price.
	exec(`UPDATE catalog.items SET sell_price = 900, preview = '{"name": "Bolt"}' WHERE id = 501`)
	exec(`INSERT INTO catalog.recipes VALUES
		(1, 1, '', 'Bolt', 501, 1, 1, 'b', now()),
		(2, 1, '', 'Bag', 502, 1, 1, 'b', now()),
		(3, 1, '', 'Pearl bag', 502, 2, 4, 'b', now()),
		(4, 1, '', 'Cloth from cloth', 500, 1, 1, 'b', now()),
		(5, 1, '', 'Not from cloth', 502, 1, 1, 'b', now())`)
	// The pearl isn't for sale.
	exec(`INSERT INTO catalog.recipe_reagents VALUES (1, 500, 2), (2, 501, 3), (2, 2320, 3), (3, 500, 1), (3, 503, 1), (4, 500, 1), (5, 504, 1)`)
	exec(`INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		SELECT now(), low, low, low, low, 9, 1, ARRAY[low], '{9}', id, 2, 1, '' FROM (VALUES (500, 10::bigint), (502, 200)) v (id, low)`)
	// The bag is new. The cloth sold for 11 or more on 3 of 14 days.
	exec(`INSERT INTO derived.market_values (sale_median, units_sold, computed_at, item_id, house_key, days_listed, variant_key, sales_days, buyer_prices, buyer_units, buyer_days)
		VALUES (11, 5, now(), 500, 1, 14, '', 14, '{11}', '{0}', '{3}')`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")

	const (
		vendor  = `{"each":13,"vendor":true,"salePrice":13,"afterCut":13,"asking":false,"sells":null,"confidence":"medium","soldDays":0,"salesDays":0,"crafts":[]}`
		auction = `{"each":8.5,"vendor":false,"salePrice":10,"afterCut":8.5,"asking":false,"sells":0,"confidence":"medium","soldDays":3,"salesDays":14,"crafts":[]}`
		// Two cloth make a bolt; three bolts and 30 of thread make a bag for 170 after the cut: 140 for 6 cloth.
		bag = `{"each":23.33,"vendor":false,"salePrice":200,"afterCut":170,"asking":true,"sells":null,"confidence":"high","soldDays":0,"salesDays":0,"crafts":[` +
			`{"recipeId":1,"profession":"Tailoring","product":{"id":501,"name":"Bolt","quality":"COMMON","iconUrl":null},` +
			`"uses":2,"makes":1,"varies":false,"others":[],"cooldown":null,"skill":null},` +
			`{"recipeId":2,"profession":"Tailoring","product":{"id":502,"name":"Bag","quality":"COMMON","iconUrl":null},` +
			`"uses":3,"makes":1,"varies":false,"others":[{"id":2320,"name":"Coarse Thread","quality":"COMMON","iconUrl":null,` +
			`"units":3,"vendorUnits":3,"cost":30,"have":false}],"cooldown":null,"skill":null}]}`
		// Three bags on average, for one cloth and the visitor's pearl.
		pearlBag = `{"each":510,"vendor":false,"salePrice":200,"afterCut":170,"asking":true,"sells":null,"confidence":"high","soldDays":0,"salesDays":0,"crafts":[` +
			`{"recipeId":3,"profession":"Tailoring","product":{"id":502,"name":"Bag","quality":"COMMON","iconUrl":null},` +
			`"uses":1,"makes":3,"varies":true,"others":[{"id":503,"name":"Pearl","quality":"COMMON","iconUrl":null,` +
			`"units":1,"vendorUnits":0,"cost":0,"have":true}],"cooldown":null,"skill":null}]}`
		reagents = `"reagents":[{"id":503,"name":"Pearl","quality":"COMMON","iconUrl":null,"uses":1},{"id":501,"name":"Bolt","quality":"COMMON","iconUrl":null,"uses":0}],"inside":null}`
	)
	for _, tt := range []struct {
		name          string
		have, without []int32
		want          string
	}{
		{"a chain, and a reagent that isn't for sale", nil, nil, `{"options":[` + vendor + `,` + bag + `,` + auction + `],"more":0,"unpriced":1,` + reagents},
		{"without the profession", nil, []int32{1}, `{"options":[` + vendor + `,` + auction + `],"more":0,"unpriced":0,"reagents":[],"inside":null}`},
		{"the visitor has the reagent, which makes a better way to the bag", []int32{503}, nil, `{"options":[` + vendor + `,` + pearlBag + `,` + auction + `],"more":0,"unpriced":0,` + reagents},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := site.Options(t.Context(), 114, 500, tt.have, tt.without)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON(t, got, tt.want)
		})
	}
	for _, id := range [][2]int32{{999, 500}, {114, 999}} {
		if _, err := site.Options(t.Context(), id[0], id[1], nil, nil); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("house %d item %d: got %v, want ErrNotFound", id[0], id[1], err)
		}
	}
}

// A Thick-shelled Clam is in the container file: 309 opened, each with meat
// (5504), 26 with a small pearl (5498) and 7 with one the catalog doesn't have.
func TestOptionsInside(t *testing.T) {
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }
	exec(`INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen) VALUES ('us', 114, 'Horde', now(), now())`)
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 7, '', 0, '', 1, 0, true, pays, 0, 1, 'n', 'b', now()
		FROM (VALUES (5524, 'Clam', 0), (5504, 'Meat', 12), (5498, 'Pearl', 0)) v (id, name, pays)`)
	// Nobody has bought a pearl, so 1000 is only asked: 950 after the cut.
	exec(`INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		VALUES (now(), 1000, 1000, 1000, 1000, 9, 1, '{1000}', '{9}', 5498, 2, 1, '')`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")

	got, err := site.Options(t.Context(), 114, 5524, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A pearl in 26 of 309 adds 79.94 to each clam, and the meat 12.
	wantJSON(t, got.Inside, `{"opened":309,"coins":0,"each":91.94,"items":[`+
		`{"id":5498,"name":"Pearl","quality":"COMMON","iconUrl":null,"seen":26,"units":26,"each":950,"adds":79.94,"vendor":false,"asking":true},`+
		`{"id":5504,"name":"Meat","quality":"COMMON","iconUrl":null,"seen":309,"units":309,"each":12,"adds":12,"vendor":true,"asking":false}],"others":1}`)
}
