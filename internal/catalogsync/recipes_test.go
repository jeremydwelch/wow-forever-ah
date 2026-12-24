package catalogsync

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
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
	if api.count("profession 2933") != 0 {
		t.Error("fetched the [DNT] profession")
	}
	if n := api.count("recipe 1838"); n != 1 {
		t.Errorf("recipe 1838 fetched %d times, want once", n)
	}
}

func TestSyncRecipesSkipsMissingAndBadDocuments(t *testing.T) {
	api := firstAid()
	delete(api.recipes, 1838) // 404
	api.recipes[1839].Reagents[0].Quantity = 1 << 20
	st := newFakeStore()
	s := newTestSyncer(api, st, t0)
	if err := s.syncRecipes(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.recipes) != 0 || len(st.tiers) != 1 || s.sum.RecipesSkipped != 2 {
		t.Errorf("saved %d recipes, %d tiers, skipped %d; want 0, 1, 2", len(st.recipes), len(st.tiers), s.sum.RecipesSkipped)
	}
}

func TestSyncRecipesLeavesOutUnusedReagents(t *testing.T) {
	api := firstAid()
	d := api.recipes[1838]
	d.Reagents = append(d.Reagents, blizzard.RecipeReagent{Reagent: blizzard.Ref{ID: 11082}, Quantity: 0})
	st := newFakeStore()
	if err := newTestSyncer(api, st, t0).syncRecipes(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []catalog.Reagent{{ItemID: 2589, Quantity: 1}}
	if got := st.recipes[1838].Reagents; !reflect.DeepEqual(got, want) {
		t.Errorf("reagents = %+v, want %+v", got, want)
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

// Recipes are walked once per build until maxAge; a failed walk is retried next
// run.
func TestSyncRecipesFor(t *testing.T) {
	api := firstAid()
	st := newFakeStore()
	st.builds = []string{build1}
	ctx := context.Background()

	api.recipeErr = map[int64]error{1839: errors.New("down")}
	s := newTestSyncer(api, st, t0)
	if err := s.syncRecipesFor(ctx, build1); err == nil || !st.synced[build1].IsZero() {
		t.Fatalf("failed walk: err %v, synced %v", err, st.synced[build1])
	}
	api.recipeErr = nil
	if err := s.syncRecipesFor(ctx, build1); err != nil || !st.synced[build1].Equal(t0) || !s.sum.RecipesWalked {
		t.Fatalf("retry: err %v, synced %v", err, st.synced[build1])
	}
	s.sum = Summary{}
	if err := s.syncRecipesFor(ctx, build1); err != nil || s.sum.RecipesWalked {
		t.Errorf("already synced: err %v, walked again %v", err, s.sum.RecipesWalked)
	}
	if n := api.count("professions"); n != 2 {
		t.Errorf("profession index fetched %d times, want 2", n)
	}
}

// An empty answer from the API must not delete every stored recipe.
func TestSyncRecipesForRejectsEmptyWalk(t *testing.T) {
	api := firstAid()
	api.recipes = nil
	st := newFakeStore()
	st.builds = []string{build1}
	if err := newTestSyncer(api, st, t0).syncRecipesFor(context.Background(), build1); err == nil || !st.synced[build1].IsZero() {
		t.Errorf("err = %v, synced %v; want an error and no sync", err, st.synced[build1])
	}
}
