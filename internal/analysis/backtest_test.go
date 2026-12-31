package analysis

import (
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/markettest"
)

func TestDemandTestDays(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	sold := func(sure int64, steps ...Step) MarketDay { return MarketDay{SalesDone: true, Sold: steps, Sure: sure} }
	// Of 10 days, 8 had 40 buyers at 90 or more, and 7 of those at 100.
	product := Product{Worth: p(100), Lowest: p(90), Buyers: []Buyers{{100, 0, 7}, {90, 40, 8}}, SalesDays: 10}
	atWorth := product
	atWorth.Lowest = nil
	var before []MarketDay
	for range 8 {
		before = append(before, MarketDay{Sure: 30})
	}
	for _, tt := range []struct {
		name                string
		product             Product
		day                 MarketDay
		reached, slow, sure Score
	}{
		{"enough at the price or more", product, sold(30, Step{90, 10}, Step{120, 30}), Score{1, 1}, Score{}, Score{1, 1}},
		{"the rest sold for less", product, sold(29, Step{89, 50}, Step{90, 39}), Score{1, 0}, Score{}, Score{1, 0}},
		{"gone the next day", product, MarketDay{}, Score{1, 0}, Score{}, Score{1, 0}},
		{"too few days sold at worth, but this one did", atWorth, sold(30, Step{100, 1}), Score{}, Score{1, 1}, Score{1, 1}},
		{"never sold, so there's no price to test", Product{Lowest: p(5), SalesDays: 10}, sold(30, Step{100, 1}), Score{}, Score{}, Score{1, 1}},
	} {
		var got DemandTest
		got.AddDay(tt.product, before, true, tt.day)
		if got.Reached != tt.reached || got.Slow != tt.slow || got.Sure != tt.sure {
			t.Errorf("%s: got %+v", tt.name, got)
		}
	}
}

func TestDemandTestPosts(t *testing.T) {
	worth := int64(100)
	// 40 buyers a day at 90, of which the site shows 10, and too few days at 100.
	product := Product{Worth: &worth, Buyers: []Buyers{{100, 0, 3}, {90, 40, 14}}, SalesDays: 14}
	var got DemandTest
	got.AddPost(product, Post{Price: 90, Units: 2, Sold: 2, Relisted: true}) // 5%
	got.AddPost(product, Post{Price: 80, Units: 10, Sold: 9, Pulled: true})  // 25%
	got.AddPost(product, Post{Price: 90, Units: 11, Sold: 11})               // 27.5%
	got.AddPost(product, Post{Price: 90, Units: 41})
	got.AddPost(product, Post{Price: 95, Units: 1, Sold: 1})
	got.AddPost(product, Post{Price: 101, Units: 1, Sold: 1}) // above worth
	got.AddPost(Product{SalesDays: 14}, Post{Price: 1, Units: 1})
	want := DemandTest{
		Shown:     PostScore{Listings: 2, Sold: 1, Pulled: 1, Relisted: 1},
		Shares:    [6]PostScore{0: {1, 1, 0, 1}, 2: {1, 0, 1, 0}, 3: {1, 1, 0, 0}, 5: {1, 0, 0, 0}},
		SlowPosts: PostScore{Listings: 1, Sold: 1},
	}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// Which listings count is made simple here: every new 24-hour one. Winning by bid
// isn't a sale at the posted price.
func TestPostsAgainstMadeUpMarket(t *testing.T) {
	for _, kind := range auction.Kinds {
		var listings, right, sold, found int
		for seed := range uint64(5) {
			m := markettest.New(markettest.Config{Seed: seed, Kind: kind, Items: 30, Hours: 72})
			really := map[int64]int64{}
			for _, e := range m.Events {
				if price, ok := UnitPrice(e.Listing); ok && e.Outcome == markettest.Sold && e.UnitPrice == price {
					really[e.Listing.ID] += int64(e.Units)
				}
			}
			posts, births := Posts{}, Births{}
			var previous Moment
			for i, snap := range m.Snapshots {
				current := moment(snap.At, snap.Listings...)
				addBirths(births, previous, current)
				for id, b := range births {
					b.Band = AtLowest
					births[id] = b
				}
				if i > 0 {
					posts.Leave(Exits(kind, previous, current, births))
				}
				if i > 0 && i < 48 {
					posts.Add(current, births)
				}
				previous = current
			}
			for id, p := range posts {
				listings++
				guessed, did := p.Sold >= p.Units, really[id] >= p.Units
				if guessed == did {
					right++
				}
				if guessed {
					found++
				}
				if did {
					sold++
				}
			}
		}
		t.Logf("%s: right about %d of %d listings; %d sold, and we say %d", kind, right, listings, sold, found)
		if listings < 500 || right*100 < listings*93 {
			t.Errorf("%s: right about %d of %d listings, want 93%% of at least 500", kind, right, listings)
		}
	}
}

func TestPostsLeave(t *testing.T) {
	left := func(outcome Outcome, units int32, after time.Duration) Exit {
		return Exit{Listing: auction.Listing{ID: 1}, Units: units, Outcome: outcome, Listed: after}
	}
	for _, tt := range []struct {
		name   string
		exits  []Exit
		sold   int64
		pulled bool
	}{
		{"sold in parts", []Exit{left(Sold, 4, time.Hour), left(Sold, 6, 9*time.Hour)}, 10, false},
		{"the rest expired", []Exit{left(Sold, 4, time.Hour), left(NotSold, 6, 24*time.Hour)}, 4, false},
		{"the rest cancelled", []Exit{left(Sold, 4, time.Hour), left(NotSold, 6, 9*time.Hour)}, 4, true},
		{"not clear", []Exit{left(Unknown, 10, 2*time.Hour)}, 0, true},
	} {
		posts := Posts{1: {Units: 10}}
		posts.Leave(tt.exits)
		if p := posts[1]; p.Sold != tt.sold || p.Pulled != tt.pulled {
			t.Errorf("%s: got %+v", tt.name, *p)
		}
	}
}
