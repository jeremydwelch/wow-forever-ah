package analyzer_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// hourRow is an item_hours row. Hour counts from the test's start, 0 being the
// first snapshot.
type hourRow struct {
	Hour, Item int32
	Low        int64 // -1 for NULL
	Cost10     int64 // -1 for NULL
	Units, New int64
}

func (e env) hours(house int16) []hourRow {
	e.t.Helper()
	rows, err := e.owner.Query(context.Background(), `
		SELECT round(extract(epoch FROM observed_at - $2) / 3600)::integer, item_id, coalesce(low, -1), coalesce(cost_10, -1), units, units_new
		FROM derived.item_hours WHERE house_key = $1 AND sold_units IS NULL ORDER BY 1, 2`, house, e.start)
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[hourRow])
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func wool(id int64, qty int32, price int64) auction.Listing {
	l := cloth(id, qty, price)
	l.ItemID = 2592
	return l
}

func TestHours(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 55), wool(2, 5, 70))
	e.scrape(e.horde, auction.KindRegular, 0, auction.StatusOK, sword(9, 900))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusSuspect)
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusOK, cloth(1, 15, 55), cloth(3, 5, 45))
	if sum := e.run(); sum.Hours != 1 || sum.HoursLeft != 0 {
		t.Errorf("first run: %+v, want 1 hour", sum)
	}
	e.scrape(e.horde, auction.KindCommodity, 3, auction.StatusOK, cloth(1, 15, 55), wool(4, 2, 80))
	if sum := e.run(); sum.Hours != 1 {
		t.Errorf("second run: %+v, want only the new hour", sum)
	}

	want := []hourRow{
		// Hour 0 has nothing before it, and hour 1 is suspect. Listing 1 was in
		// hour 0, so it isn't new although hour 1 missed it.
		{2, 2589, 45, 50, 20, 5},
		{2, 2592, -1, -1, 0, 0}, // ran out
		{3, 2589, 55, 55, 15, 0},
		{3, 2592, 80, -1, 2, 2},
	}
	if got := e.hours(e.horde); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// Several hours in one run share one read of the listings.
func TestHoursCatchUp(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 55), wool(2, 5, 70))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 15, 55), cloth(3, 5, 45))
	e.scrape(e.horde, auction.KindCommodity, 2, auction.StatusSuspect)
	e.scrape(e.horde, auction.KindCommodity, 3, auction.StatusOK, cloth(1, 15, 50), wool(4, 2, 80))
	if sum := e.run(); sum.Hours != 2 || sum.HoursLeft != 0 {
		t.Errorf("%+v, want 2 hours", sum)
	}
	want := []hourRow{
		{1, 2589, 45, 50, 20, 5},
		{1, 2592, -1, -1, 0, 0},  // ran out
		{3, 2589, 50, 50, 15, 0}, // the price changed; the listing isn't new
		{3, 2592, 80, -1, 2, 2},
	}
	if got := e.hours(e.horde); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestHoursStopWhenTimeIsUp(t *testing.T) {
	e := newEnv(t)
	for h := range 3 {
		e.scrape(e.horde, auction.KindCommodity, h, auction.StatusOK, cloth(1, 20, 55))
	}
	if sum := e.runFor(0); sum.Hours != 0 || sum.HoursLeft != 2 || sum.Items != 1 {
		t.Errorf("no time: %+v, want current prices and 2 hours left", sum)
	}
	if sum := e.run(); sum.Hours != 2 || sum.HoursLeft != 0 {
		t.Errorf("next run: %+v, want it to catch up", sum)
	}
}

// Hours that retention would delete again must not be redone every run.
func TestHoursRespectRetention(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 20, 55))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(1, 20, 55))
	if _, err := e.owner.Exec(context.Background(), `
		UPDATE raw.snapshots SET fetched_at = fetched_at - interval '5 days', last_modified = last_modified - interval '5 days'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), `
		UPDATE app.settings SET value = '3' WHERE key = 'hourly_stats_retention_days'`); err != nil {
		t.Fatal(err)
	}
	if sum := e.run(); sum.Hours != 0 || sum.HoursLeft != 0 {
		t.Errorf("%+v, want no hours older than the limit", sum)
	}
}
