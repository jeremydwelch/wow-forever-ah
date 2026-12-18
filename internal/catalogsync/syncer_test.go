package catalogsync

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestConfigDefaults(t *testing.T) {
	want := Config{MissingRetry: 7 * 24 * time.Hour, Batch: 1000, Pace: 250 * time.Millisecond}
	if c := (Config{}).withDefaults(); c != want {
		t.Errorf("defaults = %+v", c)
	}
	if c := (Config{Batch: 5, Pace: time.Second}).withDefaults(); c.Batch != 5 || c.Pace != time.Second {
		t.Errorf("set values overridden: %+v", c)
	}
}

// Sync end to end against fakes: the build is recorded, recipes walked,
// and items fetched, including the reagents the recipes brought in. A
// second run on the same build has nothing to do.
func TestSync(t *testing.T) {
	api := firstAid()
	api.items = map[string]*blizzard.ItemDoc{itemKey(forever, 2589): itemDoc(2589, "Linen Cloth")}
	st := newFakeStore(2589)
	clock := t0
	s := newTestSyncer(api, st, t0)
	s.now = func() time.Time { clock = clock.Add(time.Second); return clock }

	sum, err := s.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sum.Build != build1 || !sum.NewBuild || !sum.RecipesWalked || sum.RecipesSaved != 2 {
		t.Errorf("summary = %+v", sum)
	}
	// 2589 is on the AH and a reagent; 1251 and 2581 are crafted (404 here).
	if sum.ItemsFound[forever] != 1 || sum.ItemsMissing != 2 || sum.Took <= 0 {
		t.Errorf("items in summary = %+v", sum)
	}

	again, err := s.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again.NewBuild || again.RecipesWalked || again.ItemsFetched() != 0 {
		t.Errorf("second run did work: %+v", again)
	}
}

func TestSyncReturnsSummaryOnError(t *testing.T) {
	api := firstAid()
	api.recipeErr = map[int64]error{1839: errors.New("down")}
	sum, err := newTestSyncer(api, newFakeStore(), t0).Sync(context.Background())
	if err == nil || sum.Build != build1 || sum.RecipesSaved != 1 {
		t.Errorf("got %+v, %v; want the work done before the error", sum, err)
	}
}

func TestSummaryPrint(t *testing.T) {
	sum := Summary{Build: build2, PreviousBuild: build1, NewBuild: true, RecipesWalked: true, RecipesSaved: 228,
		ItemsFound: map[string]int{forever: 10, classic: 3}, ItemsMissing: 2, Took: 90 * time.Second}
	var b bytes.Buffer
	sum.Print(&b, forever, classic)
	for _, want := range []string{"took 1m30s", "NEW, was " + build1, "228 saved", "15 fetched: 10 from static-forever-us, 3 from static-classic1x-us, 2 missing"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in:\n%s", want, b.String())
		}
	}
	quiet := Summary{Build: build1}
	if out := quiet.buildLine() + " / " + quiet.recipesLine(); out != build1+" (unchanged) / already synced for this build" {
		t.Errorf("quiet run: %q", out)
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
