package catalogsync

import (
	"context"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// kicked reports whether a recipe refresh is pending, consuming it.
func kicked(s *Syncer) bool {
	select {
	case <-s.refreshRecipes:
		return true
	default:
		return false
	}
}

func TestCheckBuild(t *testing.T) {
	api := firstAid()
	st := newFakeStore()
	s := newTestSyncer(api, st, t0)
	s.metrics = NewMetrics(prometheus.NewRegistry())
	ctx := context.Background()

	// First build ever: recorded, nothing to refresh.
	if err := s.checkBuild(ctx); err != nil || len(st.builds) != 1 || kicked(s) {
		t.Fatalf("first: err %v, builds %v, kicked %v", err, st.builds, kicked(s))
	}
	// Same build again: nothing happens.
	if err := s.checkBuild(ctx); err != nil || len(st.builds) != 1 || kicked(s) {
		t.Fatalf("same: err %v, builds %v", err, st.builds)
	}
	// A game update: recorded, recipes refresh, counted.
	api.index.Doc = docAt(build2)
	if err := s.checkBuild(ctx); err != nil || len(st.builds) != 2 || !kicked(s) {
		t.Fatalf("new: err %v, builds %v", err, st.builds)
	}
	if got := testutil.ToFloat64(s.metrics.buildChanges); got != 1 {
		t.Errorf("build changes = %v, want 1", got)
	}
}

func TestCheckBuildKickDoesNotBlock(t *testing.T) {
	s := newTestSyncer(firstAid(), newFakeStore(), t0)
	s.onNewBuild(build1, build2)
	s.onNewBuild(build1, build2) // one refresh already pending
	if !kicked(s) || kicked(s) {
		t.Error("want exactly one pending refresh")
	}
}

func TestCheckBuildErrors(t *testing.T) {
	unversioned := firstAid()
	unversioned.index.Doc = blizzard.Doc{}
	for name, api := range map[string]*fakeAPI{"no index": {}, "unversioned links": unversioned} {
		if err := newTestSyncer(api, newFakeStore(), t0).checkBuild(context.Background()); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
