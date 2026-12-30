package store_test

import (
	"encoding/json"
	"errors"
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
	exec(`INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		VALUES ('2027-01-05 10:00Z', 50, 50, 50, 60, 30, 20, '{50,60}', '{20,10}', 10, 9, 1, ''),
		       ('2027-01-05 10:00Z', 900, 900, 900, 900, 1, 1, '{900}', '{1}', 11, 1, 1, '7'),
		       ('2027-01-05 10:00Z', NULL, NULL, NULL, NULL, 1, 0, '{}', '{}', 11, 1, 1, '8')`)
	exec(`INSERT INTO derived.house_days VALUES (1, $1, 24, 24, 1, now()), (1, $2, 24, 24, 1, now())`, first, last)
	exec(`INSERT INTO derived.item_days (day, low, low_min, low_max, p10, p25, median, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key)
		SELECT day::date, low, low, low, low, low, low, 5, 0, 0, item, 1, 1, 24, variant
		FROM (VALUES ($1, 40, 10, ''), ($2, 45, 10, ''), ($1, 800, 11, '7'), ($1, 700, 11, '8'), ($1, 300, 12, '')) v (day, low, item, variant)`, first, last)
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
			`{"id":10,"name":"Linen Cloth","quality":"COMMON","iconUrl":null,"itemClass":"Thing","itemLevel":5,"requiredLevel":0,` +
				`"updatedAt":"2027-01-05T10:00:00Z","historyStep":"hour","variants":[{"key":"","low":50,"median":60,"worth":{"price":45,"sold":120},"units":30,"listings":9,` +
				`"ladder":[{"price":50,"units":20},{"price":60,"units":10}],` +
				`"history":[{"at":"` + first + `T10:00:00Z","low":40,"units":5},{"at":"` + first + `T11:00:00Z","low":null,"units":0}]}]}`},
		{"gear by day, no price last", 11,
			`{"id":11,"name":"Bracers of 100% Cloth","quality":"COMMON","iconUrl":null,"itemClass":"Thing","itemLevel":5,"requiredLevel":0,` +
				`"updatedAt":"2027-01-05T10:00:00Z","historyStep":"day","variants":[` +
				`{"key":"7","low":900,"median":900,"worth":{"price":null,"sold":0},"units":1,"listings":1,"ladder":[{"price":900,"units":1}],` +
				`"history":[{"at":"` + first + `","low":800,"units":5},{"at":"` + last + `","low":null,"units":0}]},` +
				`{"key":"8","low":null,"median":null,"worth":null,"units":1,"listings":1,"ladder":[],` +
				`"history":[{"at":"` + first + `","low":700,"units":5},{"at":"` + last + `","low":null,"units":0}]}]}`},
		{"not listed now", 12,
			`{"id":12,"name":"Old Sword","quality":"COMMON","iconUrl":null,"itemClass":"Thing","itemLevel":5,"requiredLevel":0,` +
				`"updatedAt":"` + first + `T11:00:00Z","historyStep":"day","variants":[{"key":"","low":null,"median":null,"worth":{"price":250,"sold":3},"units":0,"listings":0,"ladder":[],` +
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
		FROM (VALUES (10, 'Cloth', 100), (11, 'Cloak', 500), (12, 'Too close', 100), (13, 'Unsellable', 0)) v (id, name, sell)`)
	mustExec(t, pool, `INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		SELECT '2027-01-05 10:00Z', prices[1], prices[1], prices[1], prices[1], 9, 0, prices, units, item, 1, house, variant
		FROM (VALUES (10, 1, '', '{90,95,96}'::bigint[], '{2,3,50}'::bigint[]), -- 96 is only 4 under
		             (11, 1, '7', '{400}', '{1}'),
		             (11, 1, '8', '{}', '{}'),
		             (12, 1, '', '{96}', '{9}'),
		             (13, 1, '', '{1}', '{9}'),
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
