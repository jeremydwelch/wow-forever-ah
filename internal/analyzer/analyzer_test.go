package analyzer_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/analyzer"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

// env is one database, used as the scraper to add snapshots and as the
// analyzer to run the job.
type env struct {
	t          *testing.T
	owner      *pgxpool.Pool
	scraper    *store.Raw
	raw        *store.Raw
	derived    *store.Derived
	start      time.Time
	zone       *time.Location // midnight is an hour after start
	horde, bay int16          // house keys
}

func newEnv(t *testing.T) env {
	t.Helper()
	ctx := context.Background()
	owner := storetest.New(t)
	e := env{t: t, owner: owner, start: time.Now().UTC().Truncate(time.Second).Add(-3 * time.Hour)}
	midnight := e.start.Add(time.Hour)
	e.zone = time.FixedZone("test", int(midnight.Truncate(24*time.Hour).Add(24*time.Hour).Sub(midnight).Seconds()))
	e.scraper = store.NewRaw(storetest.AsRole(t, owner, store.RoleScraper), "us")
	as := storetest.AsRole(t, owner, store.RoleAnalyzer)
	e.raw, e.derived = store.NewRaw(as, "us"), store.NewDerived(as, "us")
	if _, err := e.scraper.EnsurePartitions(ctx, e.start, 2); err != nil {
		t.Fatal(err)
	}
	for id, key := range map[int64]*int16{114: &e.horde, 117: &e.bay} {
		var err error
		if *key, err = e.scraper.UpsertHouse(ctx, auction.House{RulesetID: 2, HouseID: id}, e.start); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// scrape stores one snapshot, fetched the given hours after start and
// published five minutes before that.
func (e env) scrape(house int16, kind auction.Kind, hours int, status string, listings ...auction.Listing) {
	e.t.Helper()
	ctx := context.Background()
	open, err := e.scraper.OpenListings(ctx, house, kind)
	if err != nil {
		e.t.Fatal(err)
	}
	ch, err := ingest.Diff(open, listings) // the scraper does this for suspect ones too
	if err != nil {
		e.t.Fatal(err)
	}
	at := e.start.Add(time.Duration(hours) * time.Hour)
	if _, err := e.scraper.SaveSnapshot(ctx, store.SnapshotWrite{
		HouseKey: house, Kind: kind, ViaRuleset: 2, FetchedAt: at, LastModified: at.Add(-5 * time.Minute),
		RowCount: len(listings), SHA256: []byte{1}, Status: status, Changes: ch,
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e env) run() analyzer.Summary {
	e.t.Helper()
	return e.runFor(time.Minute)
}

// runFor runs the job with a time budget for history.
func (e env) runFor(budget time.Duration) analyzer.Summary {
	e.t.Helper()
	sum, err := analyzer.Run(context.Background(), e.raw, e.derived, e.zone, time.Now(), budget)
	if err != nil {
		e.t.Fatal(err)
	}
	return sum
}

// nowRow is an item_now row, in the units the tests care about.
type nowRow struct {
	Low, Median  *int64
	Units        int64
	Listings     int32
	Prices, Sold []int64 // the ladder
	ObservedAt   time.Time
}

func (e env) now(house int16, item int32, variant string) (nowRow, bool) {
	e.t.Helper()
	var r nowRow
	rows, err := e.owner.Query(context.Background(), `
		SELECT low, median, units, listings, ladder_price, ladder_units, observed_at
		FROM derived.item_now WHERE house_key = $1 AND item_id = $2 AND variant_key = $3`, house, item, variant)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	found := rows.Next()
	if found {
		if err := rows.Scan(&r.Low, &r.Median, &r.Units, &r.Listings, &r.Prices, &r.Sold, &r.ObservedAt); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return r, found
}

func ptr(v int64) *int64 { return &v }

func cloth(id int64, qty int32, price int64) auction.Listing {
	return auction.Listing{ID: id, ItemID: 2589, Quantity: qty, UnitPrice: ptr(price), TimeLeft: 3}
}

func sword(id, buyout int64) auction.Listing {
	return auction.Listing{ID: id, ItemID: 10, BonusLists: []int32{7, 3}, Quantity: 1, Buyout: ptr(buyout), TimeLeft: 4}
}

func TestRunWritesLatestPrices(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 5, 40), cloth(2, 20, 55))
	e.scrape(e.horde, auction.KindRegular, 0, auction.StatusOK, sword(3, 900))
	e.scrape(e.bay, auction.KindCommodity, 0, auction.StatusOK, cloth(4, 1, 99))
	e.run()

	// An hour later the cheap cloth and the sword are gone.
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusOK, cloth(2, 20, 55), cloth(5, 10, 60))
	e.scrape(e.horde, auction.KindRegular, 1, auction.StatusOK)
	sum := e.run()
	if sum.Houses != 2 || sum.Items != 2 || sum.Failed != 0 {
		t.Errorf("summary %+v, want 2 houses with 2 items", sum)
	}

	got, ok := e.now(e.horde, 2589, "")
	if !ok || *got.Low != 55 || *got.Median != 55 || got.Units != 30 || got.Listings != 2 ||
		!slices.Equal(got.Prices, []int64{55, 60}) || !slices.Equal(got.Sold, []int64{20, 10}) {
		t.Errorf("cloth: %+v %v", got, ok)
	}
	if want := e.start.Add(55 * time.Minute); !got.ObservedAt.Equal(want) {
		t.Errorf("observed at %v, want when it was published, %v", got.ObservedAt, want)
	}
	if _, ok := e.now(e.horde, 10, "3,7"); ok {
		t.Error("the sword is gone but still has a price")
	}
	if got, ok := e.now(e.bay, 2589, ""); !ok || *got.Low != 99 {
		t.Errorf("the other house: %+v %v, want its own price", got, ok)
	}
}

func TestRunSkipsSuspectSnapshots(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 5, 40))
	e.scrape(e.horde, auction.KindRegular, 1, auction.StatusOK, sword(2, 900))
	e.scrape(e.horde, auction.KindCommodity, 1, auction.StatusSuspect)
	e.run()

	got, ok := e.now(e.horde, 2589, "")
	if !ok || *got.Low != 40 {
		t.Fatalf("cloth: %+v %v, want the last good price", got, ok)
	}
	if want := e.start.Add(-5 * time.Minute); !got.ObservedAt.Equal(want) {
		t.Errorf("observed at %v, want the good snapshot's %v", got.ObservedAt, want)
	}
	if _, ok := e.now(e.horde, 10, "3,7"); !ok {
		t.Error("the sword is missing")
	}
}

