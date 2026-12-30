package analysis

import (
	"cmp"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// The rules here are explained in docs/sales-inference.md.

// durations is how long an auction was posted for, by the time left when it was
// first seen, if that was soon after it was posted.
var durations = map[int16]time.Duration{
	1: 2 * time.Hour,  // SHORT
	2: 2 * time.Hour,  // MEDIUM
	3: 8 * time.Hour,  // LONG
	4: 24 * time.Hour, // VERY_LONG
}

const (
	maxGap    = 2 * time.Hour // between two snapshots, before guesses get worse
	tolerance = time.Minute   // snapshot times aren't exact

	// If more than half of at least this many listings go at once, something
	// other than buying is going on.
	massExit = 100
)

// Outcome is a guess at why a listing went away.
type Outcome string

// The outcomes. NotSold is expired or cancelled.
const (
	Sold    Outcome = "sold"
	NotSold Outcome = "not_sold"
	Unknown Outcome = "unknown"
)

// Confidence is how much to trust an outcome.
type Confidence int

// The confidences, worst first.
const (
	Low Confidence = iota
	Medium
	High
)

// Exit is units of one listing that left between two snapshots.
type Exit struct {
	Listing    auction.Listing // as last seen
	Units      int32
	Outcome    Outcome
	Confidence Confidence
	Listed     time.Duration // from first seen until found gone or smaller; 0 if its age is unknown
	Block      int           // of the local day it was found gone in, for Day
	Birth      Birth         // when it was first seen
	Relisted   bool          // sold by the rules, but maybe cancelled and listed again
}

// Moment is one house's listings of one kind in an ok snapshot, by ID.
type Moment struct {
	At       time.Time
	Listings map[int64]auction.Listing
}

// Births remembers when listings were first seen, by ID.
type Births map[int64]Birth

// Birth is when a listing was first seen.
type Birth struct {
	After    time.Time // the ok snapshot before, which didn't have it; zero if there is none
	Seen     time.Time
	TimeLeft int16 // when first seen
	Band     PriceBand
}

// SnapshotTime is one ok snapshot.
type SnapshotTime struct {
	ID int64
	At time.Time
}

// BirthsOf works out when each listing was first seen in an ok snapshot. snaps
// are of the same house and kind as versions, oldest first. They must go back a
// listing's whole life, or an old listing looks new.
func BirthsOf(versions []ListingVersion, snaps []SnapshotTime) Births {
	out := Births{}
	for _, v := range versions {
		i, _ := slices.BinarySearchFunc(snaps, v.From, func(s SnapshotTime, id int64) int { return cmp.Compare(s.ID, id) })
		if i == len(snaps) || v.To != 0 && v.To <= snaps[i].ID {
			continue // it was in no ok snapshot
		}
		if b, earlier := out[v.Listing.ID]; earlier && !snaps[i].At.Before(b.Seen) {
			continue
		}
		b := Birth{Seen: snaps[i].At, TimeLeft: v.Listing.TimeLeft}
		if i > 0 {
			b.After = snaps[i-1].At
		}
		out[v.Listing.ID] = b
	}
	return out
}

// known says whether it's clear to within maxGap when the listing was posted.
func (b Birth) known() bool { return !b.After.IsZero() && b.Seen.Sub(b.After) <= maxGap }

// age returns how long ago the listing was first seen, or 0 if it may be older.
func (b Birth) age(now time.Time) time.Duration {
	if !b.known() {
		return 0
	}
	return now.Sub(b.Seen)
}

// expiry returns the times a listing expires between, or false if its age is
// unknown.
func (b Birth) expiry() (from, to time.Time, ok bool) {
	duration, valid := durations[b.TimeLeft]
	if !valid || !b.known() {
		return time.Time{}, time.Time{}, false
	}
	return b.After.Add(duration), b.Seen.Add(duration), true
}

// Exits guesses what happened to everything that left between two ok snapshots
// in a row, in order of listing ID. births must cover previous.
func Exits(kind auction.Kind, previous, current Moment, births Births) []Exit {
	var shrunk, gone []Exit
	for id, was := range previous.Listings {
		is, listed := current.Listings[id]
		switch {
		case !listed:
			gone = append(gone, Exit{Listing: was, Units: was.Quantity, Listed: births[id].age(current.At), Birth: births[id]})
		case kind == auction.KindCommodity && is.Quantity < was.Quantity:
			shrunk = append(shrunk, Exit{Listing: was, Units: was.Quantity - is.Quantity, Outcome: Sold, Confidence: High, Listed: births[id].age(current.At), Birth: births[id]})
		}
	}
	tooMany := len(previous.Listings) >= massExit && len(gone)*2 > len(previous.Listings)
	stayed := lowestStayed(previous, current)
	for i := range gone {
		e := &gone[i]
		if tooMany {
			e.Outcome, e.Confidence = Unknown, Low
			continue
		}
		low, ok := stayed[KeyOf(e.Listing)]
		cheaperStayed := ok && cheaper(low, e.Listing)
		e.Outcome, e.Confidence = guess(e.Listing, kind, cheaperStayed, births[e.Listing.ID], previous.At, current.At)
	}
	out := append(shrunk, gone...)
	slices.SortFunc(out, func(a, b Exit) int { return cmp.Compare(a.Listing.ID, b.Listing.ID) })
	markRelists(out, previous, current)
	return out
}

// guess applies rules 3 to 7 to a listing that went away between two times.
func guess(l auction.Listing, kind auction.Kind, cheaperStayed bool, birth Birth, from, to time.Time) (Outcome, Confidence) {
	byPrice, byAge := Medium, Medium
	if to.Sub(from) > maxGap {
		byPrice, byAge = Low, Low
	}
	if kind == auction.KindRegular {
		byPrice = Low
	}
	if _, buyable := UnitPrice(l); l.Bid != nil || !buyable {
		return Unknown, Low
	}
	if cheaperStayed {
		return NotSold, byPrice
	}
	first, last, known := birth.expiry()
	switch {
	case !known || last.Sub(from) <= tolerance:
		return Unknown, Low // it should have been gone already
	case to.Sub(first) > tolerance:
		return NotSold, byAge
	}
	return Sold, byPrice
}

// lowestStayed returns each item's lowest price among the listings in both
// snapshots.
func lowestStayed(previous, current Moment) map[Key]int64 {
	out := map[Key]int64{}
	for id, l := range previous.Listings {
		if _, stayed := current.Listings[id]; !stayed {
			continue
		}
		price, ok := UnitPrice(l)
		if !ok {
			continue
		}
		keepLowest(out, KeyOf(l), price)
	}
	return out
}

func cheaper(price int64, than auction.Listing) bool {
	p, ok := UnitPrice(than)
	return ok && price < p
}
