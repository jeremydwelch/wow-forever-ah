package scraper

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 17, 21, 32, 15, 0, time.UTC) // an update at :32:15

func TestNextAfterChange(t *testing.T) {
	if got, want := nextAfterChange(t0), t0.Add(62*time.Minute); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNextAfterNotModified(t *testing.T) {
	tests := []struct {
		name string
		now  time.Time
		lm   time.Time
		want time.Duration // after now
	}{
		{"update a little late", t0.Add(62 * time.Minute), t0, time.Minute},
		{"right at the limit", t0.Add(70 * time.Minute), t0, time.Minute},
		{"overdue", t0.Add(71 * time.Minute), t0, 5 * time.Minute},
		{"never seen an update", t0, time.Time{}, 5 * time.Minute},
	}
	for _, tt := range tests {
		if got := nextAfterNotModified(tt.now, tt.lm); !got.Equal(tt.now.Add(tt.want)) {
			t.Errorf("%s: got +%v, want +%v", tt.name, got.Sub(tt.now), tt.want)
		}
	}
}

func TestNextAfterError(t *testing.T) {
	if got := nextAfterError(t0); !got.Equal(t0.Add(5 * time.Minute)) {
		t.Errorf("got %v", got)
	}
}

func TestOverdue(t *testing.T) {
	tests := []struct {
		now, lm time.Time
		want    bool
	}{
		{t0.Add(time.Hour), t0, false},
		{t0.Add(70 * time.Minute), t0, false},
		{t0.Add(70*time.Minute + time.Second), t0, true},
		{t0, time.Time{}, true},
	}
	for _, tt := range tests {
		if got := overdue(tt.now, tt.lm); got != tt.want {
			t.Errorf("overdue(+%v) = %v, want %v", tt.now.Sub(tt.lm), got, tt.want)
		}
	}
}
