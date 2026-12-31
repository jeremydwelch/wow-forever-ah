package store

import (
	"slices"
	"testing"
)

func TestRankCrafts(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	crafts := []Craft{ // as the query sorts them
		{RecipeID: 1, Makes: 1, PerDay: p(60000), Sold: p(10 * 14)},   // counts as 10,000
		{RecipeID: 2, Makes: 1, PerDay: p(50000), Sold: p(4000 * 14)}, // counts as 49,383
		{RecipeID: 3, Makes: 1, PerDay: p(0), Sold: p(0)},
		{RecipeID: 4, Makes: 1, PerDay: p(0), Sold: p(4000 * 14)},
		{RecipeID: 5, Makes: 1},
	}
	rankCrafts(crafts)
	var got []int32
	for _, c := range crafts {
		got = append(got, c.RecipeID)
	}
	if want := []int32{2, 1, 3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
