package analysis

import (
	"cmp"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// The rules here are explained in docs/sales-inference.md.

// durations is how long an auction was posted for, by the time left when it was
// first seen, if that was soon after it was posted. Not measured yet.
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
}

// Add records the listings that are new in current. previous is the ok snapshot
// before it, or the zero Moment. One that went away and came back keeps its
// first birth.
func (b Births) Add(previous, current Moment) {
	for id, l := range current.Listings {
		if _, known := b[id]; known {
			continue
		}
		birth := Birth{After: previous.At, Seen: current.At, TimeLeft: l.TimeLeft}
		if _, before := previous.Listings[id]; before {
			birth.After = time.Time{} // it's older than the first snapshot added
		}
		b[id] = birth
	}
}

// expiry returns the times a listing expires between, or false if its age is
// unknown.
func (b Birth) expiry() (from, to time.Time, ok bool) {
	duration, known := durations[b.TimeLeft]
	if !known || b.After.IsZero() || b.Seen.Sub(b.After) > maxGap {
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
			gone = append(gone, Exit{Listing: was, Units: was.Quantity})
		case kind == auction.KindCommodity && is.Quantity < was.Quantity:
			shrunk = append(shrunk, Exit{Listing: was, Units: was.Quantity - is.Quantity, Outcome: Sold, Confidence: High})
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
		k := KeyOf(l)
		if low, seen := out[k]; !seen || price < low {
			out[k] = price
		}
	}
	return out
}

func cheaper(price int64, than auction.Listing) bool {
	p, ok := UnitPrice(than)
	return ok && price < p
}
