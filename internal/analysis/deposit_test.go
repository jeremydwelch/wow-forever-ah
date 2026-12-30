package analysis

import (
	"testing"
	"time"
)

func TestDeposit(t *testing.T) {
	for _, tt := range []struct {
		vendorPays int64
		hours      time.Duration
		faction    string
		want       int64 // 0 if auctions can't last that long
	}{
		{200, 2, "Horde", 10},
		{200, 8, "Horde", 40},
		{200, 24, "Alliance", 120},
		{200, 2, "Blackwater", 50},
		{200, 8, "Blackwater", 200},
		{200, 24, "Blackwater", 600},
		{13, 2, "Horde", 1}, // 5% is less than a copper
		{0, 24, "Horde", 1}, // vendors don't buy it
		{200, 12, "Horde", 0},
	} {
		got, ok := Deposit(tt.vendorPays, tt.hours*time.Hour, tt.faction)
		if got != tt.want || ok != (tt.want > 0) {
			t.Errorf("%d for %d hours at %s: got %d %v, want %d", tt.vendorPays, tt.hours, tt.faction, got, ok, tt.want)
		}
	}
}
