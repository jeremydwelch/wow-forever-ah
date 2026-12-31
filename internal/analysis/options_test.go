package analysis

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The items of the test market, named in the wanted results.
const (
	cloth int32 = iota + 1
	bolt
	bag
	cord
	thread
	pearl
	rag
	water
	air
)

var optionNames = map[int32]string{bolt: "bolt", bag: "bag", cord: "cord", rag: "rag", water: "water", air: "air"}

func testMarket(have ...int32) Market {
	p := func(v int64) *int64 { return &v }
	sold := func(price int64) Product {
		return Product{Worth: &price, Buyers: []Buyers{{price, 40, 14}}, SalesDays: 14}
	}
	m := Market{
		CutPercent: 5,
		Have:       map[int32]bool{},
		Trades: map[int32]Trade{
			cloth:  {Product: sold(20), VendorPays: 13},
			bolt:   {Product: sold(40), VendorPays: 40},
			bag:    {Product: sold(200), VendorPays: 200}, // the vendor pays more after the cut
			cord:   {Product: sold(1000)},
			thread: {VendorAsks: p(10)},
			pearl:  {Ladder: []Step{{300, 1}, {600, 5}}},
			rag:    {Product: Product{Lowest: p(5000), SalesDays: 14}}, // never sold
			water:  {Product: sold(100)},
			air:    {Product: sold(200)},
		},
		Uses: map[int32][]Recipe{},
	}
	for _, i := range have {
		m.Have[i] = true
	}
	for _, r := range []Recipe{
		{ID: 1, Product: bolt, Makes: 1, Reagents: []Ingredient{{cloth, 2}}},
		{ID: 2, Product: bag, Makes: 1, Reagents: []Ingredient{{bolt, 3}, {thread, 3}}},
		{ID: 3, Product: cord, Makes: 1, Reagents: []Ingredient{{bolt, 1}, {pearl, 2}}},
		{ID: 4, Product: rag, Makes: 1, Reagents: []Ingredient{{cloth, 1}}},
		{ID: 5, Product: cloth, Makes: 9, Reagents: []Ingredient{{cloth, 1}}}, // makes more of itself
		{ID: 6, Product: air, Makes: 1, Reagents: []Ingredient{{water, 1}}},
		{ID: 7, Product: water, Makes: 3, Reagents: []Ingredient{{air, 1}}},           // a circle that gains each time
		{ID: 8, Product: cord, Makes: 1, Reagents: []Ingredient{{water, 1}, {99, 1}}}, // 99 isn't for sale
		{ID: 9, Product: 98, Makes: 1, Reagents: []Ingredient{{water, 1}}},            // 98 can't be sold
	} {
		for _, in := range r.Reagents {
			m.Uses[in.Item] = append(m.Uses[in.Item], r)
		}
	}
	return m
}

// describeOption writes an option such as "bolt > bag > vendor 28.33".
func describeOption(o Option) string {
	var parts []string
	for _, c := range o.Crafts {
		parts = append(parts, optionNames[c.Recipe.Product])
	}
	switch {
	case o.Vendor:
		parts = append(parts, "vendor")
	case o.Asking:
		parts = append(parts, "asking")
	default:
		parts = append(parts, "auction")
	}
	return fmt.Sprintf("%s %.2f", strings.Join(parts, " > "), o.Each)
}

