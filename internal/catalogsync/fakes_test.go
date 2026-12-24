package catalogsync

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
)

const (
	forever = "static-forever-us"
	classic = "static-classic1x-us"
	build1  = "1.60.1_70399"
	build2  = "1.61.0_71000"
)

var t0 = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

// docAt is a document header whose self link names build.
func docAt(build string) blizzard.Doc {
	var d blizzard.Doc
	d.Links.Self.Href = "https://us.api.blizzard.com/x?namespace=static-" + build + "-forever-us"
	return d
}

// itemDoc is a valid item document with media.
func itemDoc(id int64, name string) *blizzard.ItemDoc {
	return &blizzard.ItemDoc{Doc: docAt(build1), ID: id, Name: name, Quality: blizzard.TypeName{Type: "COMMON"},
		ItemClass: blizzard.Ref{ID: 7, Name: "Trade Goods"}, ItemSubclass: blizzard.Ref{ID: 5, Name: "Cloth"},
		Level: 40, IsStackable: true, SellPrice: 1000, PurchasePrice: 4000, PurchaseQuantity: 1,
		Media: &blizzard.Ref{ID: id}}
}

var errNotFound404 = &blizzard.StatusError{Status: http.StatusNotFound}

// fakeAPI serves documents from maps; anything absent is a 404. err, when
// set, is returned by every call.
type fakeAPI struct {
	mu          sync.Mutex
	items       map[string]*blizzard.ItemDoc // by namespace/id
	icons       map[int64]string             // by media ID
	index       *blizzard.ProfessionIndexDoc
	professions map[int64]*blizzard.ProfessionDoc
	tiers       map[int64]*blizzard.SkillTierDoc
	recipes     map[int64]*blizzard.RecipeDoc
	recipeErr   map[int64]error
	err         error
	calls       []string
}

func itemKey(ns string, id int64) string { return fmt.Sprint(ns, "/", id) }

func (f *fakeAPI) call(format string, args ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
	return f.err
}

func (f *fakeAPI) StaticNamespace() string        { return forever }
func (f *fakeAPI) StaticClassicNamespace() string { return classic }

func (f *fakeAPI) Item(_ context.Context, ns string, id int64) (*blizzard.ItemDoc, error) {
	if err := f.call("item %s %d", ns, id); err != nil {
		return nil, err
	}
	return found(f.items[itemKey(ns, id)])
}

func (f *fakeAPI) ItemIcon(_ context.Context, ns string, mediaID int64) (string, error) {
	if err := f.call("icon %s %d", ns, mediaID); err != nil {
		return "", err
	}
	icon, ok := f.icons[mediaID]
	if !ok {
		return "", errNotFound404
	}
	return icon, nil
}

func (f *fakeAPI) Professions(context.Context) (*blizzard.ProfessionIndexDoc, error) {
	if err := f.call("professions"); err != nil {
		return nil, err
	}
	return found(f.index)
}

func (f *fakeAPI) Profession(_ context.Context, id int64) (*blizzard.ProfessionDoc, error) {
	if err := f.call("profession %d", id); err != nil {
		return nil, err
	}
	return found(f.professions[id])
}

func (f *fakeAPI) SkillTier(_ context.Context, profID, tierID int64) (*blizzard.SkillTierDoc, error) {
	if err := f.call("tier %d %d", profID, tierID); err != nil {
		return nil, err
	}
	return found(f.tiers[tierID])
}

func (f *fakeAPI) Recipe(_ context.Context, id int64) (*blizzard.RecipeDoc, error) {
	if err := f.call("recipe %d", id); err != nil {
		return nil, err
	}
	if err := f.recipeErr[id]; err != nil {
		return nil, err
	}
	return found(f.recipes[id])
}

// found returns d, or a 404 if it's nil.
func found[T any](d *T) (*T, error) {
	if d == nil {
		return nil, errNotFound404
	}
	return d, nil
}

// fakeStore keeps the catalog in memory, with store.Catalog's semantics.
type fakeStore struct {
	mu          sync.Mutex
	seen        []int32 // item IDs on the AH
	items       map[int32]catalog.Item
	fetchedAt   map[int32]time.Time
	missing     map[int32]time.Time // retry after
	builds      []string
	buildAt     []time.Time
	synced      map[string]time.Time // when each build's recipes were walked
	professions map[int32]catalog.Profession
	tiers       map[int32]catalog.SkillTier
	recipes     map[int32]catalog.Recipe
	err         error // returned by every write when set
}

func newFakeStore(seen ...int32) *fakeStore {
	return &fakeStore{seen: seen, items: map[int32]catalog.Item{}, fetchedAt: map[int32]time.Time{},
		missing: map[int32]time.Time{}, synced: map[string]time.Time{}, professions: map[int32]catalog.Profession{},
		tiers: map[int32]catalog.SkillTier{}, recipes: map[int32]catalog.Recipe{}}
}

// firstN sorts ids and returns at most n of them.
func firstN(ids []int32, n int) []int32 {
	slices.Sort(ids)
	return ids[:min(n, len(ids))]
}

