// Package markettest makes up an auction house where it's known what sold, what
// expired and what was cancelled, to check guesses about sales against. It is
// for tests only: the linter refuses it anywhere else (.golangci.yml).
//
// The numbers are invented. Good results here show that the logic works, not
// that it's right about the real market.
package markettest

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// Config says what market to make up. The same Config always gives the same
// market.
type Config struct {
	Seed  uint64
	Kind  auction.Kind
	Items int // the first is traded most, the last hardly ever
	Hours int // snapshots, one an hour
}

// Market is what the API would have shown, and what really happened.
type Market struct {
	// Snapshots are hourly, oldest first. To make up missed runs, leave some
	// out. TimeLeft is the band at that moment, as the API sends it.
	Snapshots []Snapshot
	// Events are in order, from the first snapshot to the last. They include
	// listings that came and went between two snapshots.
	Events []Event
}

// Snapshot is every listing at one time, by ID.
type Snapshot struct {
	At       time.Time
	Listings []auction.Listing
}

// Outcome is why units left the auction house.
type Outcome string

// The outcomes. A cancelled listing may come back cheaper under a new ID.
const (
	Sold      Outcome = "sold"
	Expired   Outcome = "expired"
	Cancelled Outcome = "cancelled"
)

// Event is units of one listing leaving. A commodity listing can have several
// sales before it's gone.
type Event struct {
	At        time.Time
	Outcome   Outcome
	Listing   auction.Listing // before the event
	Units     int32
	UnitPrice int64 // copper; the winning bid if it was won by bid, 0 if it had no buyout and didn't sell
	Posted    time.Time
	Duration  time.Duration
}

// Start is when every market's first snapshot is taken.
var Start = time.Date(2027, 1, 4, 0, 15, 0, 0, time.UTC)

// warmUp fills the house before the first snapshot. It's the longest duration,
// so the first snapshot holds listings of every age.
const warmUp = 24 * time.Hour

// New makes up a market.
func New(c Config) Market {
	s := &sim{rand: rand.New(rand.NewPCG(c.Seed, 0)), kind: c.Kind}
	for i := range c.Items {
		s.items = append(s.items, s.newItem(i))
	}
	var m Market
	end := Start.Add(time.Duration(c.Hours-1) * time.Hour)
	for s.now = Start.Add(-warmUp); !s.now.After(end); s.now = s.now.Add(time.Minute) {
		for _, it := range s.items {
			s.minute(it)
		}
		if s.now.Equal(Start) {
			s.events = nil // what happened before anyone was looking
		}
		if since := s.now.Sub(Start); since >= 0 && since%time.Hour == 0 {
			m.Snapshots = append(m.Snapshots, s.snapshot())
		}
	}
	m.Events = s.events
	return m
}

// sim is the auction house while it runs, one minute at a time.
type sim struct {
	rand   *rand.Rand
	kind   auction.Kind
	now    time.Time
	lastID int64
	items  []*item
	events []Event
}

type item struct {
	id        int32
	bonus     []int32
	fairPrice float64 // copper per unit; what buyers have in mind
	perMinute float64 // chance of a new listing
	open      []*listing
}

type listing struct {
	auction.Listing
	posted    time.Time
	duration  time.Duration
	hasBidder bool // a bid-only listing shows its starting bid before anyone bids
}

func (l *listing) expires() time.Time { return l.posted.Add(l.duration) }

// price is the price per unit, or false if it can only be bid on.
func (l *listing) price() (int64, bool) {
	switch {
	case l.UnitPrice != nil:
		return *l.UnitPrice, true
	case l.Buyout != nil:
		return *l.Buyout, true // regular listings here are always for 1 unit
	}
	return 0, false
}

func (s *sim) newItem(rank int) *item {
	it := &item{
		id:        int32(1000 + rank),
		fairPrice: 200 + s.rand.Float64()*20000,
		perMinute: 0.3 / float64(rank+1), // about 18 an hour for the first
	}
	if s.kind == auction.KindRegular && rank%2 == 1 {
		it.bonus = []int32{int32(50 + rank)}
	}
	return it
}

func (s *sim) chance(p float64) bool { return s.rand.Float64() < p }

// between returns a random number from low up to high.
func (s *sim) between(low, high float64) float64 { return low + s.rand.Float64()*(high-low) }

// minute lets everything happen to one item that can in a minute.
func (s *sim) minute(it *item) {
	s.expire(it)
	if s.chance(it.perMinute) {
		s.post(it, s.quantity())
	}
	if s.chance(it.perMinute * 0.15) {
		s.cancel(it)
	}
	if s.chance(it.perMinute * 0.7) { // fewer buyers than sellers, so some expire
		s.buy(it)
	}
	if s.kind == auction.KindRegular && s.chance(it.perMinute*0.1) {
		s.bid(it)
	}
}

