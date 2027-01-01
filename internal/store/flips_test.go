package store_test

import (
	"errors"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

func TestFlips(t *testing.T) {
	pool := storetest.New(t)
	mustExec(t, pool, `INSERT INTO raw.houses (region, house_id, faction, first_seen, last_seen)
		VALUES ('us', 114, 'Horde', now(), now()), ('us', 117, 'Blackwater', now(), now())`)
	mustExec(t, pool, `INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, name, 'COMMON', 1, 'Thing', 1, '', 5, 0, stackable, 100, 1, 1, '', '', now()
		FROM (VALUES (10, 'Cloth', true), (11, 'Cloak', false), (12, 'Earns too little', true), (13, 'Costs its worth', true),
		             (14, 'Sells too slowly', true)) v (id, name, stackable)`)
	// Everything is worth 1000 at both houses, and sells 4 a day to one seller, except the last.
	mustExec(t, pool, `INSERT INTO derived.market_values (sale_median, units_sold, computed_at, item_id, house_key, days_listed, variant_key,
			sales_days, buyer_prices, buyer_units, buyer_days)
		SELECT 1000, 99, now(), item, house, 14, variant, 14, '{1000}', ARRAY[units], '{14}'
		FROM (VALUES (10, '', 16::bigint), (11, '7', 16), (12, '', 16), (13, '', 16), (14, '', 0)) v (item, variant, units), (VALUES (1), (2)) h (house)`)
	mustExec(t, pool, `INSERT INTO derived.item_now (observed_at, low, p10, p25, median, units, units_near_low, ladder_price, ladder_units, item_id, listings, house_key, variant_key)
		SELECT '2027-01-05 10:00Z', prices[1], prices[1], prices[1], prices[1], 9, 0, prices, units, item, 1, house, variant
		FROM (VALUES (10, 1, '', '{400,500,2000}'::bigint[], '{1,2,50}'::bigint[]),
		             (11, 1, '7', '{100}', '{3}'),
		             (11, 1, '8', '{1}', '{3}'), -- never sold
		             (12, 1, '', '{700}', '{4}'),
		             (13, 1, '', '{1000}', '{4}'),
		             (14, 1, '', '{1}', '{4}'),
		             (13, 2, '', '{1000}', '{4}')) v (item, house, variant, prices, units)`)
	site := store.NewSite(storetest.AsRole(t, pool, store.RoleAPI), "us")

	got, err := site.Flips(t.Context(), 114)
	if err != nil {
		t.Fatal(err)
	}
	*got.UpdatedAt = got.UpdatedAt.UTC()
	// Each 24-hour deposit is 180 for three: a cloak loses two of them for three sales, and cloth one for four.
	wantJSON(t, got, `{"updatedAt":"2027-01-05T10:00:00Z","flips":[`+
		`{"id":11,"name":"Cloak","quality":"COMMON","iconUrl":null,"variant":"7","units":3,"low":100,"dearest":100,"cost":300,"salePrice":1000,"deposits":120,"profit":2430},`+
		`{"id":10,"name":"Cloth","quality":"COMMON","iconUrl":null,"variant":"","units":3,"low":400,"dearest":500,"cost":1400,"salePrice":1000,"deposits":45,"profit":1405}]}`)

	none, err := site.Flips(t.Context(), 117)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON(t, none, `{"updatedAt":null,"flips":[]}`)
	if _, err := site.Flips(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown house: got %v, want ErrNotFound", err)
	}
}
