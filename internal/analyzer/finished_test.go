package analyzer

import (
	"slices"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

func TestFinishedDays(t *testing.T) {
	us, err := Zone("us")
	if err != nil {
		t.Fatal(err)
	}
	eu, err := Zone("eu")
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	var snaps []store.Snapshot
	// 23:32 on Jan 9, and 00:32 and 23:32 on Jan 10, Pacific; then Jan 12.
	for _, s := range []string{"2027-01-10T07:32:00Z", "2027-01-10T08:32:00Z", "2027-01-11T07:32:00Z", "2027-01-12T20:32:00Z"} {
		snaps = append(snaps, store.Snapshot{ObservedAt: at(s)})
	}
	for _, c := range []struct {
		name  string
		zone  *time.Location
		since string
		want  []string
	}{
		{"US", us, "2027-01-01T00:00:00Z", []string{"2027-01-09", "2027-01-10"}},
		{"EU", eu, "2027-01-01T00:00:00Z", []string{"2027-01-10", "2027-01-11"}},
		{"US day started before since", us, "2027-01-10T00:00:00Z", []string{"2027-01-10"}},
		{"EU day started before since", eu, "2027-01-10T00:00:00Z", []string{"2027-01-11"}},
	} {
		var got []string
		for _, d := range finishedDays(snaps, c.zone, at(c.since)) {
			got = append(got, d.Format(time.DateOnly))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if got := finishedDays(nil, us, time.Time{}); len(got) != 0 {
		t.Errorf("no snapshots: got %v", got)
	}
}
