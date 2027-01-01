package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

// newCatalog returns catalog access acting as ah_catalog, the owner pool,
// and a base time.
func newCatalog(t *testing.T) (*store.Catalog, *pgxpool.Pool, time.Time) {
	t.Helper()
	owner := storetest.New(t)
	return store.NewCatalog(storetest.AsRole(t, owner, store.RoleCatalog)), owner, time.Now().UTC().Truncate(time.Second)
}

func item(id int32) catalog.Item {
	return catalog.Item{ID: id, Name: "Linen Cloth", Quality: "COMMON", ClassID: 7, Class: "Trade Goods",
		SubclassID: 5, Subclass: "Cloth", ItemLevel: 5, Stackable: true, SellPrice: 13, PurchasePrice: 55,
		PurchaseQuantity: 1, Preview: json.RawMessage(`{}`), Namespace: "static-forever-us", Build: "1.60.1_70399"}
}

// saveTier stores profession 129 and its skill tier 2942.
func saveTier(t *testing.T, c *store.Catalog, at time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := c.SaveProfession(ctx, catalog.Profession{ID: 129, Name: "First Aid", Type: "SECONDARY", Build: "b"}, at); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveSkillTier(ctx, catalog.SkillTier{ID: 2942, ProfessionID: 129, Name: "First Aid", MinSkill: 1, MaxSkill: 300, Build: "b"}, at); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestUnknownItemIDs(t *testing.T) {
	c, owner, base := newCatalog(t)
	ctx := context.Background()

	// AH: items 30 and 10 open; item 60 sold before the latest snapshot.
	raw := store.NewRaw(storetest.AsRole(t, owner, store.RoleScraper), "us")
	if _, err := raw.EnsurePartitions(ctx, base, 2); err != nil {
		t.Fatal(err)
	}
	key := houseKey(t, raw, 114, base)
	ingestSnapshot(t, raw, key, base, []auction.Listing{
		{ID: 1, ItemID: 30, Quantity: 1, TimeLeft: 3}, {ID: 2, ItemID: 10, Quantity: 1, TimeLeft: 3}, {ID: 3, ItemID: 60, Quantity: 1, TimeLeft: 3},
	})
	ingestSnapshot(t, raw, key, base.Add(time.Hour), []auction.Listing{
		{ID: 1, ItemID: 30, Quantity: 1, TimeLeft: 3}, {ID: 2, ItemID: 10, Quantity: 1, TimeLeft: 3},
	})

	// Recipes: reagent 40, crafts 50; an enchant crafts nothing.
	saveTier(t, c, base)
	if err := c.SaveRecipe(ctx, catalog.Recipe{ID: 1, SkillTierID: 2942, Category: "Bandages", Name: "Bandage", Build: "b",
		Crafted: &catalog.Crafted{ItemID: 50, Min: 1, Max: 1}, Reagents: []catalog.Reagent{{ItemID: 40, Quantity: 2}}}, base); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveRecipe(ctx, catalog.Recipe{ID: 2, SkillTierID: 2942, Category: "Enchants", Name: "Enchant", Build: "b"}, base); err != nil {
		t.Fatal(err)
	}

	// Thistle Tea, which items 7678 and 18160 teach. Recipes that aren't stored don't count.
	if err := c.SaveRecipe(ctx, catalog.Recipe{ID: 5149, SkillTierID: 2942, Category: "Teas", Name: "Thistle Tea", Build: "b"}, base); err != nil {
		t.Fatal(err)
	}

	// Known already: 30 stored, 40 known missing.
	if err := c.SaveItem(ctx, item(30), base); err != nil {
		t.Fatal(err)
	}
	if err := c.MarkMissing(ctx, 40, base, base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	got, err := c.UnknownItemIDs(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int32{10, 50, 7678, 18160}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, _ := c.UnknownItemIDs(ctx, 1); !reflect.DeepEqual(got, []int32{10}) {
		t.Errorf("max 1: got %v, want [10]", got)
	}
}

func TestSaveItemUpsertsAndClearsMissing(t *testing.T) {
	c, owner, base := newCatalog(t)
	ctx := context.Background()
	if err := c.MarkMissing(ctx, 2589, base, base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	it := item(2589)
	if err := c.SaveItem(ctx, it, base); err != nil {
		t.Fatal(err)
	}
	it.Name, it.IconURL = "Linen Cloth (renamed)", "https://render/icon.jpg"
	if err := c.SaveItem(ctx, it, base.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM catalog.missing_items`); n != 0 {
		t.Errorf("%d missing items left, want 0", n)
	}
	var name, icon string
	if err := owner.QueryRow(ctx, `SELECT name, icon_url FROM catalog.items WHERE id = 2589`).Scan(&name, &icon); err != nil {
		t.Fatal(err)
	}
	if name != it.Name || icon != it.IconURL {
		t.Errorf("stored %q %q, want the update", name, icon)
	}
}

func TestMarkMissingDeletesStoredItem(t *testing.T) {
	c, owner, base := newCatalog(t)
	ctx := context.Background()
	if err := c.SaveItem(ctx, item(2589), base); err != nil {
		t.Fatal(err)
	}
	if err := c.MarkMissing(ctx, 2589, base, base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM catalog.items`); n != 0 {
		t.Errorf("%d items left, want 0", n)
	}
	if n := count(t, owner, `SELECT count(*) FROM catalog.missing_items WHERE id = 2589`); n != 1 {
		t.Errorf("item not marked missing")
	}
}

func TestStaleItemIDs(t *testing.T) {
	c, _, base := newCatalog(t)
	ctx := context.Background()
	for id, at := range map[int32]time.Time{3: base, 1: base, 2: base.Add(2 * time.Hour)} {
		if err := c.SaveItem(ctx, item(id), at); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := c.StaleItemIDs(ctx, base, 10); err != nil || len(got) != 0 {
		t.Fatalf("no builds: got %v, %v; want none", got, err)
	}
	if _, err := c.RecordBuild(ctx, "1.61.0_71000", base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := c.StaleItemIDs(ctx, base, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int32{1, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (fetched before the build, lowest first)", got, want)
	}
	if got, _ := c.StaleItemIDs(ctx, base, 1); !reflect.DeepEqual(got, []int32{1}) {
		t.Errorf("max 1: got %v", got)
	}
	if got, _ := c.StaleItemIDs(ctx, base.Add(3*time.Hour), 10); !reflect.DeepEqual(got, []int32{1, 2, 3}) {
		t.Errorf("past the age limit: got %v, want all", got)
	}
}

func TestStaleItemIDsWithoutPreview(t *testing.T) {
	c, owner, base := newCatalog(t)
	ctx := context.Background()
	for _, id := range []int32{1, 2} {
		if err := c.SaveItem(ctx, item(id), base); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := owner.Exec(ctx, `UPDATE catalog.items SET preview = NULL WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	if got, err := c.StaleItemIDs(ctx, base, 10); err != nil || !reflect.DeepEqual(got, []int32{2}) {
		t.Fatalf("got %v, %v; want [2]", got, err)
	}
	if err := c.SaveItem(ctx, item(2), base); err != nil {
		t.Fatal(err)
	}
	if got, err := c.StaleItemIDs(ctx, base, 10); err != nil || len(got) != 0 {
		t.Errorf("after a refetch: got %v, %v; want none", got, err)
	}
}

func TestMissingItemsDue(t *testing.T) {
	c, _, base := newCatalog(t)
	ctx := context.Background()
	for id, retry := range map[int32]time.Duration{1: 2 * time.Hour, 2: -time.Hour, 3: 0, 4: -2 * time.Hour} {
		if err := c.MarkMissing(ctx, id, base, base.Add(retry)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.MissingItemsDue(ctx, base, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int32{4, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (due now or earlier, oldest retry first)", got, want)
	}
	if got, _ := c.MissingItemsDue(ctx, base, 1); !reflect.DeepEqual(got, []int32{4}) {
		t.Errorf("max 1: got %v", got)
	}
}

func TestBuilds(t *testing.T) {
	c, _, base := newCatalog(t)
	ctx := context.Background()
	if b, err := c.LatestBuild(ctx); err != nil || b != "" {
		t.Fatalf("no builds: got %q, %v", b, err)
	}
	for i, tt := range []struct {
		build string
		isNew bool
	}{{"1.60.1_70399", true}, {"1.60.1_70399", false}, {"1.61.0_71000", true}} {
		isNew, err := c.RecordBuild(ctx, tt.build, base.Add(time.Duration(i)*time.Hour))
		if err != nil || isNew != tt.isNew {
			t.Errorf("RecordBuild(%q) #%d = %v, %v; want %v", tt.build, i, isNew, err, tt.isNew)
		}
	}
	if b, _ := c.LatestBuild(ctx); b != "1.61.0_71000" {
		t.Errorf("latest = %q", b)
	}
}

func TestRecipesSyncedAt(t *testing.T) {
	c, _, base := newCatalog(t)
	ctx := context.Background()
	if at, err := c.RecipesSyncedAt(ctx, "1.60.1_70399"); err != nil || !at.IsZero() {
		t.Fatalf("unrecorded build: got %v, %v", at, err)
	}
	if err := c.MarkRecipesSynced(ctx, "1.60.1_70399", base); err == nil {
		t.Error("marking an unrecorded build: want error")
	}
	if _, err := c.RecordBuild(ctx, "1.60.1_70399", base); err != nil {
		t.Fatal(err)
	}
	if at, err := c.RecipesSyncedAt(ctx, "1.60.1_70399"); err != nil || !at.IsZero() {
		t.Error("synced before marking")
	}
	if err := c.MarkRecipesSynced(ctx, "1.60.1_70399", base); err != nil {
		t.Fatal(err)
	}
	if at, err := c.RecipesSyncedAt(ctx, "1.60.1_70399"); err != nil || !at.Equal(base) {
		t.Errorf("after marking: got %v, %v", at, err)
	}
}

func TestLock(t *testing.T) {
	c, _, _ := newCatalog(t)
	ctx := context.Background()
	unlock, err := c.Lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Lock(ctx); !errors.Is(err, store.ErrLocked) {
		t.Errorf("second lock: err = %v, want ErrLocked", err)
	}
	unlock()
	again, err := c.Lock(ctx)
	if err != nil {
		t.Fatalf("after unlock: %v", err)
	}
	again()
}

func TestSaveRecipeReplacesReagents(t *testing.T) {
	c, owner, base := newCatalog(t)
	ctx := context.Background()
	saveTier(t, c, base)
	r := catalog.Recipe{ID: 1838, SkillTierID: 2942, Category: "Bandages", Name: "Linen Bandage", Build: "b",
		Crafted: &catalog.Crafted{ItemID: 1251, Min: 1, Max: 1}, Reagents: []catalog.Reagent{{ItemID: 2589, Quantity: 1}, {ItemID: 2320, Quantity: 2}}}
	if err := c.SaveRecipe(ctx, r, base); err != nil {
		t.Fatal(err)
	}
	r.Reagents = []catalog.Reagent{{ItemID: 2320, Quantity: 3}, {ItemID: 4306, Quantity: 1}}
	if err := c.SaveRecipe(ctx, r, base); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM catalog.recipe_reagents WHERE recipe_id = 1838 AND item_id IN (2320, 4306)`); n != 2 {
		t.Errorf("reagents not replaced: %d of the new ones", n)
	}
	if n := count(t, owner, `SELECT count(*) FROM catalog.recipe_reagents`); n != 2 {
		t.Errorf("%d reagent rows, want 2", n)
	}
	if n := count(t, owner, `SELECT quantity FROM catalog.recipe_reagents WHERE item_id = 2320`); n != 3 {
		t.Errorf("quantity %d, want 3", n)
	}
}

func TestSaveRecipeWithoutCraftedItem(t *testing.T) {
	c, owner, base := newCatalog(t)
	saveTier(t, c, base)
	if err := c.SaveRecipe(context.Background(), catalog.Recipe{ID: 7, SkillTierID: 2942, Category: "Enchants", Name: "Enchant Bracer", Build: "b"}, base); err != nil {
		t.Fatal(err)
	}
	if n := count(t, owner, `SELECT count(*) FROM catalog.recipes WHERE id = 7 AND crafted_item_id IS NULL AND crafted_min IS NULL AND crafted_max IS NULL`); n != 1 {
		t.Error("crafted columns not NULL")
	}
}

func TestSaveRecipeRejectsBadData(t *testing.T) {
	c, _, base := newCatalog(t)
	ctx := context.Background()
	if err := c.SaveRecipe(ctx, catalog.Recipe{ID: 1, SkillTierID: 9999, Category: "x", Name: "x", Build: "b"}, base); err == nil {
		t.Error("unknown skill tier: want error")
	}
	saveTier(t, c, base)
	if err := c.SaveRecipe(ctx, catalog.Recipe{ID: 1, SkillTierID: 2942, Category: "x", Name: "x", Build: "b",
		Crafted: &catalog.Crafted{ItemID: 1, Min: 3, Max: 2}}, base); err == nil {
		t.Error("min > max: want error")
	}
}

func TestScraperCannotWriteCatalog(t *testing.T) {
	owner := storetest.New(t)
	asScraper := store.NewCatalog(storetest.AsRole(t, owner, store.RoleScraper))
	if err := asScraper.SaveItem(context.Background(), item(1), time.Now()); err == nil {
		t.Error("scraper saved an item: want permission error")
	}
}
