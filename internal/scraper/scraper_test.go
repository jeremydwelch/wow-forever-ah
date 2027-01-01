package scraper

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestConfigDefaults(t *testing.T) {
	c := Config{}.withDefaults()
	if c.RulesetID != 2 || c.Concurrency != 3 || c.Patience != 15*time.Minute || c.Payloads.Keep != 7*24*time.Hour {
		t.Errorf("defaults = %+v", c)
	}
	if c := (Config{RulesetID: 3, Concurrency: 1}).withDefaults(); c.RulesetID != 3 || c.Concurrency != 1 {
		t.Errorf("set values overridden: %+v", c)
	}
}

func TestDiscover(t *testing.T) {
	api := &fakeAPI{houses: []auction.House{house114, {RulesetID: 2, HouseID: 117}}}
	st := newFakeStore()
	targets, err := newTestScraper(t, api, st, t0).discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 4 || len(st.houses) != 2 {
		t.Fatalf("got %d targets for %d houses, want 4 for 2", len(targets), len(st.houses))
	}
	if targets[0].kind != auction.KindRegular || targets[1].kind != auction.KindCommodity || targets[0].key != targets[1].key {
		t.Errorf("targets = %+v", targets)
	}
}

func TestDiscoverErrors(t *testing.T) {
	for name, api := range map[string]*fakeAPI{
		"no houses": {},
		"api error": {err: errors.New("down")},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := newTestScraper(t, api, newFakeStore(), t0).discover(context.Background()); err == nil {
				t.Error("want error")
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	hour := func(n int) time.Time { return t0.Add(time.Duration(n) * time.Hour) }
	tests := []struct {
		name      string
		stored    time.Time // newest update already stored; zero = none
		now       time.Time
		responses []*blizzard.Response // the last one repeats
		want      outcome
		polls     int
		snapshots int
	}{
		{"new update", t0, hour(1).Add(time.Minute), []*blizzard.Response{ok(docTwo, hour(1))}, updated, 1, 1},
		{"first run ever", time.Time{}, t0.Add(20 * time.Minute), []*blizzard.Response{ok(docTwo, t0)}, updated, 1, 1},
		{"a second run in the same hour", t0, t0.Add(5 * time.Minute), []*blizzard.Response{notModified()}, upToDate, 1, 0},
		{"a little late", t0, hour(1), []*blizzard.Response{notModified(), notModified(), ok(docTwo, hour(1).Add(90*time.Second))}, updated, 3, 1},
		{"never arrives", t0, hour(1), []*blizzard.Response{notModified()}, late, 16, 0},
		{"no update for 11 hours", t0, hour(11), []*blizzard.Response{notModified()}, late, 16, 0},
		{"no update for 12 hours", t0, hour(12), []*blizzard.Response{notModified()}, stale, 16, 0},
		// The run before was missed, and this hour's update isn't out yet.
		{"catches up, then waits", t0, hour(2), []*blizzard.Response{ok(docTwo, hour(1)), notModified(), ok(docOne, hour(2))}, updated, 3, 2},
		{"error, then fine", t0, hour(1), []*blizzard.Response{{Status: http.StatusBadGateway}, ok(docTwo, hour(1))}, updated, 2, 1},
		{"keeps failing", t0, hour(1), []*blizzard.Response{{Status: http.StatusBadGateway}}, failed, 4, 0},
		{"no Last-Modified header", time.Time{}, t0, []*blizzard.Response{ok(docTwo, time.Time{})}, updated, 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: tt.responses}}
			st := newFakeStore()
			if !tt.stored.IsZero() {
				st.snapshots = append(st.snapshots, snapshotAt(regular114, tt.stored))
			}
			before := st.snapshotCount()
			s := newTestScraper(t, api, st, tt.now)
			if got := s.update(context.Background(), regular114, tt.now.Add(15*time.Minute)); got != tt.want {
				t.Errorf("outcome %d, want %d", got, tt.want)
			}
			if len(api.gets) != tt.polls || !api.gets[0].Equal(tt.stored) {
				t.Errorf("polled %d times, first since %v; want %d, since %v", len(api.gets), api.gets[0], tt.polls, tt.stored)
			}
			if n := st.snapshotCount() - before; n != tt.snapshots {
				t.Errorf("stored %d snapshots, want %d", n, tt.snapshots)
			}
		})
	}
}

func TestUpdateStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := newTestScraper(t, &fakeAPI{responses: map[string][]*blizzard.Response{path114: {notModified()}}}, newFakeStore(), t0)
	if got := s.update(ctx, regular114, t0.Add(time.Hour)); got != failed {
		t.Errorf("outcome %d after cancel, want failed", got)
	}
}

