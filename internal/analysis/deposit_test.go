package analysis

import (
	"testing"
	"time"
)

func TestDeposit(t *testing.T) {
	for _, tt := range []struct {
		sellPrice int64
		hours     time.Duration
		faction   string
		want      int64 // 0 if auctions can't last that long
	}{
		// Seen in game: 1 Linen Cloth at 13, and 19 Wool Cloth at 33 each.
		{13, 2, "Horde", 1},
		{13, 8, "Horde", 2},
		{13, 24, "Horde", 7},
		{19 * 33, 2, "Horde", 31},
		{19 * 33, 8, "Horde", 125},
		{19 * 33, 24, "Horde", 376},
		{125, 24, "Horde", 75}, // Blinding Powder, which vendors refuse
		{200, 24, "Alliance", 120},
		{200, 2, "Blackwater", 50},
		{200, 8, "Blackwater", 200},
		{200, 24, "Blackwater", 600},
		{0, 24, "Horde", 1}, // no price
		{200, 12, "Horde", 0},
	} {
		got, ok := Deposit(tt.sellPrice, tt.hours*time.Hour, tt.faction)
		if got != tt.want || ok != (tt.want > 0) {
			t.Errorf("%d for %d hours at %s: got %d %v, want %d", tt.sellPrice, tt.hours, tt.faction, got, ok, tt.want)
		}
	}
}
