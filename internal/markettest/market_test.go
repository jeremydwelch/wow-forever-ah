package markettest

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestSameSeedSameMarket(t *testing.T) {
	c := Config{Seed: 1, Kind: auction.KindRegular, Items: 5, Hours: 12}
	first := New(c)
	if !reflect.DeepEqual(first, New(c)) {
		t.Error("the same config gave two different markets")
	}
	c.Seed = 2
	if reflect.DeepEqual(first, New(c)) {
		t.Error("another seed gave the same market")
	}
}

// The events must explain every difference between two snapshots.
func TestEventsExplainSnapshots(t *testing.T) {
	for _, kind := range auction.Kinds {
		t.Run(kind.String(), func(t *testing.T) {
			m := New(Config{Seed: 1, Kind: kind, Items: 10, Hours: 72})
			if len(m.Snapshots) != 72 {
				t.Fatalf("%d snapshots, want 72", len(m.Snapshots))
			}
			events := m.Events
			for i := 1; i < len(m.Snapshots); i++ {
				before, after := units(m.Snapshots[i-1]), units(m.Snapshots[i])
				for len(events) > 0 && !events[0].At.After(m.Snapshots[i].At) {
					e := events[0]
					events = events[1:]
					if _, seen := before[e.Listing.ID]; seen {
						before[e.Listing.ID] -= e.Units
					}
				}
				for id, left := range before {
					if after[id] != left {
						t.Fatalf("snapshot %d, listing %d: %d units, but the events leave %d", i, id, after[id], left)
					}
				}
			}
			if len(events) != 0 {
				t.Errorf("%d events after the last snapshot", len(events))
			}
		})
	}
}

func units(s Snapshot) map[int64]int32 {
	out := map[int64]int32{}
	for _, l := range s.Listings {
		out[l.ID] = l.Quantity
	}
	return out
}

func TestEventTimes(t *testing.T) {
	m := New(Config{Seed: 1, Kind: auction.KindRegular, Items: 10, Hours: 72})
	last := Start
	for _, e := range m.Events {
		age := e.At.Sub(e.Posted)
		if age > e.Duration || (e.Outcome == Expired) != (age == e.Duration) && e.Outcome != Sold {
			t.Errorf("%s after %v of %v", e.Outcome, age, e.Duration)
		}
		if e.At.Before(last) {
			t.Errorf("event at %v comes after one at %v", e.At, last)
		}
		last = e.At
	}
}

// Tests of the sale rules need every case to turn up.
func TestMarketHasEveryCase(t *testing.T) {
	for _, kind := range auction.Kinds {
		seen := map[string]bool{}
		m := New(Config{Seed: 1, Kind: kind, Items: 10, Hours: 72})
		for _, e := range m.Events {
			seen[string(e.Outcome)] = true
			seen["part sold"] = seen["part sold"] || e.Outcome == Sold && e.Units < e.Listing.Quantity
			seen["won by bid"] = seen["won by bid"] || e.Outcome == Sold && e.At.Sub(e.Posted) == e.Duration
			seen["never in a snapshot"] = seen["never in a snapshot"] ||
				e.Posted.After(Start) && e.Posted.Sub(Start)/time.Hour == e.At.Sub(Start)/time.Hour && e.Posted.Sub(Start)%time.Hour != 0
		}
		bands := map[int16]bool{}
		for _, s := range m.Snapshots {
			for _, l := range s.Listings {
				bands[l.TimeLeft] = true
				seen["bid only"] = seen["bid only"] || l.UnitPrice == nil && l.Buyout == nil
			}
		}
		want := map[string]bool{"sold": true, "expired": true, "cancelled": true, "never in a snapshot": true,
			"part sold": kind == auction.KindCommodity, "won by bid": kind == auction.KindRegular, "bid only": kind == auction.KindRegular}
		if !reflect.DeepEqual(seen, want) {
			t.Errorf("%s: cases %v, want %v", kind, seen, want)
		}
		if len(bands) != 4 {
			t.Errorf("%s: time left bands %v, want all four", kind, bands)
		}
	}
}
