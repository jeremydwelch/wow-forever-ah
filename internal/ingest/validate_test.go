package ingest

import (
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestMedian(t *testing.T) {
	tests := []struct {
		vs   []int
		want int
	}{
		{nil, 0},
		{[]int{7}, 7},
		{[]int{3, 1, 2}, 2},
		{[]int{4, 1, 3, 2}, 2}, // lower middle
	}
	for _, tt := range tests {
		if got := Median(tt.vs); got != tt.want {
			t.Errorf("Median(%v) = %d, want %d", tt.vs, got, tt.want)
		}
	}
}

func TestMedianDoesNotModifyInput(t *testing.T) {
	vs := []int{3, 1, 2}
	Median(vs)
	if !reflect.DeepEqual(vs, []int{3, 1, 2}) {
		t.Errorf("input changed to %v", vs)
	}
}

func TestSuspect(t *testing.T) {
	history := []int{1000, 1100, 900}
	tests := []struct {
		name   string
		rows   int
		recent []int
		want   bool
	}{
		{"normal", 950, history, false},
		{"exactly half is fine", 500, history, false},
		{"below half", 499, history, true},
		{"zero", 0, history, true},
		{"growth", 5000, history, false},
		{"too little history", 0, []int{1000, 1000}, false},
		{"no history", 0, nil, false},
		{"small house swings", 0, []int{99, 99, 99}, false},
		{"smallest judged house", 0, []int{100, 100, 100}, true},
	}
	for _, tt := range tests {
		if got := Suspect(tt.rows, tt.recent); got != tt.want {
			t.Errorf("%s: Suspect(%d, %v) = %v, want %v", tt.name, tt.rows, tt.recent, got, tt.want)
		}
	}
}

func TestStatus(t *testing.T) {
	busy := []int{1000, 1000, 1000}
	tests := []struct {
		name   string
		found  bool
		rows   int
		recent []int
		want   string
	}{
		{"normal", true, 1000, busy, auction.StatusOK},
		{"sharp drop", true, 10, busy, auction.StatusSuspect},
		{"quiet house goes empty", false, 0, []int{2, 1, 3}, auction.StatusEmpty},
		{"empty, no history", false, 0, nil, auction.StatusEmpty},
		{"busy house goes empty: glitch", false, 0, busy, auction.StatusSuspect},
	}
	for _, tt := range tests {
		if got := Status(tt.found, tt.rows, tt.recent); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
