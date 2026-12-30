package analyzer_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// dayRow is an item_days row. Day 0 is the day the test starts in.
type dayRow struct {
	Day, Item          int32
	Variant            string
	Low, LowMin, Cost1 int64 // -1 for NULL
	Units, New         int64
	Hours              int16
}

func (e env) days(house int16) []dayRow {
	e.t.Helper()
	rows, err := e.owner.Query(context.Background(), `
		SELECT day - $2::date, item_id, variant_key, coalesce(low, -1), coalesce(low_min, -1), coalesce(cost_10, -1), units, units_new, hours_listed
		FROM derived.item_days WHERE house_key = $1 ORDER BY 1, 2`, house, e.start.In(e.zone).Format(time.DateOnly))
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dayRow])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func TestDays(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 55))
	e.scrape(e.horde, auction.KindRegular, 0, auction.StatusOK, sword(9, 900))
	// Fetched at midnight, but still the first day's data.
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 15, 55), cloth(2, 10, 45))
	e.scrape(e.horde, auction.KindRegular, 1, auction.StatusOK)
	if sum := e.run(); sum.Days != 0 {
		t.Errorf("%+v, want no day while it may get more data", sum)
	}

	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(1, 15, 55), cloth(3, 5, 60))
	e.scrape(e.horde, auction.KindRegular, 2, auction.StatusOK)
	if sum := e.run(); sum.Days != 1 || sum.DaysLeft != 0 {
		t.Errorf("%+v, want the first day", sum)
	}
	if sum := e.run(); sum.Days != 0 {
		t.Errorf("%+v, want nothing left to do", sum)
	}

	want := []dayRow{
		{0, 10, "3,7", 900, 900, -1, 1, 0, 1},
		{0, 2589, "", 45, 45, 45, 20, 10, 2}, // lows 55 and 45: the lower of two middles
	}
	if got := e.days(e.horde); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	var regular, commodity int
	if err := e.owner.QueryRow(context.Background(), `SELECT regular_hours, commodity_hours FROM derived.house_days`).Scan(&regular, &commodity); err != nil {
		t.Fatal(err)
	}
	if regular != 2 || commodity != 2 {
		t.Errorf("%d and %d hours, want 2 and 2", regular, commodity)
	}
}

// New units on a later day are counted against the day before it.
func TestDaysCompareWithTheDayBefore(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 20, 55))
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(1, 20, 55), cloth(2, 7, 50))
	e.scrape(e.horde, auction.KindCommodity, 26, auction.StatusOK)
	if sum := e.runFor(0); sum.Days != 0 || sum.DaysLeft != 2 {
		t.Errorf("no time: %+v, want 2 days left", sum)
	}
	e.run()

	want := []dayRow{{0, 2589, "", 55, 55, 55, 20, 0, 1}, {1, 2589, "", 50, 50, 52, 27, 7, 1}}
	if got := e.days(e.horde); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// Houses on the same day share one read, and hours come from the same pass as
// their day.
func TestDaysAndHoursOfSeveralHouses(t *testing.T) {
	e := newEnv(t)
	for i, house := range []int16{e.horde, e.bay} {
		id, price := int64(i*10), int64(50+i)
		e.scrape(house, auction.KindRegular, 0, auction.StatusOK, sword(id+9, 900+price))
		e.scrape(house, auction.KindCommodity, 0, auction.StatusOK, cloth(id+1, 20, price))
		e.scrape(house, auction.KindCommodity, 1, auction.StatusOK, cloth(id+1, 20, price), cloth(id+2, 5, price))
		e.scrape(house, auction.KindRegular, 2, auction.StatusOK)
		e.scrape(house, auction.KindCommodity, 2, auction.StatusOK, cloth(id+2, 5, price))
	}
	if sum := e.run(); sum.Days != 2 || sum.Hours != 4 || sum.Failed != 0 {
		t.Errorf("%+v, want a day and two hours for each house", sum)
	}
	for i, house := range []int16{e.horde, e.bay} {
		price := int64(50 + i)
		wantDays := []dayRow{{0, 10, "3,7", 900 + price, 900 + price, -1, 1, 0, 1}, {0, 2589, "", price, price, price, 20, 5, 2}}
		if got := e.days(house); !reflect.DeepEqual(got, wantDays) {
			t.Errorf("house key %d: days %v\nwant %v", house, got, wantDays)
		}
		wantHours := []hourRow{{1, 2589, price, price, 25, 5}, {2, 2589, price, -1, 5, 0}}
		if got := e.hours(house); !reflect.DeepEqual(got, wantHours) {
			t.Errorf("house key %d: hours %v\nwant %v", house, got, wantHours)
		}
	}
}

// Day 1 starts at hour 2, in the first block, and hour 9 is in the second.
func TestDayBlocks(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 20, 55))
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(1, 15, 55), cloth(2, 4, 50), cloth(3, 1, 60))
	e.scrape(e.horde, auction.KindCommodity, 9, auction.StatusOK, cloth(1, 12, 55), cloth(3, 1, 60))
	e.scrape(e.horde, auction.KindCommodity, 26, auction.StatusOK)
	e.run()

	var undercut, low0, low6, sold0, sold6 int64
	var hours int16
	var low12, sold12 *int64
	if err := e.owner.QueryRow(context.Background(), `
		SELECT units_undercut, hours_undercut, low_00, low_06, low_12, sold_00, sold_06, sold_12
		FROM derived.item_days WHERE day = $1::date + 1`, e.start.In(e.zone).Format(time.DateOnly)).
		Scan(&undercut, &hours, &low0, &low6, &low12, &sold0, &sold6, &sold12); err != nil {
		t.Fatal(err)
	}
	if undercut != 4 || hours != 1 {
		t.Errorf("%d units undercut in %d hours, want 4 in 1", undercut, hours)
	}
	if low0 != 50 || low6 != 55 || low12 != nil {
		t.Errorf("lows %d, %d, %v; want 50, 55 and none", low0, low6, low12)
	}
	// The cheapest listing went between 2 and 9: too long a gap for more than a guess, but sold.
	if sold0 != 5 || sold6 != 7 || sold12 != nil {
		t.Errorf("sold %d, %d, %v; want 5, 7 and none", sold0, sold6, sold12)
	}
}

