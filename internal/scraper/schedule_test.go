package scraper

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 17, 21, 32, 15, 0, time.UTC) // an update at :32:15

func TestUpdateDue(t *testing.T) {
	tests := []struct {
		name    string
		now, lm time.Time
		want    bool
	}{
		{"just updated", t0.Add(time.Minute), t0, false},
		{"same hour", t0.Add(49 * time.Minute), t0, false},
		{"run started seconds before the update", t0.Add(59 * time.Minute), t0, true},
		{"next hour", t0.Add(61 * time.Minute), t0, true},
		{"never seen an update", t0, time.Time{}, true},
	}
	for _, tt := range tests {
		if got := updateDue(tt.now, tt.lm); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