func (f *fakeStore) UnknownItemIDs(_ context.Context, max int) ([]int32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	candidates := slices.Clone(f.seen) // the AH, plus every recipe's items
	for _, r := range f.recipes {
		if r.Crafted != nil {
			candidates = append(candidates, r.Crafted.ItemID)
		}
		for _, rg := range r.Reagents {
			candidates = append(candidates, rg.ItemID)
		}
	}
	var out []int32
	for _, id := range candidates {
		_, stored := f.items[id]
		_, missing := f.missing[id]
		if !stored && !missing && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return firstN(out, max), nil
}

func (f *fakeStore) MissingItemsDue(_ context.Context, now time.Time, max int) ([]int32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int32
	for id, retry := range f.missing {
		if !retry.After(now) {
			out = append(out, id)
		}
	}
	return firstN(out, max), nil
}

func (f *fakeStore) StaleItemIDs(_ context.Context, fetchedBefore time.Time, max int) ([]int32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n := len(f.buildAt); n > 0 && f.buildAt[n-1].After(fetchedBefore) {
		fetchedBefore = f.buildAt[n-1]
	}
	var out []int32
	for id, at := range f.fetchedAt {
		if at.Before(fetchedBefore) {
			out = append(out, id)
		}
	}
	return firstN(out, max), nil
}

func (f *fakeStore) SaveItem(_ context.Context, it catalog.Item, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.items[it.ID], f.fetchedAt[it.ID] = it, at
	delete(f.missing, it.ID)
	return nil
}

func (f *fakeStore) MarkMissing(_ context.Context, id int32, _, retryAfter time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	delete(f.items, id)
	delete(f.fetchedAt, id)
	f.missing[id] = retryAfter
	return nil
}

func (f *fakeStore) RecordBuild(_ context.Context, build string, at time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, f.err
	}
	if slices.Contains(f.builds, build) {
		return false, nil
	}
	f.builds, f.buildAt = append(f.builds, build), append(f.buildAt, at)
	return true, nil
}

func (f *fakeStore) LatestBuild(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.builds) == 0 {
		return "", nil
	}
	return f.builds[len(f.builds)-1], nil
}

func (f *fakeStore) RecipesSyncedAt(_ context.Context, build string) (time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.synced[build], nil
}

func (f *fakeStore) MarkRecipesSynced(_ context.Context, build string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.builds, build) {
		return fmt.Errorf("build %q is not recorded", build)
	}
	f.synced[build] = at
	return f.err
}

func (f *fakeStore) SaveProfession(_ context.Context, p catalog.Profession, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.professions[p.ID] = p
	return f.err
}

func (f *fakeStore) SaveSkillTier(_ context.Context, st catalog.SkillTier, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.professions[st.ProfessionID]; !ok {
		return fmt.Errorf("skill tier %d: profession %d not saved", st.ID, st.ProfessionID)
	}
	f.tiers[st.ID] = st
	return f.err
}

func (f *fakeStore) SaveRecipe(_ context.Context, r catalog.Recipe, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.tiers[r.SkillTierID]; !ok {
		return fmt.Errorf("recipe %d: skill tier %d not saved", r.ID, r.SkillTierID)
	}
	f.recipes[r.ID] = r
	return f.err
}

// DeleteRecipesFetchedBefore does nothing: TestCatalogStaysUnder30Days covers
// deletion with the real store.
func (f *fakeStore) DeleteRecipesFetchedBefore(context.Context, time.Time) (int64, error) {
	return 0, f.err
}

// newTestSyncer wires a syncer to fakes, with the clock fixed at now and no
// pauses.
func newTestSyncer(api *fakeAPI, st *fakeStore, now time.Time) *Syncer {
	s := New(api, st, Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.now = func() time.Time { return now }
	s.pause = func(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }
	return s
}

// firstAid is a small profession tree: First Aid (one tier, recipes 1838 and
// 1839, 1838 also listed under a second category) and a [DNT] profession
// that must never be fetched.
func firstAid() *fakeAPI {
	ref := func(id int64, name string) blizzard.Ref { return blizzard.Ref{ID: id, Name: name} }
	return &fakeAPI{
		index: &blizzard.ProfessionIndexDoc{Doc: docAt(build1),
			Professions: []blizzard.Ref{ref(129, "First Aid"), ref(2933, "Test Profession [DNT]")}},
		professions: map[int64]*blizzard.ProfessionDoc{
			129: {Doc: docAt(build1), ID: 129, Name: "First Aid", Type: blizzard.TypeName{Type: "SECONDARY"},
				SkillTiers: []blizzard.Ref{ref(2942, "First Aid")}},
		},
		tiers: map[int64]*blizzard.SkillTierDoc{
			2942: {Doc: docAt(build1), ID: 2942, Name: "First Aid", MinimumSkillLevel: 1, MaximumSkillLevel: 75,
				Categories: []blizzard.RecipeCategory{
					{Name: "Bandages", Recipes: []blizzard.Ref{ref(1838, "Linen Bandage"), ref(1839, "Heavy Linen Bandage")}},
					{Name: "Favorites", Recipes: []blizzard.Ref{ref(1838, "Linen Bandage")}},
				}},
		},
		recipes: map[int64]*blizzard.RecipeDoc{
			1838: {Doc: docAt(build1), ID: 1838, Name: "Linen Bandage", CraftedItem: &blizzard.Ref{ID: 1251},
				CraftedQuantity: blizzard.CraftedQuantity{Value: 1},
				Reagents:        []blizzard.RecipeReagent{{Reagent: ref(2589, "Linen Cloth"), Quantity: 1}}},
			1839: {Doc: docAt(build1), ID: 1839, Name: "Heavy Linen Bandage", CraftedItem: &blizzard.Ref{ID: 2581},
				CraftedQuantity: blizzard.CraftedQuantity{Value: 1},
				Reagents:        []blizzard.RecipeReagent{{Reagent: ref(2589, "Linen Cloth"), Quantity: 2}}},
		},
	}
}

// count is how many times call was made.
func (f *fakeAPI) count(call string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == call {
			n++
		}
	}
	return n
}