func TestRunClearsHousesWithoutData(t *testing.T) {
	e := newEnv(t)
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, cloth(1, 5, 40))
	e.run()
	if _, err := e.owner.Exec(context.Background(), `DELETE FROM raw.snapshots`); err != nil {
		t.Fatal(err)
	}
	if sum := e.run(); sum.Items != 0 {
		t.Errorf("%d items left, want 0: their raw data was deleted", sum.Items)
	}
	if _, ok := e.now(e.horde, 2589, ""); ok {
		t.Error("the price outlived its raw data")
	}
}

func TestRunLimitsLadder(t *testing.T) {
	e := newEnv(t)
	var many []auction.Listing
	for i := range int64(60) {
		many = append(many, cloth(i+1, 1, 100+i))
	}
	bidOnly := auction.Listing{ID: 100, ItemID: 11, Quantity: 1, Bid: ptr(5), TimeLeft: 3}
	e.scrape(e.horde, auction.KindCommodity, 0, auction.StatusOK, many...)
	e.scrape(e.horde, auction.KindRegular, 0, auction.StatusOK, bidOnly)
	e.run()

	if got, _ := e.now(e.horde, 2589, ""); len(got.Prices) != 50 || got.Prices[0] != 100 || got.Units != 60 || *got.Median != 129 {
		t.Errorf("60 prices: %+v, want the 50 cheapest steps but all units and the full median", got)
	}
	if got, ok := e.now(e.horde, 11, ""); !ok || got.Low != nil || got.Units != 1 {
		t.Errorf("bid-only: %+v %v, want supply without a price", got, ok)
	}
}

func TestRunPartitions(t *testing.T) {
	e := newEnv(t)
	first := e.run()
	oldest := "item_hours_" + time.Now().UTC().AddDate(0, 0, -29).Format("20060102")
	if !slices.Contains(first.Created, oldest) || len(first.Dropped) != 0 {
		t.Errorf("created %v, dropped %v; want %s created and nothing dropped", first.Created, first.Dropped, oldest)
	}
	if again := e.run(); len(again.Created) != 0 || len(again.Dropped) != 0 {
		t.Errorf("second run created %v, dropped %v", again.Created, again.Dropped)
	}
}

func TestLock(t *testing.T) {
	e := newEnv(t)
	unlock, err := e.derived.Lock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.derived.Lock(context.Background()); err != store.ErrLocked {
		t.Errorf("second lock: %v, want ErrLocked", err)
	}
	unlock()
}
