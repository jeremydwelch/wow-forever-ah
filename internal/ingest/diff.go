package ingest

import (
	"fmt"
	"slices"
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

// Diff compares a house's open listing versions with the listings in a new
// snapshot of the same house and kind. A listing ID twice in current is an
// error, since a snapshot can hold only one version of a listing.
func Diff(open map[int64]Listing, current []Listing) (Changes, error) {
	seen := make(map[int64]bool, len(current))
	var ch Changes
	for _, l := range current {
		if seen[l.ID] {
			return Changes{}, fmt.Errorf("listing %d appears twice in the snapshot", l.ID)
		}
		seen[l.ID] = true
		ch.add(open, l)
	}
	ch.closeVanished(open, seen)
	slices.Sort(ch.Close)
	return ch, nil
}

// add records what listing l needs: nothing if unchanged, an insert if new,
// or a close plus an insert if changed.
func (ch *Changes) add(open map[int64]Listing, l Listing) {
	prev, ok := open[l.ID]
	switch {
	case !ok:
		ch.Insert = append(ch.Insert, l)
	case !prev.Same(l):
		ch.Close = append(ch.Close, l.ID)
		ch.Insert = append(ch.Insert, l)
	}
}

// closeVanished closes every open listing that isn't in the snapshot.
func (ch *Changes) closeVanished(open map[int64]Listing, seen map[int64]bool) {
	for id := range open {
		if !seen[id] {
			ch.Close = append(ch.Close, id)
		}
	}
}

// Empty reports whether the snapshot changed nothing.
func (ch Changes) Empty() bool { return len(ch.Insert) == 0 && len(ch.Close) == 0 }
