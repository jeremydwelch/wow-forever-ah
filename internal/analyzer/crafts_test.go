package analyzer_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// profits returns a house's craft_profits by recipe.
func (e env) profits(house int16) map[int32]analysis.Profit {
	e.t.Helper()
	rows, err := e.owner.Query(context.Background(), `
		SELECT recipe_id, sale_price, asking, per_craft, crafts, per_day, sells, sold_days, sales_days FROM derived.craft_profits WHERE house_key = $1`, house)
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[int32]analysis.Profit{}
	var id int32
	var p analysis.Profit
	var sells *int64
	var soldDays, salesDays *int
	if _, err := pgx.ForEachRow(rows, []any{&id, &p.SalePrice, &p.Asking, &p.PerCraft, &p.Crafts, &p.PerDay, &sells, &soldDays, &salesDays}, func() error {
		p.Demand = nil
		if sells != nil {
			p.Demand = &analysis.Demand{Units: *sells, SoldDays: *soldDays, OutOf: *salesDays}
		}
		out[id] = p
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func commodity(id int64, item, qty int32, price int64) auction.Listing {
	return auction.Listing{ID: id, ItemID: item, Quantity: qty, UnitPrice: ptr(price), TimeLeft: 3}
}

func TestCraftProfits(t *testing.T) {
	e := newEnv(t)
	const cloth, thread, bandage, bomb, robe = 2589, 2320, 500, 501, 502 // vendors sell the thread
	const thunderAle = 2686                                              // only Alliance vendors sell it
	e.exec(`UPDATE raw.houses SET faction = 'Horde' WHERE house_key = $1`, e.horde)
	e.exec(`UPDATE raw.houses SET faction = 'Blackwater' WHERE house_key = $1`, e.bay)
	e.exec(`INSERT INTO catalog.professions VALUES (1, 'Tailoring', 'PRIMARY', 'b', now())`)
	e.exec(`INSERT INTO catalog.skill_tiers VALUES (1, 1, 'Tailoring', 1, 300, 'b', now())`)
	e.exec(`INSERT INTO catalog.items (id, name, quality, item_class_id, item_class, item_subclass_id, item_subclass, item_level, required_level,
			is_stackable, sell_price, purchase_price, purchase_quantity, source_namespace, static_build, fetched_at)
		SELECT id, 'Sold by vendors', 'COMMON', 7, '', 0, '', 1, 0, true, 1, 50, 5, 'n', 'b', now() FROM unnest($1::integer[]) id`, []int32{thread, thunderAle})
	e.exec(`INSERT INTO catalog.recipes VALUES
		(1, 1, '', 'Bandage', $1, 1, 1, 'b', now()),
		(2, 1, '', 'Bomb', $2, 1, 4, 'b', now()),
		(3, 1, '', 'Robe', $3, 1, 1, 'b', now()),
		(4, 1, '', 'Enchant', NULL, NULL, NULL, 'b', now()),
		(5, 1, '', 'Bomb from ale', $2, 1, 1, 'b', now())`, bandage, bomb, robe)
	e.exec(`INSERT INTO catalog.recipe_reagents VALUES (1, $1, 2), (1, $2, 1), (2, $1, 1), (3, $1, 1), (4, $1, 1), (5, $3, 1)`, cloth, thread, thunderAle)

	// 4 bandages sold on enough days, so one a day for a 25% share. Nobody listed the robe without bonus stats.
	e.exec(`INSERT INTO derived.market_values (sale_median, units_sold, computed_at, item_id, house_key, days_listed, variant_key,
			sales_days, buyer_prices, buyer_units, buyer_days)
		VALUES (100, 56, now(), $1, $2, 14, '', 14, '{100,90}', '{4,40}', '{13,14}')`, bandage, e.horde)
	for _, house := range []int16{e.horde, e.bay} {
		e.scrape(house, auction.KindCommodity, 0, auction.StatusOK,
			commodity(1, cloth, 3, 20), commodity(2, cloth, 1, 30), commodity(3, bandage, 5, 120), commodity(4, bomb, 1, 100))
	}
	e.scrape(e.horde, auction.KindRegular, 0, auction.StatusOK,
		auction.Listing{ID: 5, ItemID: robe, BonusLists: []int32{7}, Quantity: 1, Buyout: ptr(9000), TimeLeft: 4})

	if sum := e.run(); sum.Profits != 5 {
		t.Errorf("%+v, want 5 profits", sum)
	}
	// Two crafts of bandage: cloth 20+20, then 20+30, and a thread at 50/5 each.
	// The bomb makes 2 on average, from one cloth, and has never sold.
	want := map[int32]analysis.Profit{
		1: {SalePrice: 100, PerCraft: 95 - 50, Crafts: 2, Demand: &analysis.Demand{Units: 1, SoldDays: 13, OutOf: 14}, PerDay: ptr(45)},
		2: {SalePrice: 100, Asking: true, PerCraft: 190 - 20, Crafts: 4},
	}
	if got := e.profits(e.horde); !reflect.DeepEqual(got, want) {
		t.Errorf("horde: got %+v, want %+v", got, want)
	}
	want = map[int32]analysis.Profit{
		1: {SalePrice: 120, Asking: true, PerCraft: 102 - 50, Crafts: 2},
		2: {SalePrice: 100, Asking: true, PerCraft: 170 - 20, Crafts: 4},
		5: {SalePrice: 100, Asking: true, PerCraft: 85 - 10, Crafts: 1000},
	}
	if got := e.profits(e.bay); !reflect.DeepEqual(got, want) {
		t.Errorf("the neutral house: got %+v, want %+v", got, want)
	}

	// Without raw data there are no prices, so no profits either.
	e.exec(`DELETE FROM raw.snapshots`)
	e.run()
	if got := e.profits(e.horde); len(got) != 0 {
		t.Errorf("got %+v, want none: the prices are gone", got)
	}
}