func TestOptions(t *testing.T) {
	for _, tt := range []struct {
		name string
		item int32
		have []int32
		want []string
	}{
		// The cord earns 950 - 900 for two pearls, the bag 200 - 30 for three bolts.
		{"best first", bolt, nil,
			[]string{"bag > vendor 56.67", "cord > auction 50.00", "vendor 40.00", "auction 38.00"}},
		{"a reagent the visitor has is free", bolt, []int32{pearl},
			[]string{"cord > auction 950.00", "bag > vendor 56.67", "vendor 40.00", "auction 38.00"}},
		{"everything made from the bolt too, and never sold comes last", cloth, nil,
			[]string{"bolt > bag > vendor 28.33", "bolt > cord > auction 25.00", "bolt > vendor 20.00", "auction 19.00", "vendor 13.00", "rag > asking 4750.00"}},
		{"a circle ends, and other recipes can't be made or sold", water, nil,
			[]string{"air > auction 190.00", "auction 95.00"}},
		{"nothing to do", 99, nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, o := range testMarket(tt.have...).Options(tt.item) {
				got = append(got, describeOption(o))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestOptionsBySalesADay(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	const ore, bar, sword, rare, rarer, idol, relic, fresh, flux int32 = 1, 2, 3, 4, 5, 6, 7, 8, 9
	// sells is an item sold on some of 14 days, which is enough of them if units isn't 0.
	sells := func(worth, units int64, days int, vendor int64) Trade {
		return Trade{Product: Product{Worth: &worth, Buyers: []Buyers{{worth, units, days}}, SalesDays: 14}, VendorPays: vendor}
	}
	m := Market{
		Trades: map[int32]Trade{
			ore:   sells(100, 3000, 14, 30),
			bar:   sells(200, 3000, 14, 0),
			sword: sells(600, 4, 12, 0),
			rare:  sells(5000, 0, 4, 0), // 4 days of 5,000 beat 1 of 9,000
			rarer: sells(9000, 0, 1, 0),
			idol:  sells(8000, 0, 2, 300), // a vendor pays 300 for sure
			relic: sells(5, 9, 14, 0),     // loses 45
			fresh: {Product: Product{Worth: p(7000), SalesDays: 6}},
			flux:  {VendorAsks: p(50)},
		},
		Uses: map[int32][]Recipe{},
	}
	for _, id := range []int32{bar, sword, rare, rarer, idol, fresh} {
		m.Uses[ore] = append(m.Uses[ore], Recipe{ID: id, Product: id, Makes: 1, Reagents: []Ingredient{{ore, 1}}})
	}
	m.Uses[ore] = append(m.Uses[ore], Recipe{ID: relic, Product: relic, Makes: 1, Reagents: []Ingredient{{ore, 1}, {flux, 1}}})
	var got []string
	for _, o := range m.Options(ore) {
		units := "?"
		if o.Demand != nil {
			units = strconv.FormatInt(o.Demand.Units, 10)
		}
		got = append(got, fmt.Sprintf("%.0f x %s", o.Each, units))
	}
	want := []string{"600 x 1", "300 x ?", "200 x 750", "100 x 750", "30 x ?", "7000 x ?", "5000 x 0", "9000 x 0", "-45 x 2"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOptionsListWhatToBuy(t *testing.T) {
	best := testMarket(thread).Options(bolt)[0].Crafts[0].Others
	if want := []Bought{{Ingredient: Ingredient{thread, 3}, Have: true}}; !slices.Equal(best, want) {
		t.Errorf("have thread: got %+v, want %+v", best, want)
	}
	cords := testMarket().Options(bolt)[1].Crafts[0].Others
	want := []Bought{{Ingredient: Ingredient{pearl, 2}, Purchase: Purchase{AuctionUnits: 2, AuctionCost: 900}}}
	if !slices.Equal(cords, want) {
		t.Errorf("pearls: got %+v, want %+v", cords, want)
	}
}

func TestReagentUses(t *testing.T) {
	// Pearls go in the cord, which cloth leads to as well. 99 isn't for sale, which stops water's cord.
	for item, want := range map[int32][]ReagentUse{bolt: {{pearl, 1}}, water: {{99, 1}}, cloth: {{pearl, 1}}} {
		m := testMarket()
		if got := m.ReagentUses(item, m.Options(item)); !slices.Equal(got, want) {
			t.Errorf("item %d: got %v, want %v", item, got, want)
		}
	}
	// Twice in one option counts once, and the most used come first.
	twice := Option{Crafts: []Craft{{Others: []Bought{{Ingredient: Ingredient{rag, 1}}}}, {Others: []Bought{{Ingredient: Ingredient{rag, 1}}, {Ingredient: Ingredient{air, 1}}}}}}
	once := Option{Crafts: []Craft{{Others: []Bought{{Ingredient: Ingredient{air, 1}}, {Ingredient: Ingredient{thread, 1}}}}}}
	if got, want := testMarket().ReagentUses(98, []Option{twice, once}), []ReagentUse{{air, 2}, {rag, 1}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTopKeepsTheSales(t *testing.T) {
	var got []string
	for _, o := range Top(testMarket().Options(bolt), 1) {
		got = append(got, describeOption(o))
	}
	if want := []string{"bag > vendor 56.67", "vendor 40.00", "auction 38.00"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOptionsKeepTheBestRoute(t *testing.T) {
	m := testMarket()
	// A second way to the bag, straight from cloth: 200 for 5, better than 28.33 through the bolt.
	m.Uses[cloth] = append(m.Uses[cloth], Recipe{ID: 10, Product: bag, Makes: 1, Reagents: []Ingredient{{cloth, 5}}})
	var bags []string
	for _, o := range m.Options(cloth) {
		if s := describeOption(o); strings.Contains(s, "bag") {
			bags = append(bags, s)
		}
	}
	if want := []string{"bag > vendor 40.00"}; !slices.Equal(bags, want) {
		t.Errorf("got %q, want %q", bags, want)
	}
	if got := m.Blocked(cloth); got != nil {
		t.Errorf("blocked: %v", got)
	}
}

func TestSale(t *testing.T) {
	m := testMarket()
	for _, tt := range []struct {
		item int32
		want string
	}{
		{cloth, "auction 19.00"}, // 20 less the cut beats the vendor's 13
		{bag, "vendor 200.00"},   // the vendor pays more after the cut
		{rag, "asking 4750.00"},
		{thread, ""}, // only bought, never sold
	} {
		got := ""
		if sale, ok := m.Sale(tt.item); ok {
			got = describeOption(sale)
		}
		if got != tt.want {
			t.Errorf("item %d: got %q, want %q", tt.item, got, tt.want)
		}
	}
}
