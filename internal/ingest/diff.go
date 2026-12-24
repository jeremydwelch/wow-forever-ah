package ingest

import (
	"fmt"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// Diff compares a house's open listing versions with the listings in a new
// snapshot of the same house and kind. A listing ID twice in current is an
// error, since a snapshot can hold only one version of a listing: call
// KeepLast first.
func Diff(open map[int64]auction.Listing, current []auction.Listing) (auction.Changes, error) {
	seen := make(map[int64]bool, len(current))
	var ch auction.Changes
	for _, l := range current {
		if seen[l.ID] {
			return auction.Changes{}, fmt.Errorf("listing %d appears twice in the snapshot", l.ID)
		}
		seen[l.ID] = true
		add(&ch, open, l)
	}
	closeVanished(&ch, open, seen)
	slices.Sort(ch.Close)
	return ch, nil
}

// add records what listing l needs: nothing if unchanged, an insert if new,
// or a close plus an insert if changed.
func add(ch *auction.Changes, open map[int64]auction.Listing, l auction.Listing) {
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
func closeVanished(ch *auction.Changes, open map[int64]auction.Listing, seen map[int64]bool) {
	for id := range open {
		if !seen[id] {
			ch.Close = append(ch.Close, id)
		}
	}
}
