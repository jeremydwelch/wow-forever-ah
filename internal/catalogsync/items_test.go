package catalogsync

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
)

func TestSyncItemsForeverThenClassic(t *testing.T) {
	api := &fakeAPI{
		items: map[string]*blizzard.ItemDoc{
			itemKey(forever, 10285): itemDoc(10285, "Shadow Silk"),
			itemKey(classic, 4337):  itemDoc(4337, "Thick Spider's Silk"),
		},
		icons: map[int64]string{10285: "https://icon/10285"}, // 4337's media 404s
	}
	st := newFakeStore(10285, 4337, 99)
	s := newTestSyncer(api, st, t0)

	if err := s.syncItems(context.Background()); err != nil {
		t.Fatal(err)
	}
	if it := st.items[10285]; it.Namespace != forever || it.IconURL != "https://icon/10285" || it.Name != "Shadow Silk" {
		t.Errorf("10285 = %+v", it)
	}
	if it := st.items[4337]; it.Namespace != classic || it.IconURL != "" {
		t.Errorf("4337 = %+v, want classic without icon", it)
	}
	if retry, ok := st.missing[99]; !ok || !retry.Equal(t0.Add(7*24*time.Hour)) {
		t.Errorf("99 missing until %v (%v), want a week", retry, ok)
	}
	if want := map[string]int{forever: 1, classic: 1}; !reflect.DeepEqual(s.sum.ItemsFound, want) || s.sum.ItemsMissing != 1 {
		t.Errorf("summary = %+v", s.sum)
	}
}

func TestSyncItemsStopsOnAPIError(t *testing.T) {
	api := &fakeAPI{err: errors.New("down")}
	st := newFakeStore(1, 2)
	err := newTestSyncer(api, st, t0).syncItems(context.Background())
	if err == nil {
		t.Fatal("want error")
	}
	if len(api.calls) != 1 || len(st.missing) != 0 {
		t.Errorf("calls %v, missing %v: want one call and nothing parked", api.calls, st.missing)
	}
}

func TestSyncItemsParksInvalidItem(t *testing.T) {
	bad := itemDoc(1, "bad")
	bad.Level = math.MaxInt16 + 1
	api := &fakeAPI{items: map[string]*blizzard.ItemDoc{itemKey(forever, 1): bad, itemKey(forever, 2): itemDoc(2, "ok")}}
	st := newFakeStore(1, 2)
	if err := newTestSyncer(api, st, t0).syncItems(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.missing[1]; !ok {
		t.Error("invalid item not parked")
	}
	if _, ok := st.items[2]; !ok {
		t.Error("the queue stopped at the invalid item")
	}
}

func TestSyncItemsDrainsEveryBatch(t *testing.T) {
	st := newFakeStore(1, 2, 3, 4, 5)
	s := newTestSyncer(&fakeAPI{}, st, t0)
	s.cfg.Batch = 2
	if err := s.syncItems(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.missing) != 5 || s.sum.ItemsFetched() != 5 {
		t.Errorf("%d parked, %d counted; want all 5", len(st.missing), s.sum.ItemsFetched())
	}
}

// stuckStore never forgets an unknown item, as if saves were lost.
type stuckStore struct{ *fakeStore }

func (stuckStore) UnknownItemIDs(context.Context, int) ([]int32, error) { return []int32{7}, nil }

func TestSyncItemsStopsIfAnItemStaysDue(t *testing.T) {
	s := newTestSyncer(&fakeAPI{}, newFakeStore(), t0)
	s.db = stuckStore{newFakeStore()}
	if err := s.syncItems(context.Background()); err == nil {
		t.Error("want an error instead of fetching item 7 forever")
	}
}

func TestItemsDueOrderAndBatch(t *testing.T) {
	st := newFakeStore(30, 10)
	st.missing[20] = t0                // due
	st.missing[21] = t0.Add(time.Hour) // not yet
	st.fetchedAt[40], st.fetchedAt[41] = t0.Add(-time.Hour), t0.Add(-time.Hour)
	st.builds, st.buildAt = []string{build2}, []time.Time{t0}
	s := newTestSyncer(&fakeAPI{}, st, t0)

	got, err := s.itemsDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []int32{10, 30, 20, 40, 41}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (unknown, then due missing, then stale)", got, want)
	}
	s.cfg.Batch = 3
	if got, _ := s.itemsDue(context.Background()); !reflect.DeepEqual(got, []int32{10, 30, 20}) {
		t.Errorf("batch 3: got %v", got)
	}
}

// After a build change every stored item is stale, and the items job
// fetches it again.
func TestSyncItemsRefreshesStaleItems(t *testing.T) {
	api := &fakeAPI{items: map[string]*blizzard.ItemDoc{itemKey(forever, 1): itemDoc(1, "renamed")}}
	st := newFakeStore()
	st.items[1], st.fetchedAt[1] = toItemOrFail(t, itemDoc(1, "old")), t0.Add(-time.Hour)
	st.builds, st.buildAt = []string{build2}, []time.Time{t0.Add(-time.Minute)}
	if err := newTestSyncer(api, st, t0).syncItems(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st.items[1].Name != "renamed" || !st.fetchedAt[1].Equal(t0) {
		t.Errorf("item = %+v at %v, want refetched", st.items[1], st.fetchedAt[1])
	}
}

func toItemOrFail(t *testing.T, d *blizzard.ItemDoc) catalog.Item {
	t.Helper()
	it, err := toItem(d, forever, "")
	if err != nil {
		t.Fatal(err)
	}
	return it
}
