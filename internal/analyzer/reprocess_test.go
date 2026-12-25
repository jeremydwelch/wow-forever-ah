package analyzer_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analyzer"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func (e env) reprocess(house int, from, to string) (hours, days int64, err error) {
	return analyzer.Reprocess(context.Background(), e.raw, e.derived, e.zone, time.Now(), house, from, to)
}

func TestReprocess(t *testing.T) {
	e := newEnv(t)
	for _, house := range []int16{e.horde, e.bay} {
		for h := range 4 { // midnight is after hour 1
			e.scrape(house, auction.KindCommodity, h, auction.StatusOK, cloth(int64(house), 20, 55))
		}
	}
	e.run()
	// Rows an older version got wrong.
	for _, table := range []string{"item_hours", "item_days"} {
		if _, err := e.owner.Exec(context.Background(), `UPDATE derived.`+table+` SET units = 999`); err != nil {
			t.Fatal(err)
		}
	}

	first := e.start.In(e.zone).Format(time.DateOnly)
	hours, days, err := e.reprocess(114, first, first)
	if err != nil || hours != 1 || days != 1 {
		t.Fatalf("marked %d hours and %d days, %v; want hour 1 and day 0", hours, days, err)
	}
	if got := e.days(e.horde); len(got) != 1 || got[0].Units != 999 {
		t.Errorf("%v, want the old day to stay until it's rebuilt", got)
	}
	if sum := e.runFor(0); sum.HoursLeft != 1 || sum.DaysLeft != 1 {
		t.Errorf("no time: %+v, want the marks to stay", sum)
	}
	if sum := e.run(); sum.Hours != 1 || sum.Days != 1 {
		t.Errorf("%+v, want 1 hour and 1 day rebuilt", sum)
	}
	if sum := e.run(); sum.Hours != 0 || sum.Days != 0 {
		t.Errorf("%+v, want nothing left to do", sum)
	}

	if got := e.days(e.horde); len(got) != 1 || got[0].Units != 20 {
		t.Errorf("house 114's days %v, want 20 units", got)
	}
	if got := e.days(e.bay); len(got) != 1 || got[0].Units != 999 {
		t.Errorf("the other house's days %v, want no change", got)
	}
	var units []int64
	for _, h := range e.hours(e.horde) {
		units = append(units, h.Units)
	}
	if len(units) != 3 || units[0] != 20 || units[1] != 999 || units[2] != 999 {
		t.Errorf("house 114's hours have %v units, want only the first day's rebuilt", units)
	}
}

func TestReprocessRefuses(t *testing.T) {
	e := newEnv(t)
	today := time.Now().In(e.zone)
	date := func(daysAgo int) string { return today.AddDate(0, 0, -daysAgo).Format(time.DateOnly) }
	for _, c := range []struct {
		name     string
		house    int
		from, to string
		want     string
	}{
		{"too old", 0, date(31), "", "too old to rebuild"},
		{"backwards", 0, date(1), date(2), "is before"},
		{"not a date", 0, "yesterday", "", "cannot parse"},
		{"unknown house", 999, date(1), "", "no house 999"},
	} {
		if _, _, err := e.reprocess(c.house, c.from, c.to); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", c.name, err, c.want)
		}
	}
	if _, _, err := e.reprocess(0, date(20), ""); err != nil {
		t.Errorf("20 days ago: %v", err)
	}
}
