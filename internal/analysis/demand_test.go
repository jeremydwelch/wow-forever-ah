package analysis

import (
	"math"
	"testing"
)

func TestSalesFactor(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	for _, tt := range []struct {
		name  string
		sold  *int64
		makes int64
		want  float64
		slow  bool
	}{
		{"not worked out", nil, 1, 0, false},
		{"none", p(0), 1, 0, true},
		{"10 a day", p(140), 1, 1.0 / 6, true},
		{"50 a day", p(700), 1, 0.5, false},
		{"5,000 a day", p(70000), 1, 5000.0 / 5050, false},
		{"2,000 arrows a day are 10 crafts", p(28000), 200, 1.0 / 6, true},
	} {
		if got := SalesFactor(tt.sold, tt.makes); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
		if got := SellsSlowly(tt.sold, tt.makes); got != tt.slow {
			t.Errorf("%s: slow is %v, want %v", tt.name, got, tt.slow)
		}
	}
}
