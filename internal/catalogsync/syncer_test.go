package catalogsync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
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

// Weekly runs with every fourth one missed, against a real database. One
// recipe leaves the API halfway through.
func TestCatalogStaysUnder30Days(t *testing.T) {
	owner := storetest.New(t)
	api := firstAid()
	api.items = map[string]*blizzard.ItemDoc{itemKey(forever, 2589): itemDoc(2589, "Linen Cloth")}
	clock := t0
	s := newTestSyncer(api, newFakeStore(), t0)
	s.db = store.NewCatalog(storetest.AsRole(t, owner, store.RoleCatalog))
	s.now = func() time.Time { return clock }

	for week := range 20 {
		clock = t0.Add(time.Duration(week) * 7 * 24 * time.Hour)
		assertUnder30Days(t, owner, clock)
		if week == 10 {
			delete(api.recipes, 1839)
		}
		if week%4 == 3 {
			continue // missed
		}
		if _, err := s.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	var items, recipes, removed int
	if err := owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM catalog.items), count(*),
		count(*) FILTER (WHERE id = 1839) FROM catalog.recipes`).Scan(&items, &recipes, &removed); err != nil {
		t.Fatal(err)
	}
	if items != 1 || recipes != 1 || removed != 0 {
		t.Errorf("%d items, %d recipes, %d removed recipes; want 1, 1, 0", items, recipes, removed)
	}
}

func assertUnder30Days(t *testing.T, owner *pgxpool.Pool, now time.Time) {
	t.Helper()
	var old int
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM (
		SELECT fetched_at FROM catalog.items UNION ALL SELECT fetched_at FROM catalog.professions
		UNION ALL SELECT fetched_at FROM catalog.skill_tiers UNION ALL SELECT fetched_at FROM catalog.recipes
	) f WHERE fetched_at <= $1`, now.AddDate(0, 0, -30)).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old != 0 {
		t.Errorf("%s: %d rows are 30 days old", now.Format(time.DateOnly), old)
	}
}
