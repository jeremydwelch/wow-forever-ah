package store_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

// newSite returns the site's data over a small market in house 114: cloth (a
// commodity), bracers (gear with two variants) and a sword listed only three
// days ago. Days run from three days ago to yesterday, without the day before
// yesterday. It also returns the dates three days ago and yesterday.
func newSite(t *testing.T) (site *store.Site, first, last string) {
	t.Helper()
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }

	day := func(ago int) string { return time.Now().UTC().AddDate(0, 0, -ago).Format(time.DateOnly) }
	first, last = day(3), day(1)
	names(t, pool, ensureDerived, first, 4)

	exec(`INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen)
		VALUES ('us', 114, 'Horde', now(), now()), ('us', 113, 'Horde', now(), now()), ('us', 115, 'Horde', now(), now())`)
	exec(`INSERT INTO raw.snapshots (house_key, kind, fetched_via_ruleset, fetched_at, row_count, payload_sha256, status)
		VALUES (1, 'r', 2, now(), 1, '', 'ok'), (2, 'r', 2, now(), 1, '', 'ok'), (3, 'r', 2, now(), 0, '', 'empty')`)
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 1, 'Thing', 1, '', 5, 0, true, 1, 1, 1, '', '', now()
		FROM (VALUES (10, 'Linen Cloth'), (11, 'Bracers of 100% Cloth'), (12, 'Old Sword'), (13, 'Cloth never seen here')) v (id, name)`)
	// The sword is made into the bracers, and so is the cloth, which isn't gear.
	exec(`UPDATE catalog.items SET item_class_id = 2, sell_price = 25 WHERE id = 12`)
	exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now())`)
	exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now())`)
	exec(`INSERT INTO catalog.recipes VALUES (1, 1, '', 'Bracers', 11, 1, 1, 'b', now()), (2, 1, '', 'Bracers again', 11, 1, 1, 'b', now())`)
	exec(`INSERT INTO catalog.recipe_reagents VALUES (1, 12, 1), (1, 10, 1), (2, 12, 2)`)
	exec(`INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		VALUES ('2027-01-05 10:00Z', 50, 50, 50, 60, 30, 20, '{50,60}', '{20,10}', 10, 9, 1, ''),
		       ('2027-01-05 10:00Z', 900, 900, 900, 900, 1, 1, '{900}', '{1}', 11, 1, 1, '7'),
		       ('2027-01-05 10:00Z', NULL, NULL, NULL, NULL, 1, 0, '{}', '{}', 11, 1, 1, '8')`)
	exec(`INSERT INTO derived.house_days VALUES (1, $1, 24, 24, 2, now()), (1, $2, 24, 0, 2, now())`, first, last) // no commodities on the last day
	exec(`INSERT INTO derived.item_days (day, low, low_min, low_max, p10, p25, median, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key)
		SELECT day::date, low, low, low, low, low, low, 5, 0, 0, item, 1, 1, 24, variant
		FROM (VALUES ($1, 40, 10, ''), ($2, 45, 10, ''), ($1, 800, 11, '7'), ($1, 700, 11, '8'), ($1, 300, 12, '')) v (day, low, item, variant)`, first, last)
	exec(`UPDATE derived.item_days SET sold_units = 20, sold_sure_units = 0, unsold_units = 0, unsold_value = 0, unknown_units = 5,
			sold_prices = '{45}', sold_at_price = '{20}', units_new = 30 WHERE item_id IN (10, 11)`)
	exec(`INSERT INTO derived.market_values (sale_median, units_sold, computed_at, item_id, house_key, days_listed, variant_key)
		VALUES (45, 120, now(), 10, 1, 2, ''), (NULL, 0, now(), 11, 1, 1, '7'), (NULL, NULL, now(), 11, 1, 1, '8'),
		       (250, 3, now(), 12, 1, 1, ''), (999, 9, now(), 10, 2, 1, '')`)
	exec(`INSERT INTO derived.house_hours VALUES (1, $1::date + interval '10 hours', 1, 1), (1, $1::date + interval '11 hours', 2, 1)`, first)
	exec(`INSERT INTO derived.item_hours (observed_at, low, p10, p25, median, units, units_near_low, units_new, item_id, listings, house_key)
		VALUES ($1::date + interval '10 hours', 40, 40, 40, 40, 5, 5, 0, 10, 1, 1)`, first)
	return store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us"), first, last
}

func wantJSON(t *testing.T, got any, want string) {
	t.Helper()
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
}

func TestSite(t *testing.T) {
	site, first, last := newSite(t)

	t.Run("houses leaves out empty ones", func(t *testing.T) {
		got, err := site.Houses(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		wantJSON(t, got, `[{"id":113,"faction":"Horde","rulesetId":null},{"id":114,"faction":"Horde","rulesetId":2}]`)
	})

	t.Run("status leaves out houses with nothing listed", func(t *testing.T) {
		got, err := site.Status(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for i := range got {
			got[i].UpdatedAt = got[i].UpdatedAt.UTC()
		}
		wantJSON(t, got, `[{"id":114,"updatedAt":"2027-01-05T10:00:00Z"}]`)
	})

	for _, tt := range []struct{ name, text, want string }{
		{"most listed first, variants together, a gap for the day without data", "CLOTH",
			`[{"id":10,"name":"Linen Cloth","quality":"COMMON","iconUrl":null,"low":50,"units":30,"trend":[40,null,45]},` +
				`{"id":11,"name":"Bracers of 100% Cloth","quality":"COMMON","iconUrl":null,"low":900,"units":2,"trend":[700,null,null]}]`},
		{"not listed now", "sword", `[{"id":12,"name":"Old Sword","quality":"COMMON","iconUrl":null,"low":null,"units":0,"trend":[300,null,null]}]`},
		{"a percent sign is just a character", "%x", `[]`},
	} {
		t.Run("search: "+tt.name, func(t *testing.T) {
			got, err := site.Search(t.Context(), 114, tt.text)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON(t, got, tt.want)
		})
	}

	for _, tt := range []struct {
		name string
		item int32
		want string
	}{
		{"commodity by hour, 0 units in an hour without listings", 10,
			`{"id":10,"name":"Linen Cloth","quality":"COMMON","iconUrl":null,"itemClass":"Thing","itemLevel":5,"requiredLevel":0,"vendorPays":1,"usedIn":[],` +
				`"updatedAt":"2027-01-05T10:00:00Z","historyStep":"hour","variants":[{"key":"","low":50,"median":60,"worth":{"price":45,"sold":120},"sales":{"days":1,"sold":20,"unknown":5,"added":30},"units":30,"listings":9,` +
				`"ladder":[{"price":50,"units":20},{"price":60,"units":10}],` +
				`"history":[{"at":"` + first + `T10:00:00Z","low":40,"units":5},{"at":"` + first + `T11:00:00Z","low":null,"units":0}]}]}`},
		{"gear by day, no price last", 11,
			`{"id":11,"name":"Bracers of 100% Cloth","quality":"COMMON","iconUrl":null,"itemClass":"Thing","itemLevel":5,"requiredLevel":0,"vendorPays":1,"usedIn":[],` +
				`"updatedAt":"2027-01-05T10:00:00Z","historyStep":"day","variants":[` +
				`{"key":"7","low":900,"median":900,"worth":{"price":null,"sold":0},"sales":{"days":2,"sold":20,"unknown":5,"added":30},"units":1,"listings":1,"ladder":[{"price":900,"units":1}],` +
				`"history":[{"at":"` + first + `","low":800,"units":5},{"at":"` + last + `","low":null,"units":0}]},` +
				`{"key":"8","low":null,"median":null,"worth":null,"sales":{"days":2,"sold":20,"unknown":5,"added":30},"units":1,"listings":1,"ladder":[],` +
				`"history":[{"at":"` + first + `","low":700,"units":5},{"at":"` + last + `","low":null,"units":0}]}]}`},
		{"not listed now", 12,
			`{"id":12,"name":"Old Sword","quality":"COMMON","iconUrl":null,"itemClass":"Thing","itemLevel":5,"requiredLevel":0,"vendorPays":25,"usedIn":[{"id":11,"name":"Bracers of 100% Cloth","quality":"COMMON","iconUrl":null}],` +
				`"updatedAt":"` + first + `T11:00:00Z","historyStep":"day","variants":[{"key":"","low":null,"median":null,"worth":{"price":250,"sold":3},"sales":{"days":2,"sold":0,"unknown":0,"added":0},"units":0,"listings":0,"ladder":[],` +
				`"history":[{"at":"` + first + `","low":300,"units":5},{"at":"` + last + `","low":null,"units":0}]}]}`},
	} {
		t.Run("item: "+tt.name, func(t *testing.T) {
			got, err := site.Item(t.Context(), 114, tt.item)
			if err != nil {
				t.Fatal(err)
			}
			got.UpdatedAt = got.UpdatedAt.UTC()
			wantJSON(t, got, tt.want)
		})
	}

	for _, id := range [][2]int32{{999, 10}, {114, 999}} {
		if _, err := site.Item(t.Context(), id[0], id[1]); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("house %d item %d: got %v, want ErrNotFound", id[0], id[1], err)
		}
	}
}

func TestTooltip(t *testing.T) {
	pool := storetest.New(t)
	mustExec(t, pool, `INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at, preview)
		SELECT id, name, 'COMMON', 1, 'Thing', 1, '', 5, 0, true, 1, 1, 1, '', '', now(), preview::jsonb
		FROM (VALUES (10, 'Cloth', NULL), (11, 'Cloak', '{"armor":{"display":{"display_string":"49 Armor"}}}')) v (id, name, preview)`)
	mustExec(t, pool, `INSERT INTO derived.item_now (observed_at, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		VALUES (now(), 1, 0, '{}', '{}', 10, 1, 1, ''), (now(), 1, 0, '{}', '{}', 11, 1, 1, '7')`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")
	for id, want := range map[int32]string{
		10: `{"lines":[],"bonusStats":false}`, // not fetched since previews were added
		11: `{"lines":[{"text":"49 Armor"}],"bonusStats":true}`,
	} {
		got, err := site.Tooltip(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		wantJSON(t, got, want)
	}
	if _, err := site.Tooltip(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown item: got %v, want ErrNotFound", err)
	}
}

func TestVendorDeals(t *testing.T) {
	pool := storetest.New(t)
	mustExec(t, pool, `INSERT INTO raw.houses (region, house_id, first_seen, last_seen) VALUES ('us', 114, now(), now()), ('us', 113, now(), now())`)
	mustExec(t, pool, `INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 1, 'Thing', 1, '', 5, 0, true, sell, 1, 1, '', '', now()
		FROM (VALUES (10, 'Cloth', 100), (11, 'Cloak', 500), (12, 'Too close', 100), (13, 'Unsellable', 0),
		             (14, 'No price in its tooltip', 100), (15, 'Less in its tooltip', 100)) v (id, name, sell)`)
	mustExec(t, pool, `UPDATE catalog.items SET preview = CASE id WHEN 14 THEN '{"name": "x"}' ELSE '{"sell_price": {"value": 50}}' END::jsonb WHERE id IN (14, 15)`)
	mustExec(t, pool, `INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		SELECT '2027-01-05 10:00Z', prices[1], prices[1], prices[1], prices[1], 9, 0, prices, units, item, 1, house, variant
		FROM (VALUES (10, 1, '', '{90,95,96}'::bigint[], '{2,3,50}'::bigint[]), -- 96 is only 4 under
		             (11, 1, '7', '{400}', '{1}'),
		             (11, 1, '8', '{}', '{}'),
		             (12, 1, '', '{96}', '{9}'),
		             (13, 1, '', '{1}', '{9}'),
		             (14, 1, '', '{1}', '{9}'),
		             (15, 1, '', '{60}', '{9}'),
		             (10, 2, '', '{1}', '{9}')) v (item, house, variant, prices, units)`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")
	got, err := site.VendorDeals(t.Context(), 114)
	if err != nil {
		t.Fatal(err)
	}
	*got.UpdatedAt = got.UpdatedAt.UTC()
	wantJSON(t, got, `{"updatedAt":"2027-01-05T10:00:00Z","deals":[`+
		`{"id":11,"name":"Cloak","quality":"COMMON","iconUrl":null,"variant":"7","vendorPrice":500,"low":400,"units":1,"cost":400,"profit":100},`+
		`{"id":10,"name":"Cloth","quality":"COMMON","iconUrl":null,"variant":"","vendorPrice":100,"low":90,"units":5,"cost":465,"profit":35}]}`)
}

func TestCrafts(t *testing.T) {
	pool := storetest.New(t)
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }
	exec(`INSERT INTO raw.houses (region, house_id, first_seen, last_seen) VALUES ('us', 114, now(), now())`)
	exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now()), (2, 'Skinning', 'PRIMARY', 'b', now()), (3, 'Alchemy', 'PRIMARY', 'b', now())`)
	exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now()), (3, 3, 'Alchemy', 1, 300, 'b', now())`)
	// Vendors sell the thread (2320), at 10 each. The bomb isn't in the catalog yet.
	exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 7, '', 0, '', 1, 0, true, 1, 50, 5, 'n', 'b', now()
		FROM (VALUES (2320, 'Coarse Thread'), (2589, 'Linen Cloth'), (500, 'Bandage')) v (id, name)`)
	// The bomb has the ID of a recipe with a cooldown and a skill, Transmute: Arcanite.
	exec(`INSERT INTO catalog.recipes VALUES
		(1, 1, '', 'Bandage', 500, 1, 1, 'b', now()),
		(9840, 1, '', 'Bomb', 501, 1, 4, 'b', now()),
		(3, 1, '', 'No profit saved', 502, 1, 1, 'b', now()),
		(4, 1, '', 'Just sold out', 503, 1, 1, 'b', now()),
		(5, 1, '', 'Enchant', NULL, NULL, NULL, 'b', now()),
		(6, 3, '', 'Potion', 504, 1, 1, 'b', now()),
		(7, 1, '', 'Rare robe', 505, 1, 1, 'b', now()), (8, 1, '', 'Rarer robe', 506, 1, 1, 'b', now())`)
	exec(`INSERT INTO catalog.recipe_reagents VALUES (1, 2320, 3), (1, 2589, 2), (9840, 2589, 1), (3, 2589, 1), (4, 2320, 1), (4, 999, 1), (6, 2589, 1), (7, 2589, 1), (8, 2589, 1)`)
	exec(`INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		VALUES (now(), 20, 20, 20, 20, 9, 1, '{20,30}', '{1,8}', 2589, 2, 1, ''), (now(), 8, 8, 8, 8, 6, 1, '{8,12}', '{1,5}', 2320, 2, 1, '')`)
	exec(`INSERT INTO derived.market_values (sale_median, units_sold, computed_at, item_id, house_key, days_listed, variant_key)
		VALUES (200, 56, now(), 500, 1, 14, ''), (9, 9, now(), 500, 1, 14, '7')`)
	exec(`INSERT INTO derived.craft_profits (observed_at, sale_price, per_craft, per_day, recipe_id, crafts, house_key, asking, sells, sold_days, sales_days)
		VALUES ('2027-01-05 10:00Z', 100, 170, NULL, 9840, 9, 1, true, NULL, NULL, NULL), ('2027-01-05 10:00Z', 200, 112, 112, 1, 4, 1, false, 1, 12, 14),
		       ('2027-01-05 10:00Z', 200, 1, 999, 4, 4, 1, false, 1, 14, 14), ('2027-01-05 10:00Z', 200, 1, 999, 6, 4, 1, false, 1, 14, 14),
		       ('2027-01-05 10:00Z', 900, 800, 0, 8, 9, 1, false, 0, 1, 14), ('2027-01-05 10:00Z', 600, 500, 0, 7, 9, 1, false, 0, 4, 14)`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")

	professions, err := site.Professions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	wantJSON(t, professions, `[{"id":3,"name":"Alchemy","recipes":1},{"id":1,"name":"Tailoring","recipes":6}]`)

	got, err := site.Crafts(t.Context(), 114, 1)
	if err != nil {
		t.Fatal(err)
	}
	*got.UpdatedAt = got.UpdatedAt.UTC()
	// The robes may not sell in a day, so they're last. Rarer earns more, but sold on fewer days.
	var order []int32
	for _, c := range got.Crafts {
		order = append(order, c.RecipeID)
	}
	if want := []int32{1, 9840, 7, 8}; !slices.Equal(order, want) {
		t.Fatalf("recipes %v, want %v", order, want)
	}
	got.Crafts = got.Crafts[:2]
	// One thread is cheaper at auction than from a vendor.
	wantJSON(t, got, `{"updatedAt":"2027-01-05T10:00:00Z","crafts":[`+
		`{"recipeId":1,"product":{"id":500,"name":"Bandage","quality":"COMMON","iconUrl":null},"makes":1,"varies":false,`+
		`"salePrice":200,"asking":false,"cost":78,"profit":112,"profitable":4,"sells":1,"confidence":"high","soldDays":12,"salesDays":14,"perDay":112,"reagents":[`+
		`{"id":2320,"name":"Coarse Thread","quality":"COMMON","iconUrl":null,"units":3,"vendorUnits":2,"cost":28},`+
		`{"id":2589,"name":"Linen Cloth","quality":"COMMON","iconUrl":null,"units":2,"vendorUnits":0,"cost":50}],"cooldown":null,"skill":null},`+
		`{"recipeId":9840,"product":{"id":501,"name":"Bomb","quality":"COMMON","iconUrl":null},"makes":2,"varies":true,`+
		`"salePrice":100,"asking":true,"cost":20,"profit":170,"profitable":9,"sells":null,"confidence":"high","soldDays":0,"salesDays":0,"perDay":null,"reagents":[`+
		`{"id":2589,"name":"Linen Cloth","quality":"COMMON","iconUrl":null,"units":1,"vendorUnits":0,"cost":20}],"cooldown":{"minutes":2820,"shared":true},"skill":{"level":275,"estimated":false}}]}`)

	if _, err := site.Crafts(t.Context(), 999, 1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown house: got %v, want ErrNotFound", err)
	}
}
