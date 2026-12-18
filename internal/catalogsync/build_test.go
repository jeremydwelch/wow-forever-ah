package catalogsync

import (
	"context"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestCheckBuild(t *testing.T) {
	api := firstAid()
	st := newFakeStore()
	ctx := context.Background()
	tests := []struct {
		name      string
		build     string
		wantNew   bool
		wantPrev  string
		wantCount int
	}{
		{"first build", build1, true, "", 1},
		{"same build", build1, false, "", 1},
		{"game update", build2, true, build1, 2},
	}
	for _, tt := range tests {
		api.index.Doc = docAt(tt.build)
		s := newTestSyncer(api, st, t0)
		got, err := s.checkBuild(ctx)
		if err != nil || got != tt.build || len(st.builds) != tt.wantCount {
			t.Fatalf("%s: got %q, %v; builds %v", tt.name, got, err, st.builds)
		}
		if s.sum.NewBuild != tt.wantNew || s.sum.PreviousBuild != tt.wantPrev {
			t.Errorf("%s: summary %+v", tt.name, s.sum)
		}
	}
}

func TestCheckBuildErrors(t *testing.T) {
	unversioned := firstAid()
	unversioned.index.Doc = blizzard.Doc{}
	for name, api := range map[string]*fakeAPI{"no index": {}, "unversioned links": unversioned} {
		if _, err := newTestSyncer(api, newFakeStore(), t0).checkBuild(context.Background()); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
