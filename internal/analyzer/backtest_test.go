package analyzer_test

import (
	"context"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/analyzer"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestBacktest(t *testing.T) {
	e := newEnv(t)
	e.start = e.start.AddDate(0, 0, -2) // an hour before the day to test
	if _, err := e.scraper.EnsurePartitions(context.Background(), e.start.AddDate(0, 0, -1), 5); err != nil {
		t.Fatal(err)
	}
	e.run() // creates the partitions
	backtest := func() (analysis.Backtest, error) {
		return analyzer.Backtest(context.Background(), e.raw, e.derived, e.zone, time.Now(), time.Minute, 114)
	}
	post := func(id int64, qty int32, price int64) auction.Listing {
		l := cloth(id, qty, price)
		l.TimeLeft = 4
		return l
	}
	scrape := func(hour int, listings ...auction.Listing) {
		t.Helper()
		e.scrape(e.horde, auction.KindCommodity, hour, auction.StatusOK, listings...)
	}
	old := cloth(1, 5, 60)
	scrape(0, old)
	for hour := 2; hour <= 27; hour++ {
		// 10 for 50 are posted on the day, and 4 of them sell on it. The rest sell on
		// the next, after 23 hours.
		switch {
		case hour < 4:
			scrape(hour, old)
		case hour < 9:
			scrape(hour, old, post(2, 10, 50))
		case hour < 27:
			scrape(hour, old, post(2, 6, 50))
		default:
			scrape(hour, old)
		}
	}
	scrape(50, old) // finishes the next day
	if _, err := backtest(); err == nil {
		t.Error("no error without days to learn from")
	}

	// 40 sold for 50 on each of the 7 days before.
	for ago := range 7 {
		date := e.start.In(e.zone).AddDate(0, 0, -ago).Format(time.DateOnly)
		e.exec(`DELETE FROM derived.house_days WHERE house_key = $1 AND day = $2`, e.horde, date)
		e.exec(`DELETE FROM derived.item_days WHERE house_key = $1 AND day = $2`, e.horde, date)
		e.exec(`INSERT INTO derived.item_days (day, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key,
				sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units, sold_prices, sold_at_price)
			VALUES ($1, 0, 0, 0, 2589, 0, $2, 0, '', 40, 4, 0, 0, 0, '{50}', '{40}')`, date, e.horde)
		e.exec(`INSERT INTO derived.house_days VALUES ($1, $2, 24, 24, 2, now())`, e.horde, date)
	}
	e.run()
	got, err := backtest()
	if err != nil {
		t.Fatal(err)
	}
	one := analysis.PostScore{Listings: 1, Sold: 1}
	want := analysis.Backtest{Days: 1, Stackable: analysis.DemandTest{
		Reached:  analysis.Score{Tests: 1}, // 40 a day, but only 4 sold
		Sure:     analysis.Score{Tests: 1, True: 1},
		Relisted: analysis.Score{Tests: 4},
		Shown:    one,
		Shares:   [6]analysis.PostScore{2: one}, // 10 of 40
	}}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