// Run end to end against fakes: a second run in the same hour stores nothing.
func TestRun(t *testing.T) {
	commodities := blizzard.AuctionsPath(2, 114, auction.KindCommodity)
	api := &fakeAPI{
		houses: []auction.House{house114},
		responses: map[string][]*blizzard.Response{
			path114:     {ok(docTwo, t0), notModified()},
			commodities: {ok(docOne, t0), notModified()},
		},
	}
	st := newFakeStore()
	s := newTestScraper(t, api, st, t0.Add(time.Minute))
	sum, err := s.Run(context.Background())
	if err != nil || sum != (Summary{Updated: 2}) {
		t.Fatalf("first run: %+v, %v", sum, err)
	}
	if st.partitions != 1 || st.retention != 1 {
		t.Errorf("partitions ensured %d times, retention applied %d; want 1 and 1", st.partitions, st.retention)
	}
	sum, err = s.Run(context.Background())
	if err != nil || sum != (Summary{UpToDate: 2}) || st.snapshotCount() != 2 {
		t.Errorf("second run: %+v, %v, %d snapshots", sum, err, st.snapshotCount())
	}
}

// Old data is reported for the alert, without failing the run.
func TestRunReportsStaleHouses(t *testing.T) {
	commodities := blizzard.AuctionsPath(2, 114, auction.KindCommodity)
	now := t0.Add(12 * time.Hour)
	api := &fakeAPI{houses: []auction.House{house114}, responses: map[string][]*blizzard.Response{
		path114:     {notModified()},
		commodities: {ok(docOne, now)},
	}}
	st := newFakeStore()
	st.snapshots = append(st.snapshots, snapshotAt(regular114, t0))
	sum, err := newTestScraper(t, api, st, now).Run(context.Background())
	if err != nil || sum.Stale != 1 || sum.Updated != 1 || sum.Late != 0 {
		t.Errorf("%+v, %v; want 1 stale, 1 updated and no error", sum, err)
	}
	if got := sum.LogValue().String(); !strings.Contains(got, "stale=1") {
		t.Errorf("the alert reads the stale count from the log, got %s", got)
	}
}

// One failing endpoint fails the run, but the other is stored and cleanup runs.
func TestRunReportsFailures(t *testing.T) {
	api := &fakeAPI{houses: []auction.House{house114}, responses: map[string][]*blizzard.Response{path114: {ok(docTwo, t0)}}}
	st := newFakeStore()
	sum, err := newTestScraper(t, api, st, t0).Run(context.Background())
	if err == nil || sum.Updated != 1 || sum.Failed != 1 || st.snapshotCount() != 1 || st.retention != 1 {
		t.Errorf("%+v, err %v, %d snapshots, retention %d", sum, err, st.snapshotCount(), st.retention)
	}
}

func TestCleanUp(t *testing.T) {
	st := newFakeStore()
	st.retainErr = errors.New("db down")
	s := newTestScraper(t, &fakeAPI{}, st, t0)
	old := s.cfg.Payloads.Path("us", 114, auction.KindRegular, t0)
	if err := s.cfg.Payloads.Save(old, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(old, t0, t0.Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	s.cfg.Payloads.NoPrune = true
	if err := s.cleanUp(context.Background()); err == nil {
		t.Error("want the retention error")
	}
	if _, err := os.Stat(old); err != nil {
		t.Errorf("NoPrune: %v", err)
	}
	s.cfg.Payloads.NoPrune = false
	_ = s.cleanUp(context.Background())
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("old payload kept after a retention error: %v", err)
	}
}

// Rulesets are only names for people: a run stores what it can, and doesn't fail.
func TestRunSavesRulesets(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 20, 0, 0, time.UTC)
	for _, tt := range []struct {
		name string
		err  error
		want []string
	}{
		{"one fails", nil, []string{"2 Normal UP", "15 Roleplay PvP UP"}},
		{"no index", errors.New("down"), nil},
	} {
		api := &fakeAPI{
			houses: []auction.House{house114},
			responses: map[string][]*blizzard.Response{
				blizzard.AuctionsPath(2, 114, auction.KindRegular):   {ok(docOne, now.Add(-5*time.Minute))},
				blizzard.AuctionsPath(2, 114, auction.KindCommodity): {ok(docEmpty, now.Add(-5*time.Minute))},
			},
			rulesets:   []blizzard.Ruleset{{ID: 2, Name: "Normal", Status: "UP"}, {ID: 3}, {ID: 15, Name: "Roleplay PvP", Status: "UP"}},
			rulesetErr: tt.err,
		}
		st := newFakeStore()
		if _, err := newTestScraper(t, api, st, now).Run(context.Background()); err != nil {
			t.Errorf("%s: the run failed: %v", tt.name, err)
		}
		if !slices.Equal(st.rulesets, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, st.rulesets, tt.want)
		}
		if st.snapshotCount() != 2 {
			t.Errorf("%s: saved %d snapshots, want 2", tt.name, st.snapshotCount())
		}
	}
}
