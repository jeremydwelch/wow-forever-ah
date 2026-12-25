package analysis

import (
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/markettest"
)

const (
	medium = 2
	long   = 3
)

// clock returns a time on the test's day, as in the examples in
// docs/sales-inference.md.
func clock(hour, minute int) time.Time { return time.Date(2027, 1, 4, hour, minute, 0, 0, time.UTC) }

func gear(id, buyout int64, timeLeft int16) auction.Listing {
	return auction.Listing{ID: id, ItemID: 10, Quantity: 1, Buyout: &buyout, TimeLeft: timeLeft}
}

func moment(at time.Time, listings ...auction.Listing) Moment {
	m := Moment{At: at, Listings: map[int64]auction.Listing{}}
	for _, l := range listings {
		m.Listings[l.ID] = l
	}
	return m
}

func TestExitsOfOneListing(t *testing.T) {
	a := gear(1, 900, long)
	short := gear(1, 900, medium)
	bidOn, bidOnly := a, a
	bid := int64(5)
	bidOn.Bid = &bid
	bidOnly.Buyout = nil
	cheap, same := gear(2, 800, long), gear(2, 900, long)

	for _, tt := range []struct {
		name       string
		listing    auction.Listing
		others     []auction.Listing // there all along
		before     time.Time         // last snapshot without it; zero = none
		from, to   time.Time         // it left between these
		outcome    Outcome
		confidence Confidence
	}{
		{"cheapest, too early to expire", a, nil, clock(9, 15), clock(14, 15), clock(15, 15), Sold, Low},
		{"a cheaper one stayed", a, []auction.Listing{cheap}, clock(9, 15), clock(14, 15), clock(15, 15), NotSold, Low},
		{"an equal one stayed", a, []auction.Listing{same}, clock(9, 15), clock(14, 15), clock(15, 15), Sold, Low},
		{"when it expires", a, nil, clock(9, 15), clock(17, 15), clock(18, 15), NotSold, Medium},
		{"after it had to expire", a, nil, clock(9, 15), clock(18, 15), clock(19, 15), Unknown, Low},
		{"after it had to expire, clock a bit off", a, nil, clock(9, 15), clock(18, 14), clock(19, 15), Unknown, Low},
		{"just before it can expire, clock a bit off", a, nil, clock(9, 15), clock(16, 15), clock(17, 16), Sold, Low},
		{"2 hours, gone after one", short, nil, clock(9, 15), clock(10, 15), clock(11, 15), Sold, Low},
		{"2 hours, gone after two", short, nil, clock(9, 15), clock(11, 15), clock(12, 15), NotSold, Medium},
		{"no snapshot before it", a, nil, time.Time{}, clock(14, 15), clock(15, 15), Unknown, Low},
		{"first seen after an outage", a, nil, clock(7, 15), clock(14, 15), clock(15, 15), Unknown, Low},
		{"missed runs, too early to expire", a, nil, clock(9, 15), clock(10, 15), clock(16, 15), Sold, Low},
		{"missed runs, when it expires", a, nil, clock(9, 15), clock(15, 15), clock(18, 15), NotSold, Low},
		{"has a bid", bidOn, nil, clock(9, 15), clock(14, 15), clock(15, 15), Unknown, Low},
		{"bid only", bidOnly, nil, clock(9, 15), clock(14, 15), clock(15, 15), Unknown, Low},
	} {
		births := Births{}
		births.Add(moment(tt.before, tt.others...), moment(clock(10, 15), append(tt.others, tt.listing)...))
		got := Exits(auction.KindRegular, moment(tt.from, append(tt.others, tt.listing)...), moment(tt.to, tt.others...), births)
		if len(got) != 1 || got[0].Outcome != tt.outcome || got[0].Confidence != tt.confidence || got[0].Units != 1 {
			t.Errorf("%s: got %+v, want %s with confidence %d", tt.name, got, tt.outcome, tt.confidence)
		}
	}
}

func TestExitsOfCommodities(t *testing.T) {
	first := moment(clock(10, 15), commodityID(1, 200, 50), commodityID(2, 30, 60), commodityID(3, 40, 70))
	births := Births{}
	births.Add(moment(clock(9, 15)), first)
	// Listing 1 is bought in part, so 2 can't have been bought. 3 stays.
	got := Exits(auction.KindCommodity, first, moment(clock(11, 15), commodityID(1, 150, 50), commodityID(3, 40, 70)), births)
	if len(got) != 2 || got[0].Units != 50 || got[0].Outcome != Sold || got[0].Confidence != High ||
		got[1].Units != 30 || got[1].Outcome != NotSold || got[1].Confidence != Medium {
		t.Errorf("got %+v, want 50 sold for sure and 30 not sold", got)
	}
	// Everything up to 3 is bought.
	got = Exits(auction.KindCommodity, first, moment(clock(11, 15), commodityID(3, 40, 70)), births)
	if len(got) != 2 || got[0].Outcome != Sold || got[0].Units != 200 || got[1].Outcome != Sold || got[1].Confidence != Medium {
		t.Errorf("got %+v, want both sold", got)
	}
}

