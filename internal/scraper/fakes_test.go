package scraper

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// fakeAPI serves canned responses per path, in order; the last one repeats.
type fakeAPI struct {
	mu         sync.Mutex
	houses     []auction.House
	responses  map[string][]*blizzard.Response
	err        error
	rulesets   []blizzard.Ruleset
	rulesetErr error
	gets       []time.Time // If-Modified-Since of each Get
}

func (f *fakeAPI) Region() string           { return "us" }
func (f *fakeAPI) DynamicNamespace() string { return "dynamic-forever-us" }

func (f *fakeAPI) AuctionHouses(context.Context, blizzard.Entry) ([]auction.House, error) {
	return f.houses, f.err
}

func (f *fakeAPI) Rulesets(context.Context) ([]blizzard.Entry, error) {
	var out []blizzard.Entry
	for _, rs := range f.rulesets {
		out = append(out, blizzard.Entry{ID: rs.ID})
	}
	return out, f.rulesetErr
}

// Ruleset fails for one without a name.
func (f *fakeAPI) Ruleset(_ context.Context, id int64) (blizzard.Ruleset, error) {
	for _, rs := range f.rulesets {
		if rs.ID == id && rs.Name != "" {
			return rs, nil
		}
	}
	return blizzard.Ruleset{}, fmt.Errorf("no ruleset %d", id)
}

func (f *fakeAPI) Get(_ context.Context, path, _ string, ims time.Time) (*blizzard.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets = append(f.gets, ims)
	if f.err != nil {
		return nil, f.err
	}
	rs := f.responses[path]
	if len(rs) == 0 {
		return &blizzard.Response{URL: path, Status: http.StatusNotFound}, nil
	}
	r := rs[0]
	if len(rs) > 1 {
		f.responses[path] = rs[1:]
	}
	return r, nil
}

func ok(body string, lm time.Time) *blizzard.Response {
	return &blizzard.Response{Status: http.StatusOK, Body: []byte(body), LastModified: lm}
}

func notModified() *blizzard.Response { return &blizzard.Response{Status: http.StatusNotModified} }

// fakeStore keeps snapshots and open listings in memory, applying changes
// the way store.Raw does.
type fakeStore struct {
	mu         sync.Mutex
	houses     map[int64]int16
	open       map[string]map[int64]auction.Listing // by house key and kind
	snapshots  []store.SnapshotWrite
	rulesets   []string
	partitions int
	retention  int
	saveErr    error
	retainErr  error
}

func newFakeStore() *fakeStore {
	return &fakeStore{houses: map[int64]int16{}, open: map[string]map[int64]auction.Listing{}}
}

func openKey(key int16, kind auction.Kind) string { return fmt.Sprint(key, kind) }

func (f *fakeStore) UpsertRuleset(_ context.Context, id int64, name, status string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rulesets = append(f.rulesets, fmt.Sprint(id, " ", name, " ", status))
	return nil
}

func (f *fakeStore) UpsertHouse(_ context.Context, h auction.House, _ time.Time) (int16, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k, ok := f.houses[h.HouseID]; ok {
		return k, nil
	}
	f.houses[h.HouseID] = int16(len(f.houses) + 1)
	return f.houses[h.HouseID], nil
}

func (f *fakeStore) OpenListings(_ context.Context, key int16, kind auction.Kind) (map[int64]auction.Listing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[int64]auction.Listing{}
	for id, l := range f.open[openKey(key, kind)] {
		out[id] = l
	}
	return out, nil
}

func (f *fakeStore) RecentRowCounts(_ context.Context, key int16, kind auction.Kind, n int) ([]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int
	for i := len(f.snapshots) - 1; i >= 0 && len(out) < n; i-- {
		s := f.snapshots[i]
		if s.HouseKey == key && s.Kind == kind {
			out = append(out, s.RowCount)
		}
	}
	return out, nil
}

func (f *fakeStore) LatestLastModified(_ context.Context, key int16, kind auction.Kind) (time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var latest time.Time
	for _, s := range f.snapshots {
		if s.HouseKey == key && s.Kind == kind && s.LastModified.After(latest) {
			latest = s.LastModified
		}
	}
	return latest, nil
}

func (f *fakeStore) SaveSnapshot(_ context.Context, s store.SnapshotWrite) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return 0, f.saveErr
	}
	k := openKey(s.HouseKey, s.Kind)
	if f.open[k] == nil {
		f.open[k] = map[int64]auction.Listing{}
	}
	for _, id := range s.Changes.Close {
		delete(f.open[k], id)
	}
	for _, l := range s.Changes.Insert {
		f.open[k][l.ID] = l
	}
	f.snapshots = append(f.snapshots, s)
	return int64(len(f.snapshots)), nil
}

func (f *fakeStore) EnsurePartitions(context.Context, time.Time, int) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.partitions++
	return nil, nil
}

func (f *fakeStore) ApplyRetention(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retention++
	return nil, f.retainErr
}

func (f *fakeStore) snapshotCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.snapshots)
}

// newTestScraper wires a scraper to fakes. The clock starts at now and moves
// only when the scraper sleeps.
func newTestScraper(t *testing.T, api *fakeAPI, st *fakeStore, now time.Time) *Scraper {
	t.Helper()
	s := New(api, st, Config{Payloads: Payloads{Dir: t.TempDir()}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var mu sync.Mutex
	s.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	s.sleep = func(ctx context.Context, d time.Duration) bool {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(d)
		return ctx.Err() == nil
	}
	return s
}

var house114 = auction.House{RulesetID: 2, HouseID: 114, HouseName: "Horde Auction House"}

var regular114 = target{house: house114, key: 1, kind: auction.KindRegular}

const (
	docTwo   = `{"auctions":[{"id":1,"item":{"id":2589},"quantity":5,"buyout":500,"time_left":"LONG"},{"id":2,"item":{"id":2592},"quantity":1,"buyout":90,"time_left":"SHORT"}]}`
	docOne   = `{"auctions":[{"id":1,"item":{"id":2589},"quantity":3,"buyout":300,"time_left":"LONG"}]}`
	docEmpty = `{"_links":{}}`
)

// snapshotAt is a stored snapshot of t whose update is stamped lm.
func snapshotAt(t target, lm time.Time) store.SnapshotWrite {
	return store.SnapshotWrite{HouseKey: t.key, Kind: t.kind, LastModified: lm, Status: auction.StatusOK}
}
