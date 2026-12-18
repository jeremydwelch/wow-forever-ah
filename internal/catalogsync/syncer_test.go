package catalogsync

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestConfigDefaults(t *testing.T) {
	c := Config{}.withDefaults()
	want := Config{ItemsEvery: 10 * time.Minute, RecipesEvery: 24 * time.Hour, BuildEvery: time.Hour,
		RetryAfter: 10 * time.Minute, MissingRetry: 7 * 24 * time.Hour, Batch: 1000, MaxPerRun: 4000, Pace: 250 * time.Millisecond}
	if c != want {
		t.Errorf("defaults = %+v", c)
	}
	if c := (Config{Batch: 5, Pace: time.Second}).withDefaults(); c.Batch != 5 || c.Pace != time.Second {
		t.Errorf("set values overridden: %+v", c)
	}
}

func TestHealthy(t *testing.T) {
	s := newTestSyncer(&fakeAPI{}, newFakeStore(), t0)
	s.started = t0
	if !s.Healthy(t0.Add(80 * time.Minute)) {
		t.Error("unhealthy soon after start")
	}
	if s.Healthy(t0.Add(100 * time.Minute)) {
		t.Error("healthy with no good run for 100 minutes")
	}
	ctx := context.Background()
	_ = s.runJob(ctx, job{name: "ok", run: func(context.Context) error { return nil }}) // at t0
	_ = s.runJob(ctx, job{name: "bad", run: func(context.Context) error { return errors.New("x") }})
	if !s.Healthy(t0.Add(89*time.Minute)) || s.Healthy(t0.Add(91*time.Minute)) {
		t.Error("want healthy for 90 minutes after the last good run")
	}
}

func TestRunJobMetrics(t *testing.T) {
	s := newTestSyncer(&fakeAPI{}, newFakeStore(), t0)
	s.metrics = NewMetrics(prometheus.NewRegistry())
	ctx := context.Background()
	_ = s.runJob(ctx, job{name: "items", run: func(context.Context) error { return nil }})
	_ = s.runJob(ctx, job{name: "items", run: func(context.Context) error { return errors.New("x") }})
	if got := testutil.ToFloat64(s.metrics.runs.WithLabelValues("items", "ok")); got != 1 {
		t.Errorf("ok runs = %v", got)
	}
	if got := testutil.ToFloat64(s.metrics.runs.WithLabelValues("items", "error")); got != 1 {
		t.Errorf("error runs = %v", got)
	}
	if got := testutil.ToFloat64(s.metrics.lastSuccess.WithLabelValues("items")); got != float64(t0.Unix()) {
		t.Errorf("last success = %v", got)
	}
}

// loop runs a job at once, again when kicked, and retries a failure after
// RetryAfter rather than the full interval.
func TestLoop(t *testing.T) {
	s := newTestSyncer(&fakeAPI{}, newFakeStore(), t0)
	s.cfg.RetryAfter = time.Millisecond
	var runs atomic.Int32
	kick := make(chan struct{}, 1)
	j := job{name: "j", every: time.Hour, kick: kick, run: func(context.Context) error {
		if runs.Add(1) == 1 {
			return errors.New("first run fails")
		}
		return nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.loop(ctx, j); close(done) }()

	waitFor(t, func() bool { return runs.Load() == 2 }) // failed, then retried
	kick <- struct{}{}
	waitFor(t, func() bool { return runs.Load() == 3 })
	cancel()
	<-done
}

// Run end to end against fakes: the build is recorded, items fetched and
// recipes saved.
func TestRun(t *testing.T) {
	api := firstAid()
	api.items = map[string]*blizzard.ItemDoc{itemKey(forever, 2589): itemDoc(2589, "Linen Cloth")}
	st := newFakeStore(2589)
	s := newTestSyncer(api, st, t0)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if len(st.builds) != 1 || len(st.recipes) != 2 {
		t.Errorf("builds %v, %d recipes; want 1 build and 2 recipes", st.builds, len(st.recipes))
	}
	if _, ok := st.items[2589]; !ok {
		t.Error("item 2589 not fetched")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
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
