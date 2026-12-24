// Package auction holds the types every part of the app shares: houses, listings
// and snapshots. It imports none of our other packages.
package auction

// Snapshot statuses, as stored in raw.snapshots.status.
const (
	StatusOK      = "ok"
	StatusSuspect = "suspect" // row count dropped sharply; the analyzer ignores it
	StatusEmpty   = "empty"   // the document had no auctions array
)

// Changes is what one snapshot does to a house's listing versions.
type Changes struct {
	// Insert holds new listings and new versions of changed ones, in the
	// order the API sent them.
	Insert []Listing
	// Close holds listing IDs whose open version ends at this snapshot:
	// listings that vanished or changed. Sorted ascending.
	Close []int64
}

// Empty reports whether the snapshot changed nothing.
func (ch Changes) Empty() bool { return len(ch.Insert) == 0 && len(ch.Close) == 0 }