// quantity is how many units a seller lists or a buyer wants.
func (s *sim) quantity() int32 {
	if s.kind == auction.KindRegular {
		return 1
	}
	return 1 + s.rand.Int32N(200)
}

func (s *sim) post(it *item, quantity int32) {
	s.lastID++
	l := &listing{posted: s.now, duration: s.duration(), Listing: auction.Listing{
		ID: s.lastID, ItemID: it.id, BonusLists: it.bonus, Quantity: quantity,
	}}
	price := s.askingPrice(it)
	switch {
	case s.kind == auction.KindCommodity:
		l.UnitPrice = &price
	case s.chance(0.05): // bid only
		l.Bid = &price
	default:
		l.Buyout = &price
	}
	it.open = append(it.open, l)
}

func (s *sim) duration() time.Duration {
	switch r := s.rand.Float64(); {
	case r < 0.1:
		return 2 * time.Hour
	case r < 0.7:
		return 8 * time.Hour
	}
	return 24 * time.Hour
}

// askingPrice is usually just under the cheapest listing, sometimes near what
// the item is worth, and now and then far too much.
func (s *sim) askingPrice(it *item) int64 {
	price := it.fairPrice * s.between(0.8, 1.3)
	if low, ok := cheapest(it); ok && s.chance(0.6) {
		asking, _ := low.price()
		// Nobody undercuts a bargain.
		price = max(float64(asking)*s.between(0.95, 1), it.fairPrice*0.6)
	}
	if s.chance(0.1) {
		price = it.fairPrice * s.between(3, 20)
	}
	return max(1, int64(price))
}

// cheapest returns the listing a buyer would take. Of equal prices it's the
// oldest.
func cheapest(it *item) (*listing, bool) {
	var best *listing
	var low int64
	for _, l := range it.open {
		if price, ok := l.price(); ok && (best == nil || price < low) {
			best, low = l, price
		}
	}
	return best, best != nil
}

// buy sends in one buyer, who takes the cheapest units they can afford.
func (s *sim) buy(it *item) {
	most := int64(it.fairPrice * s.between(0.8, 1.5))
	for want := s.quantity(); want > 0; {
		l, ok := cheapest(it)
		if !ok {
			return
		}
		price, _ := l.price()
		if price > most {
			return
		}
		units := min(want, l.Quantity)
		s.leave(l, Sold, units, price)
		want -= units
		l.Quantity -= units
		if l.Quantity == 0 {
			remove(it, l)
		}
	}
}

// bid raises the bid on a random listing. It stays under the buyout.
func (s *sim) bid(it *item) {
	if len(it.open) == 0 {
		return
	}
	l := it.open[s.rand.IntN(len(it.open))]
	next := max(1, int64(it.fairPrice*0.5))
	if l.Bid != nil {
		next = *l.Bid + *l.Bid/20 + 1
	}
	if buyout, ok := l.price(); ok && next >= buyout {
		return
	}
	l.Bid = &next
	l.hasBidder = true
}

// cancel takes down a random listing. Half the time it's to list it again,
// usually cheaper.
func (s *sim) cancel(it *item) {
	if len(it.open) == 0 {
		return
	}
	l := it.open[s.rand.IntN(len(it.open))]
	price, _ := l.price()
	s.leave(l, Cancelled, l.Quantity, price)
	remove(it, l)
	if s.chance(0.5) {
		s.post(it, l.Quantity)
	}
}

// expire ends the listings whose time is up. The highest bidder wins.
func (s *sim) expire(it *item) {
	for _, l := range slices.Clone(it.open) {
		if s.now.Before(l.expires()) {
			continue
		}
		if l.hasBidder {
			s.leave(l, Sold, l.Quantity, *l.Bid)
		} else {
			price, _ := l.price()
			s.leave(l, Expired, l.Quantity, price)
		}
		remove(it, l)
	}
}

func remove(it *item, l *listing) {
	it.open = slices.DeleteFunc(it.open, func(o *listing) bool { return o == l })
}

func (s *sim) leave(l *listing, why Outcome, units int32, price int64) {
	s.events = append(s.events, Event{
		At: s.now, Outcome: why, Listing: l.Listing, Units: units, UnitPrice: price,
		Posted: l.posted, Duration: l.duration,
	})
}

func (s *sim) snapshot() Snapshot {
	out := Snapshot{At: s.now}
	for _, it := range s.items {
		for _, l := range it.open {
			shown := l.Listing
			shown.TimeLeft = band(l.expires().Sub(s.now))
			out.Listings = append(out.Listings, shown)
		}
	}
	slices.SortFunc(out.Listings, func(a, b auction.Listing) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// band is how the API shows time left (docs/sales-inference.md, not verified).
func band(left time.Duration) int16 {
	switch {
	case left < 30*time.Minute:
		return 1
	case left <= 2*time.Hour:
		return 2
	case left <= 8*time.Hour:
		return 3
	}
	return 4
}
