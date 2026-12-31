package analysis

import (
	"slices"
	"testing"
)

func TestBuyersOf(t *testing.T) {
	// day makes a day with units sold at 100, and more at other prices.
	day := func(units int64, more ...Step) MarketDay {
		return MarketDay{SalesDone: true, Sold: append(more, Step{100, units})}
	}
	// 14 days, averaging about 5 a day.
	var swords []MarketDay
	for _, units := range []int64{3, 5, 4, 0, 6, 8, 5, 2, 7, 5, 6, 1, 9, 5} {
		swords = append(swords, day(units))
	}
	for _, tt := range []struct {
		name      string
		days      []MarketDay
		salesDays int
		stackable bool
		want      []Buyers
	}{
		{"9 of 14 days sold 5 or more", swords, 14, false, []Buyers{{100, 5, 13}}},
		{"12 of 14 days sold 2 or more", swords, 14, true, []Buyers{{100, 2, 13}}},
		{"days without the item count", swords[:5], 14, false, []Buyers{{100, 0, 4}}},
		{"too few days", swords[:6], 6, false, nil},
		{"more buyers at a lower price, and what sold for more counts at worth",
			slices.Repeat([]MarketDay{day(10, Step{90, 5}, Step{150, 10})}, 7), 7, true, []Buyers{{100, 20, 7}, {90, 25, 7}}},
		{"a price that adds little is left out",
			slices.Repeat([]MarketDay{day(100, Step{99, 10}, Step{98, 1})}, 7), 7, true, []Buyers{{100, 100, 7}, {98, 111, 7}}},
		{"a price that adds a day stays",
			append(slices.Repeat([]MarketDay{day(100)}, 7), MarketDay{SalesDone: true, Sold: []Step{{80, 1}}}), 14, true, []Buyers{{100, 0, 7}, {80, 0, 8}}},
		{"never sold", nil, 14, true, nil},
	} {
		if got := buyersOf(tt.days, 100, tt.salesDays, tt.stackable); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDemand(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	buyers := []Buyers{{100, 0, 3}, {80, 3, 9}, {50, 5000, 14}}
	for _, tt := range []struct {
		name    string
		product Product
		want    Demand
		known   bool
	}{
		{"may not sell", Product{Worth: p(100), Buyers: buyers, SalesDays: 14}, Demand{0, 3, 14}, true},
		{"between two prices, the higher one counts", Product{Worth: p(100), Lowest: p(79), Buyers: buyers, SalesDays: 14}, Demand{1, 9, 14}, true},
		{"a quarter of the buyers", Product{Worth: p(100), Lowest: p(40), Buyers: buyers, SalesDays: 14}, Demand{1250, 14, 14}, true},
		{"never sold", Product{Lowest: p(100), SalesDays: 14}, Demand{0, 0, 14}, true},
		{"too few days", Product{Worth: p(100), SalesDays: 6}, Demand{}, false},
	} {
		if got, known := tt.product.Demand(); got != tt.want || known != tt.known {
			t.Errorf("%s: got %+v, %v; want %+v, %v", tt.name, got, known, tt.want, tt.known)
		}
	}
}
