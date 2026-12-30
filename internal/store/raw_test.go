package store_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

// newRaw returns raw-schema access acting as ah_scraper, the owner pool (for
// checks the scraper isn't allowed to make), and a base time with partitions
// ready for the next few days.
func newRaw(t *testing.T) (*store.Raw, *pgxpool.Pool, time.Time) {
	t.Helper()
	owner := storetest.New(t)
	raw := store.NewRaw(storetest.AsRole(t, owner, store.RoleScraper), "us")
	base := time.Now().UTC().Truncate(time.Hour)
	if _, err := raw.EnsurePartitions(context.Background(), base, 3); err != nil {
		t.Fatal(err)
	}
	return raw, owner, base
}

func houseKey(t *testing.T, raw *store.Raw, houseID int64, at time.Time) int16 {
	t.Helper()
	key, err := raw.UpsertHouse(context.Background(), auction.House{RulesetID: 2, HouseID: houseID, HouseName: "Horde Auction House"}, at)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// ingestSnapshot runs the scraper's steps for one snapshot: load open
// versions, diff, save. It returns the snapshot ID.
func ingestSnapshot(t *testing.T, raw *store.Raw, key int16, at time.Time, current []auction.Listing) int64 {
	t.Helper()
	return ingestKind(t, raw, key, auction.KindRegular, at, current)
}

// ingestKind is ingestSnapshot for either kind of listing.
func ingestKind(t *testing.T, raw *store.Raw, key int16, kind auction.Kind, at time.Time, current []auction.Listing) int64 {
	t.Helper()
	ctx := context.Background()
	open, err := raw.OpenListings(ctx, key, kind)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := ingest.Diff(open, current)
	if err != nil {
		t.Fatal(err)
	}
	id, err := raw.SaveSnapshot(ctx, store.SnapshotWrite{
		HouseKey: key, Kind: kind, ViaRuleset: 2, FetchedAt: at, LastModified: at.Add(-2 * time.Minute),
		RowCount: len(current), SHA256: []byte{1}, Status: auction.StatusOK, Changes: ch,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// rebuild reconstructs regular snapshot id from listing versions alone.
func rebuild(t *testing.T, pool *pgxpool.Pool, key int16, id int64) map[int64]auction.Listing {
	t.Helper()
	return rebuildKind(t, pool, key, auction.KindRegular, id)
}

// rebuildKind is rebuild for either kind of listing. It reads as the analyzer.
func rebuildKind(t *testing.T, owner *pgxpool.Pool, key int16, kind auction.Kind, id int64) map[int64]auction.Listing {
	t.Helper()
	s := store.Snapshot{ID: id, HouseKey: key, Kind: kind}
	if err := owner.QueryRow(t.Context(), `SELECT fetched_at FROM raw.snapshots WHERE id = $1`, id).Scan(&s.FetchedAt); err != nil {
		t.Fatal(err)
	}
	got, err := store.NewRaw(storetest.AsRole(t, owner, store.RoleAnalyzer), "us").SnapshotListings(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// assertSnapshot checks a rebuilt snapshot holds exactly want.
func assertSnapshot(t *testing.T, name string, got map[int64]auction.Listing, want []auction.Listing) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: rebuilt %d listings, want %d", name, len(got), len(want))
	}
	for _, w := range want {
		if g, ok := got[w.ID]; !ok || !g.Same(w) {
			t.Errorf("%s: listing %d rebuilt as %+v, want %+v", name, w.ID, g, w)
		}
	}
}

func p64(v int64) *int64 { return &v }

func TestSaveSnapshotRoundTrip(t *testing.T) {
	raw, owner, base := newRaw(t)
	key := houseKey(t, raw, 114, base)

	a := auction.Listing{ID: 1, ItemID: 2589, Quantity: 5, Buyout: p64(500), TimeLeft: 4}
	b := auction.Listing{ID: 2, ItemID: 2592, Quantity: 1, Buyout: p64(90), Bid: p64(80), TimeLeft: 3}
	c := auction.Listing{ID: 3, ItemID: 16723, BonusLists: []int32{1201, 6646}, Quantity: 1, Buyout: p64(70000), TimeLeft: 3,
		Extra: []byte(`{"item":{"id":16723,"context":1,"modifiers":[{"type":28,"value":5251}]}}`)}
	d := auction.Listing{ID: 4, ItemID: 4306, BonusLists: []int32{}, Quantity: 20, TimeLeft: 2} // bid-only, empty bonus list
	e := auction.Listing{ID: 5, ItemID: 2589, Quantity: 3, Buyout: p64(300), TimeLeft: 4}

	b2 := b
	b2.Quantity = 2
	a2 := a
	a2.Bid = p64(400)

	snapshots := []struct {
		name     string
		listings []auction.Listing
	}{
		{"first", []auction.Listing{a, b, c, d}},
		{"b changed, e new", []auction.Listing{a, b2, c, d, e}},
		{"a bid on, b gone", []auction.Listing{a2, c, d, e}},
		{"house empty", nil},
		{"a reappears", []auction.Listing{a2}},
	}
	ids := make([]int64, len(snapshots))
	for i, s := range snapshots {
		ids[i] = ingestSnapshot(t, raw, key, base.Add(time.Duration(i)*time.Hour), s.listings)
	}
	// Rebuild after all writes, so later snapshots can't have damaged earlier ones.
	for i, s := range snapshots {
		assertSnapshot(t, s.name, rebuild(t, owner, key, ids[i]), s.listings)
	}

	// c never changed: its extra went through jsonb and back without
	// looking different, so it still has exactly one version.
	var versions int
	if err := owner.QueryRow(context.Background(), `SELECT count(*) FROM raw.listing_versions WHERE listing_id = 3`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if versions != 1 {
		t.Errorf("unchanged listing 3 has %d versions, want 1", versions)
	}
}

func TestSnapshotListingsSkipsOldDays(t *testing.T) {
	raw, owner, base := newRaw(t)
	if _, err := raw.EnsurePartitions(t.Context(), base, 5); err != nil {
		t.Fatal(err)
	}
	key := houseKey(t, raw, 114, base)
	old := auction.Listing{ID: 1, ItemID: 2589, Quantity: 1, Buyout: p64(1), TimeLeft: 4}
	recent := auction.Listing{ID: 2, ItemID: 2589, Quantity: 1, Buyout: p64(1), TimeLeft: 4}

	ingestSnapshot(t, raw, key, base, []auction.Listing{old})
	in := ingestSnapshot(t, raw, key, base.Add(30*time.Hour), []auction.Listing{old, recent})
	past := ingestSnapshot(t, raw, key, base.Add(31*time.Hour), []auction.Listing{old, recent})
	newest := ingestSnapshot(t, raw, key, base.Add(32*time.Hour), []auction.Listing{old, recent})

	assertSnapshot(t, "30 h", rebuild(t, owner, key, in), []auction.Listing{old, recent})
	assertSnapshot(t, "31 h", rebuild(t, owner, key, past), []auction.Listing{recent})
	assertSnapshot(t, "newest", rebuild(t, owner, key, newest), []auction.Listing{old, recent}) // reads what's open, whatever its age
}

func TestSaveSnapshotNotifiesOnCommit(t *testing.T) {
	raw, owner, base := newRaw(t)
	key := houseKey(t, raw, 114, base)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := owner.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN snapshot_ingested"); err != nil {
		t.Fatal(err)
	}
	id := ingestSnapshot(t, raw, key, base, []auction.Listing{{ID: 1, ItemID: 2, Quantity: 1, TimeLeft: 1}})
	n, err := conn.Conn().WaitForNotification(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n.Payload != strconv.FormatInt(id, 10) {
		t.Errorf("payload %q, want snapshot id %d", n.Payload, id)
	}
}

func TestSaveSnapshotIsAtomic(t *testing.T) {
	raw, owner, base := newRaw(t)
	key := houseKey(t, raw, 114, base)
	ctx := context.Background()

	// Closing a listing that has no open version means raw and the diff
	// disagree: nothing may be written.
	_, err := raw.SaveSnapshot(ctx, store.SnapshotWrite{
		HouseKey: key, Kind: auction.KindRegular, ViaRuleset: 2, FetchedAt: base, RowCount: 1, SHA256: []byte{1},
		Status: auction.StatusOK, Changes: auction.Changes{
			Insert: []auction.Listing{{ID: 1, ItemID: 2, Quantity: 1, TimeLeft: 1}},
			Close:  []int64{999},
		},
	})
	if err == nil {
		t.Fatal("want error")
	}
	var snapshots, versions int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM raw.snapshots), (SELECT count(*) FROM raw.listing_versions)`).Scan(&snapshots, &versions); err != nil {
		t.Fatal(err)
	}
	if snapshots != 0 || versions != 0 {
		t.Errorf("%d snapshots and %d versions left after a failed save, want none", snapshots, versions)
	}
}

func TestUpsertHouse(t *testing.T) {
	raw, owner, base := newRaw(t)
	ctx := context.Background()
	first := houseKey(t, raw, 114, base)
	again, err := raw.UpsertHouse(ctx, auction.House{HouseID: 114, HouseName: "Alliance Auction House"}, base.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Errorf("house key changed from %d to %d", first, again)
	}
	other := houseKey(t, raw, 117, base)
	if other == first {
		t.Error("two houses share a key")
	}

	var name, faction string
	var firstSeen, lastSeen time.Time
	if err := owner.QueryRow(ctx, `SELECT api_name, faction, first_seen, last_seen FROM raw.houses WHERE house_id = 114`).
		Scan(&name, &faction, &firstSeen, &lastSeen); err != nil {
		t.Fatal(err)
	}
	if name != "Alliance Auction House" || faction != "Alliance" || !firstSeen.Equal(base) || !lastSeen.Equal(base.Add(time.Hour)) {
		t.Errorf("house = %q %q first %v last %v", name, faction, firstSeen, lastSeen)
	}
}

func TestUpsertRuleset(t *testing.T) {
	raw, owner, base := newRaw(t)
	ctx := context.Background()
	for _, name := range []string{"Normal", "Normal (renamed)"} {
		if err := raw.UpsertRuleset(ctx, 2, name, base); err != nil {
			t.Fatal(err)
		}
	}
	var name string
	if err := owner.QueryRow(ctx, `SELECT name FROM raw.rulesets WHERE ruleset_id = 2`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Normal (renamed)" {
		t.Errorf("name = %q", name)
	}
	if err := raw.UpsertRuleset(ctx, 40000, "", base); err == nil {
		t.Error("ruleset id beyond smallint: want error")
	}
}

func TestRecentRowCounts(t *testing.T) {
	raw, _, base := newRaw(t)
	key := houseKey(t, raw, 114, base)
	ctx := context.Background()
	for i, s := range []struct {
		rows   int
		status string
	}{{10, auction.StatusOK}, {20, auction.StatusOK}, {1, auction.StatusSuspect}, {30, auction.StatusOK}} {
		_, err := raw.SaveSnapshot(ctx, store.SnapshotWrite{
			HouseKey: key, Kind: auction.KindRegular, ViaRuleset: 2, FetchedAt: base.Add(time.Duration(i) * time.Hour),
			RowCount: s.rows, SHA256: []byte{1}, Status: s.status,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := raw.RecentRowCounts(ctx, key, auction.KindRegular, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{30, 1, 20}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v (newest first, suspect included)", got, want)
	}
	if other, _ := raw.RecentRowCounts(ctx, key, auction.KindCommodity, 5); len(other) != 0 {
		t.Errorf("commodities got %v, want none", other)
	}
}

func TestLatestLastModified(t *testing.T) {
	raw, _, base := newRaw(t)
	key := houseKey(t, raw, 114, base)
	ctx := context.Background()

	got, err := raw.LatestLastModified(ctx, key, auction.KindRegular)
	if err != nil || !got.IsZero() {
		t.Fatalf("never fetched: got %v, %v; want zero time", got, err)
	}
	for i, lm := range []time.Time{base, {}, base.Add(time.Hour)} { // {} = no header
		_, err := raw.SaveSnapshot(ctx, store.SnapshotWrite{
			HouseKey: key, Kind: auction.KindRegular, ViaRuleset: 2, FetchedAt: base.Add(time.Duration(i) * time.Minute),
			LastModified: lm, SHA256: []byte{1}, Status: auction.StatusEmpty,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err = raw.LatestLastModified(ctx, key, auction.KindRegular)
	if err != nil || !got.Equal(base.Add(time.Hour)) {
		t.Errorf("got %v, %v; want %v", got, err, base.Add(time.Hour))
	}
}

func TestLatestLastModifiedReturnsQueryErrors(t *testing.T) {
	raw, _, at := newRaw(t)
	key := houseKey(t, raw, 114, at)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := raw.LatestLastModified(ctx, key, auction.KindRegular); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

// The scraper role can run its own maintenance.
func TestRawMaintenanceAsScraper(t *testing.T) {
	raw, _, _ := newRaw(t)
	if _, err := raw.ApplyRetention(context.Background()); err != nil {
		t.Errorf("ApplyRetention as scraper: %v", err)
	}
}

func TestRawLockIsPerRegion(t *testing.T) {
	us, owner, _ := newRaw(t)
	eu := store.NewRaw(storetest.AsRole(t, owner, store.RoleScraper), "eu")
	ctx := context.Background()
	unlock, err := us.Lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := us.Lock(ctx); !errors.Is(err, store.ErrLocked) {
		t.Errorf("second us lock: err = %v, want ErrLocked", err)
	}
	unlockEU, err := eu.Lock(ctx)
	if err != nil {
		t.Fatalf("eu lock while us is held: %v", err)
	}
	unlockEU()
}
