package scraper

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestConfigDefaults(t *testing.T) {
	c := Config{}.withDefaults()
	if c.RulesetID != 2 || c.Concurrency != 3 || c.Rediscover != 24*time.Hour || c.Maintenance != time.Hour || c.Payloads.Keep != 7*24*time.Hour {
		t.Errorf("defaults = %+v", c)
	}
	if c := (Config{RulesetID: 3, Concurrency: 1}).withDefaults(); c.RulesetID != 3 || c.Concurrency != 1 {
		t.Errorf("set values overridden: %+v", c)
	}
}

func TestDiscover(t *testing.T) {
	api := &fakeAPI{houses: []blizzard.House{house114, {RulesetID: 2, HouseID: 117}}}
	st := newFakeStore()
	targets, err := newTestScraper(t, api, st, t0).discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 4 || len(st.houses) != 2 {
		t.Fatalf("got %d targets for %d houses, want 4 for 2", len(targets), len(st.houses))
	}
	if targets[0].kind != blizzard.KindRegular || targets[1].kind != blizzard.KindCommodity || targets[0].key != targets[1].key {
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

func TestNextPoll(t *testing.T) {
	now := t0.Add(62 * time.Minute)
	s := newTestScraper(t, &fakeAPI{}, newFakeStore(), now)
	tests := []struct {
		name string
		r    pollResult
		err  error
		want time.Time
	}{
		{"changed", pollResult{changed: true, lastModified: now.Add(-2 * time.Minute)}, nil, now.Add(60 * time.Minute)},
		{"changed, no stamp", pollResult{changed: true}, nil, now.Add(5 * time.Minute)},
		{"not modified, a little late", pollResult{}, nil, now.Add(time.Minute)},
		{"error", pollResult{}, errors.New("x"), now.Add(5 * time.Minute)},
	}
	for _, tt := range tests {
		if got := s.nextPoll(tt.r, tt.err, t0); !got.Equal(tt.want) {
			t.Errorf("%s: got +%v, want +%v", tt.name, got.Sub(now), tt.want.Sub(now))
		}
	}
}

func TestHealthy(t *testing.T) {
	s := newTestScraper(t, &fakeAPI{}, newFakeStore(), t0)
	s.started = t0
	if !s.Healthy(t0.Add(10 * time.Minute)) {
		t.Error("unhealthy right after start")
	}
	if s.Healthy(t0.Add(20 * time.Minute)) {
		t.Error("healthy with no successful poll for 20 minutes")
	}
	s.record(regular114, pollResult{}, nil) // a successful 304 at t0
	s.now = func() time.Time { return t0.Add(20 * time.Minute) }
	s.record(regular114, pollResult{}, errors.New("x")) // failures don't count
	if !s.Healthy(t0.Add(14 * time.Minute)) {
		t.Error("unhealthy 14 minutes after a good poll")
	}
	if s.Healthy(t0.Add(16 * time.Minute)) {
		t.Error("healthy 16 minutes after the last good poll")
	}
}

func TestMetricsObserve(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	m.observe(regular114, pollResult{changed: true, status: "ok", inserted: 5, closed: 2}, nil, t0)
	m.observe(regular114, pollResult{}, nil, t0)
	m.observe(regular114, pollResult{}, errors.New("x"), t0)
	for name, tt := range map[string]struct {
		c    prometheus.Collector
		want float64
	}{
		"changed":      {m.polls.WithLabelValues("regular", resultChanged), 1},
		"not modified": {m.polls.WithLabelValues("regular", resultNotModified), 1},
		"error":        {m.polls.WithLabelValues("regular", resultError), 1},
		"snapshots":    {m.snapshots.WithLabelValues("regular", "ok"), 1},
		"inserted":     {m.versions.WithLabelValues("regular", "inserted"), 5},
		"closed":       {m.versions.WithLabelValues("regular", "closed"), 2},
		"last success": {m.lastSuccess.WithLabelValues("114", "regular"), float64(t0.Unix())},
	} {
		if got := testutil.ToFloat64(tt.c); got != tt.want {
			t.Errorf("%s = %v, want %v", name, got, tt.want)
		}
	}
}

// Run end to end against fakes: both endpoints of a house get one snapshot,
// the next poll is an hour away, and maintenance ran.
func TestRun(t *testing.T) {
	api := &fakeAPI{
		houses: []blizzard.House{house114},
		responses: map[string][]*blizzard.Response{
			blizzard.AuctionsPath(2, 114, blizzard.KindRegular):   {ok(docTwo, t0)},
			blizzard.AuctionsPath(2, 114, blizzard.KindCommodity): {ok(docOne, t0)},
		},
	}
	st := newFakeStore()
	s := newTestScraper(t, api, st, t0.Add(2*time.Minute))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if n := st.snapshotCount(); n != 2 {
		t.Errorf("%d snapshots, want 2", n)
	}
	if st.partitions == 0 || st.retention == 0 {
		t.Error("maintenance didn't run")
	}
}

// After a restart, the first poll is conditional on the newest stored update.
func TestWatchResumesFromStoredLastModified(t *testing.T) {
	api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {notModified()}}}
	st := newFakeStore()
	st.snapshots = append(st.snapshots, snapshotAt(regular114, t0))
	s := newTestScraper(t, api, st, t0.Add(time.Hour))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	s.watch(ctx, regular114)
	if len(api.gets) == 0 || !api.gets[0].Equal(t0) {
		t.Errorf("first If-Modified-Since = %v, want %v", api.gets, t0)
	}
}

func TestSleep(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	if !sleep(ctx, 0) || !sleep(ctx, time.Millisecond) {
		t.Error("live context: want true")
	}
	cancel()
	if sleep(ctx, time.Hour) || sleep(ctx, 0) {
		t.Error("cancelled context: want false")
	}
}