type endingRow struct {
	Item     int32
	Codes    []int16
	Units    []int64
	Relisted int64
}

// Day 1 starts at hour 2. What leaves then was listed the day before, when
// another listing was the cheapest.
func TestDayEndings(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 50), wool(9, 1, 70))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 20, 50), cloth(2, 10, 54), wool(9, 1, 70), wool(8, 6, 60))
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(2, 10, 54), wool(9, 1, 70), wool(7, 6, 59))
	e.scrape(e.horde, auction.KindCommodity, 3, auction.StatusOK, wool(9, 1, 70), wool(7, 6, 59))
	e.scrape(e.horde, auction.KindCommodity, 26, auction.StatusOK)
	e.run()

	rows, err := e.owner.Query(context.Background(), `
		SELECT item_id, ending_codes, ending_units, relisted_units FROM derived.item_days
		WHERE day = $1::date + 1 ORDER BY 1`, e.start.In(e.zone).Format(time.DateOnly))
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[endingRow])
	if err != nil {
		t.Fatal(err)
	}
	want := []endingRow{
		// Listing 1 was there from the start, so its age is unknown. 2 was posted 8% above it.
		{2589, []int16{1322, 3000}, []int64{10, 20}, 0},
		// 8 was the cheapest, and came back as 7 for less.
		{2592, []int16{1112}, []int64{6}, 6},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// Depth is only stored for items that had several prices.
func TestDayDepth(t *testing.T) {
	e := newEnv(t)
	silk := cloth(3, 4, 90)
	silk.ItemID = 4306
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 50), cloth(2, 7, 60), silk)
	e.scrape(e.horde, auction.KindCommodity, 26, auction.StatusOK)
	if sum := e.run(); sum.Days != 1 || sum.Failed != 0 {
		t.Fatalf("%+v, want 1 day", sum)
	}
	type row struct {
		Item                                      int32
		Steps                                     int32
		Pct2, Pct5, Pct25, Pct50, Pct100, Largest *int64
	}
	rows, err := e.owner.Query(context.Background(), `
		SELECT item_id, price_steps, units_2pct, units_5pct, units_25pct, units_50pct, units_100pct, units_largest
		FROM derived.item_days ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatal(err)
	}
	near, all := int64(20), int64(27)
	want := []row{{2589, 2, &near, &near, &all, &all, &all, &near}, {4306, 1, nil, nil, nil, nil, nil, nil}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// saleRow is the sales part of an item_days row.
type saleRow struct {
	Item                               int32
	Sold, Sure, Unsold, Value, Unknown int64
	Prices, Units                      []int64
	SellHours                          *float32
}

func (e env) sales(house int16, day int) []saleRow {
	e.t.Helper()
	rows, err := e.owner.Query(context.Background(), `
		SELECT item_id, sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units, sold_prices, sold_at_price, sell_hours_median
		FROM derived.item_days WHERE house_key = $1 AND day = $2::date + $3::integer ORDER BY 1`, house, e.start.In(e.zone).Format(time.DateOnly), day)
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[saleRow])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

// Day 1 starts at hour 2. Its first hour is compared with the day before, and
// ages come from the day before too.
func TestDaySales(t *testing.T) {
	e := newEnv(t)
	silk := cloth(7, 4, 90)
	silk.ItemID = 4306
	two := wool(5, 3, 80) // MEDIUM: a 2-hour auction
	two.TimeLeft = 2
	changed := two
	changed.Quantity, changed.TimeLeft = 2, 3 // now looks like an 8-hour one
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 55))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 20, 55), cloth(2, 10, 50), silk, two)
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(1, 20, 55), cloth(2, 6, 50), cloth(3, 1, 99), changed)
	e.scrape(e.horde, auction.KindCommodity, 3, auction.StatusOK, cloth(1, 20, 55))
	// End the day: move the last snapshot's successor to the next one.
	next := e.start.Add(26 * time.Hour)
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO raw.snapshots (house_key, kind, fetched_via_ruleset, fetched_at, last_modified, row_count, payload_sha256, status)
		VALUES ($1, 'c', 2, $2, $2, 1, '', 'ok')`, e.horde, next); err != nil {
		e.t.Fatal(err)
	}
	if sum := e.run(); sum.Days != 2 || sum.Failed != 0 {
		t.Fatalf("%+v, want 2 days", sum)
	}
	one := float32(1)
	want := []saleRow{
		// 4 of listing 2 sold for sure, then the rest; listing 3 left with a cheaper one still there.
		{2589, 10, 4, 1, 99, 0, []int64{50}, []int64{10}, &one},
		// 1 sold for sure. The rest left when a 2-hour auction expires.
		{2592, 1, 1, 2, 160, 0, []int64{80}, []int64{1}, &one},
		// Sold before the day's first snapshot, so it was never listed that day.
		{4306, 4, 0, 0, 0, 0, []int64{90}, []int64{4}, &one},
	}
	if got := e.sales(e.horde, 1); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
