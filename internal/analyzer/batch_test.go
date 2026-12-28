package analyzer

import (
	"slices"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// pendingAt returns pending hours fetched the given hours after some start.
func pendingAt(hours ...int) []store.PendingHour {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]store.PendingHour, len(hours))
	for i, h := range hours {
		out[i].Snapshot.FetchedAt = start.Add(time.Duration(h) * time.Hour)
	}
	return out
}

func TestBatchSize(t *testing.T) {
	for _, c := range []struct {
		name  string
		hours []int
		want  int
	}{
		{"one", []int{5}, 1},
		{"all within a day", []int{0, 1, 23}, 3},
		{"a day later starts the next batch", []int{0, 23, 24, 25}, 2},
		{"after a long gap", []int{0, 100}, 1},
	} {
		if got := batchSize(pendingAt(c.hours...)); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestMostPending(t *testing.T) {
	got := mostPending(map[int16][]store.PendingHour{1: pendingAt(1), 2: pendingAt(1, 2, 3), 3: nil, 4: pendingAt(1)})
	if want := []int16{2, 1, 4, 3}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
