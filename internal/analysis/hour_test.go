package analysis

import (
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestHour(t *testing.T) {
	previous := map[int64]auction.Listing{
		1: commodity(1, 20, 500),
		2: commodity(2, 5, 70),
	}
	current := map[int64]auction.Listing{
		1: commodity(1, 15, 500), // partly bought: not new
		3: commodity(1, 10, 450),
		5: commodity(1, 1, 500), // new, but not below the lowest
		4: commodity(3, 7, 90),
	}
	want := map[Key]HourFacts{
		{1, ""}: {Facts: Facts{Listings: 3, Units: 26, Ladder: []Step{{450, 10}, {500, 16}}}, UnitsNew: 11, UnitsUndercut: 10},
		{2, ""}: {},                                                                          // ran out
		{3, ""}: {Facts: Facts{Listings: 1, Units: 7, Ladder: []Step{{90, 7}}}, UnitsNew: 7}, // nothing to undercut
	}
	if got := Hour(previous, current); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