func commodityID(id int64, qty int32, price int64) auction.Listing {
	l := commodity(1, qty, price)
	l.ID, l.TimeLeft = id, long
	return l
}

func TestExitsOfMostListings(t *testing.T) {
	var all []auction.Listing
	for i := range int64(100) {
		all = append(all, commodityID(i+1, 10, 100+i))
	}
	births := Births{}
	births.Add(moment(clock(9, 15)), moment(clock(10, 15), all...))
	count := func(left []auction.Listing) (unknown int) {
		for _, e := range Exits(auction.KindCommodity, moment(clock(10, 15), all...), moment(clock(11, 15), left...), births) {
			if e.Outcome == Unknown {
				unknown++
			}
		}
		return unknown
	}
	if got := count(all[50:]); got != 0 {
		t.Errorf("half gone: %d unknown, want 0", got)
	}
	if got := count(all[51:]); got != 51 {
		t.Errorf("more than half gone: %d unknown, want 51", got)
	}
}

func TestBirthsKeepTheFirst(t *testing.T) {
	a := gear(1, 900, long)
	b := Births{}
	b.Add(moment(clock(9, 15)), moment(clock(10, 15), a))
	a.TimeLeft = medium
	b.Add(moment(clock(12, 15)), moment(clock(13, 15), a)) // back after a gap
	if got := b[1]; !got.Seen.Equal(clock(10, 15)) || got.TimeLeft != long {
		t.Errorf("got %+v, want the first time it was seen", got)
	}
}

// score is how the guesses compare with the truth, in units.
type score struct {
	guessed, right int64 // guessed as sold, and of those really sold
	sold           int64 // really sold, from listings that were in a snapshot
	unseen         int64 // really sold, but never in a snapshot
	unknown, left  int64 // left without a guess, and left in all
}

func scoreMarket(m markettest.Market, kind auction.Kind) score {
	var s score
	births := Births{}
	var previous Moment
	events := m.Events
	for _, snap := range m.Snapshots {
		current := moment(snap.At, snap.Listings...)
		sold := map[int64]int64{}
		for len(events) > 0 && !events[0].At.After(snap.At) {
			if e := events[0]; e.Outcome == markettest.Sold {
				sold[e.Listing.ID] += int64(e.Units)
			}
			events = events[1:]
		}
		births.Add(previous, current)
		for _, e := range Exits(kind, previous, current, births) {
			s.left += int64(e.Units)
			switch e.Outcome {
			case Sold:
				s.guessed += int64(e.Units)
				s.right += min(int64(e.Units), sold[e.Listing.ID])
			case Unknown:
				s.unknown += int64(e.Units)
			}
		}
		for id, units := range sold {
			if _, seen := previous.Listings[id]; seen {
				s.sold += units
			} else {
				s.unseen += units
			}
		}
		previous = current
	}
	return s
}

// The limits are a little under what the rules reach today, to catch a change
// that makes them worse. They say nothing about the real market.
func TestExitsAgainstMadeUpMarket(t *testing.T) {
	for kind, atLeast := range map[auction.Kind]struct{ right, found float64 }{
		auction.KindRegular:   {right: 93, found: 75},
		auction.KindCommodity: {right: 94, found: 95},
	} {
		var all score
		for seed := range uint64(5) {
			s := scoreMarket(markettest.New(markettest.Config{Seed: seed, Kind: kind, Items: 30, Hours: 168}), kind)
			all.guessed += s.guessed
			all.right += s.right
			all.sold += s.sold
			all.unseen += s.unseen
			all.unknown += s.unknown
			all.left += s.left
		}
		percent := func(a, b int64) float64 { return 100 * float64(a) / float64(b) }
		t.Logf("%s: of units guessed sold, %.1f%% were; of units sold, %.1f%% were guessed; %.1f%% of what left is unknown; %.1f%% of sales were never in a snapshot",
			kind, percent(all.right, all.guessed), percent(all.right, all.sold), percent(all.unknown, all.left), percent(all.unseen, all.unseen+all.sold))
		if right, found := percent(all.right, all.guessed), percent(all.right, all.sold); right < atLeast.right || found < atLeast.found {
			t.Errorf("%s: %.1f%% right and %.1f%% found, want at least %v", kind, right, found, atLeast)
		}
	}
}
