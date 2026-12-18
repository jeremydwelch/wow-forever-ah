package catalogsync

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func TestSyncRecipes(t *testing.T) {
	api := firstAid()
	st := newFakeStore()
	if err := newTestSyncer(api, st, t0).syncRecipes(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.professions) != 1 || len(st.tiers) != 1 || len(st.recipes) != 2 {
		t.Fatalf("saved %d professions, %d tiers, %d recipes; want 1, 1, 2", len(st.professions), len(st.tiers), len(st.recipes))
	}
	if r := st.recipes[1838]; r.Category != "Bandages" || r.SkillTierID != 2942 || r.Crafted.ItemID != 1251 {
		t.Errorf("recipe 1838 = %+v, want it under its first category", r)
	}
	if api.called(t, "profession 2933") {
		t.Error("fetched the [DNT] profession")
	}
	n := 0
	for _, c := range api.calls {
		if c == "recipe 1838" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("recipe 1838 fetched %d times, want once", n)
	}
}

func TestSyncRecipesSkipsMissingAndBadDocuments(t *testing.T) {
	api := firstAid()
	delete(api.recipes, 1838) // 404
	api.recipes[1839].Reagents[0].Quantity = 1 << 20
	st := newFakeStore()
	if err := newTestSyncer(api, st, t0).syncRecipes(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.recipes) != 0 || len(st.tiers) != 1 {
		t.Errorf("saved %d recipes, %d tiers; want 0 and 1", len(st.recipes), len(st.tiers))
	}
}

func TestSyncRecipesStopsOnOtherErrors(t *testing.T) {
	api := firstAid()
	api.recipeErr = map[int64]error{1838: &blizzard.StatusError{Status: http.StatusInternalServerError}}
	st := newFakeStore()
	err := newTestSyncer(api, st, t0).syncRecipes(context.Background())
	if err == nil || len(st.recipes) != 0 {
		t.Errorf("err = %v, %d recipes saved; want an error before any recipe", err, len(st.recipes))
	}

	st.err = errors.New("db down")
	if err := newTestSyncer(firstAid(), st, t0).syncRecipes(context.Background()); err == nil {
		t.Error("store error: want error")
	}
	if err := newTestSyncer(&fakeAPI{}, newFakeStore(), t0).syncRecipes(context.Background()); err == nil {
		t.Error("no profession index: want error")
	}
}
