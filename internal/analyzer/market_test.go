package analyzer_test

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// value returns an item's sale median and units sold in market_values.
func (e env) value(house int16, item int32) (median, sold *int64) {
	e.t.Helper()
	if err := e.owner.QueryRow(context.Background(), `
		SELECT sale_median, units_sold FROM derived.market_values WHERE house_key = $1 AND item_id = $2`, house, item).Scan(&median, &sold); err != nil {
		e.t.Fatal(err)
	}
	return median, sold
}

// worth returns what worth_days holds for an item, as day (counting from the
// test's first), price and units.
func (e env) worth(house int16, item int32) [][3]int64 {
	e.t.Helper()
	rows, err := e.owner.Query(context.Background(), `
		SELECT ARRAY[day - $3::date, sale_median, units_sold]::bigint[] FROM derived.worth_days
		WHERE house_key = $1 AND item_id = $2 ORDER BY day`, house, item, e.start.In(e.zone).Format(time.DateOnly))
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[[3]int64])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

// buyers returns an item's prices, units and days with buyers, and then the house's
// days with sales. Nil if there are no buyers.
func (e env) buyers(house int16, item int32) [][]int64 {
	e.t.Helper()
	var prices, units, days []int64
	var salesDays int64
	if err := e.owner.QueryRow(context.Background(), `
		SELECT buyer_prices, buyer_units, buyer_days::bigint[], sales_days FROM derived.market_values
		WHERE house_key = $1 AND item_id = $2`, house, item).Scan(&prices, &units, &days, &salesDays); err != nil {
		e.t.Fatal(err)
	}
	if prices == nil {
		return nil
	}
	return [][]int64{prices, units, days, {salesDays}}
}

// The cloth sold on 8 of 10 days, which is enough for what stacks. Another item had
// rows on the other two.
func TestMarketValueBuyers(t *testing.T) {
	e := newEnv(t)
	e.run() // creates the partitions
	day := e.start.In(e.zone)
	for ago := 1; ago <= 10; ago++ {
		date := day.AddDate(0, 0, -ago).Format(time.DateOnly)
		item := 2589
		if ago > 8 {
			item = 4306
		}
		e.exec(`INSERT INTO derived.item_days (day, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key,
				sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units, sold_prices, sold_at_price)
			VALUES ($1, 0, 0, 0, $2, 0, $3, 0, '', 40, 0, 0, 0, 0, '{50,60}', '{10,30}')`, date, item, e.horde)
		e.exec(`INSERT INTO derived.house_days VALUES ($1, $2, 24, 24, 2, now())`, e.horde, date)
	}
	e.run()
	want := [][]int64{{60, 50}, {30, 40}, {8, 8}, {10}}
	if got := e.buyers(e.horde, 2589); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMarketValues(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 55))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 15, 55))
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(1, 15, 55))
	if sum := e.run(); sum.Days != 1 || sum.Values != 1 {
		t.Fatalf("%+v, want a day and its value", sum)
	}
	if median, sold := e.value(e.horde, 2589); median == nil || *median != 55 || sold == nil || *sold != 5 {
		t.Errorf("got %v from %v units, want 55 from 5", median, sold)
	}
	shown := [][3]int64{{0, 55, 5}}
	if got := e.worth(e.horde, 2589); !slices.Equal(got, shown) {
		t.Errorf("kept %v, want %v", got, shown)
	}
	if sum := e.run(); sum.Values != 0 {
		t.Errorf("%+v, want no work without a new day", sum)
	}

	// A day too old to count, and then one that does.
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	day := e.start.In(e.zone)
	for ago, price := range map[int]int64{14: 1, 13: 70} {
		date := day.AddDate(0, 0, -ago).Format(time.DateOnly)
		exec(`INSERT INTO derived.item_days (day, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key,
				sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units, sold_prices, sold_at_price)
			VALUES ($1, 0, 0, 0, 2589, 0, $2, 0, '', 100, 0, 0, 0, 0, ARRAY[$3::bigint], '{100}')`, date, e.horde, price)
		exec(`INSERT INTO derived.house_days VALUES ($1, $2, 24, 24, 2, now())`, e.horde, date)
	}
	e.run()
	if median, sold := e.value(e.horde, 2589); *median != 70 || *sold != 105 {
		t.Errorf("got %d from %d units, want 70 from 105: 14 days, not 15", *median, *sold)
	}
	if got := e.buyers(e.horde, 2589); got != nil {
		t.Errorf("buyers %v, want none from 2 days of sales", got)
	}
	if got := e.worth(e.horde, 2589); !slices.Equal(got, shown) {
		t.Errorf("kept %v, want still %v: that's what the site showed that day", got, shown)
	}
}
