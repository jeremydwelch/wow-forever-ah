package analyzer

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func TestPasses(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2027, 1, n, 0, 0, 0, 0, time.UTC) }
	// A house's whole day, or only its hours, with that many listings of each kind.
	add := func(house int16, d int, buildDay bool, listings int32) work {
		w := work{house: house, day: day(d), buildDay: buildDay}
		for _, kind := range auction.Kinds {
			w.snaps = append(w.snaps, store.Snapshot{HouseKey: house, Kind: kind, ObservedAt: day(d), Listings: listings})
		}
		return w
	}
	for _, c := range []struct {
		name string
		todo []work
		want []string
	}{
		{"nothing", nil, nil},
		{"today first, then the oldest", []work{add(1, 8, true, 1), add(1, 7, true, 1), add(1, 9, false, 1)}, []string{"9:1", "7:1", "8:1"}},
		{"houses share a day", []work{add(2, 7, true, 1), add(1, 7, true, 1), add(1, 8, true, 1)}, []string{"7:1,2", "8:1"}},
		{"up to the limit", []work{add(1, 7, true, 150_000), add(2, 7, true, 150_000), add(3, 7, true, 1)}, []string{"7:1,2", "7:3"}},
		{"hours need only commodities", []work{add(1, 9, false, 300_000), add(2, 9, false, 300_000)}, []string{"9:1,2"}},
		{"too big to share", []work{add(1, 7, true, 1), add(2, 7, true, 400_000), add(3, 7, true, 1)}, []string{"7:1", "7:2", "7:3"}},
	} {
		var got []string
		for _, pass := range passes(c.todo, day(9), time.UTC) {
			s := fmt.Sprintf("%d:", pass[0].day.Day())
			for i, w := range pass {
				if i > 0 {
					s += ","
				}
				s += fmt.Sprint(w.house)
			}
			got = append(got, s)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
