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
		FROM derived.item_days WHERE house_key = $1 AND sold_units IS NULL ORDER BY 1, 2`, house, e.start.In(e.zone).Format(time.DateOnly))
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
