package ingest

import "slices"

// Snapshot statuses, as stored in raw.snapshots.status.
const (
	StatusOK      = "ok"
	StatusSuspect = "suspect" // row count dropped sharply; the analyzer ignores it
	StatusEmpty   = "empty"   // the document had no auctions array
)

// suspectRatio: a snapshot with fewer rows than this share of the recent
// median is suspect. minHistory: fewer recent snapshots than this can't
// judge. minMedian: smaller houses swing too much to judge (2 -> 0 is normal).
const (
	suspectRatio = 0.5
	minHistory   = 3
	minMedian    = 100
)

// Status classifies a snapshot. found is whether the document had an auctions
// array; recent holds the row counts of the house's latest snapshots of the
// same kind, whatever their status, so a drop that lasts stops being suspect.
// A sharp drop is suspect even when the array is missing: a normally busy
// house going empty is more likely an API glitch.
func Status(found bool, rowCount int, recent []int) string {
	switch {
	case Suspect(rowCount, recent):
		return StatusSuspect
	case !found:
		return StatusEmpty
	}
	return StatusOK
}

// Suspect reports whether rowCount dropped sharply against recent history.
// Without enough history, or for a small house, nothing is suspect.
func Suspect(rowCount int, recent []int) bool {
	if len(recent) < minHistory {
		return false
	}
	m := Median(recent)
	return m >= minMedian && float64(rowCount) < suspectRatio*float64(m)
}

// Median returns the middle value (the lower middle for an even count), or 0
// for no values. It doesn't modify vs.
func Median(vs []int) int {
	if len(vs) == 0 {
		return 0
	}
	s := slices.Clone(vs)
	slices.Sort(s)
	return s[(len(s)-1)/2]
}
