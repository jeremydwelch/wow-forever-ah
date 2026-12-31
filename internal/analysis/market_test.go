package analysis

import (
	"reflect"
	"testing"
)

func TestMarketValueOf(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	for _, tt := range []struct {
		name string
		days []MarketDay
		want MarketValue
	}{
		{"units weigh, not days, and one odd sale doesn't move it", []MarketDay{
			{Low: p(60), Listed: true, SalesDone: true, Sold: []Step{{50, 9}, {5000, 1}}},
			{Low: p(90), Listed: true, SalesDone: true, Sold: []Step{{80, 2}}},
			{Low: p(70), Listed: true, SalesDone: true},
		}, MarketValue{SaleMedian: p(50), UnitsSold: p(12), LowMedian: p(70), DaysListed: 3}},
		{"nothing sold", []MarketDay{{Low: p(60), Listed: true, SalesDone: true}},
			MarketValue{UnitsSold: p(0), LowMedian: p(60), DaysListed: 1}},
		{"sales not worked out", []MarketDay{{Low: p(60), Listed: true}}, MarketValue{LowMedian: p(60), DaysListed: 1}},
		{"some days worked out", []MarketDay{{Low: p(60), Listed: true}, {SalesDone: true, Sold: []Step{{70, 1}}}},
			MarketValue{SaleMedian: p(70), UnitsSold: p(1), LowMedian: p(60), DaysListed: 1}},
	} {
		if got := MarketValueOf(tt.days, 1, true); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
