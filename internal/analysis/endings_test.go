package analysis

import (
	"reflect"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestBandOf(t *testing.T) {
	for price, want := range map[int64]PriceBand{
		90: AtLowest, 100: AtLowest, 101: Above0, 105: Above0, 106: Above5, 110: Above5, 111: Above10, 125: Above10, 126: Above25,
	} {
		if got := bandOf(price, 100); got != want {
			t.Errorf("%d against 100: got %d, want %d", price, got, want)
		}
	}
}

func TestSetBands(t *testing.T) {
	snaps := []SnapshotTime{{10, clock(10, 15)}, {11, clock(11, 15)}, {12, clock(12, 15)}}
	version := func(id, price, from, to int64) ListingVersion {
		return ListingVersion{Listing: gear(id, price, long), From: from, To: to}
	}
	bidOnly := version(6, 0, 11, 0)
	bidOnly.Listing.Buyout = nil
	versions := []ListingVersion{
		version(1, 100, 10, 12), // gone by 12
		version(2, 104, 11, 0),
		version(3, 120, 12, 0), // 104 is the lowest by then
		version(4, 90, 12, 0),
		version(5, 100, 9, 0), // before snaps
		bidOnly,
	}
	versions[4].Listing.ItemID = 11
	births := Births{5: {Seen: clock(9, 15)}}
	for id, h := range map[int64]int{1: 10, 2: 11, 3: 12, 4: 12, 6: 11} {
		births[id] = Birth{Seen: clock(h, 15)}
	}
	births.SetBands(versions, snaps)
	got := map[int64]PriceBand{}
	for id, b := range births {
		got[id] = b.Band
	}
	// 3 is compared with 4, which was first seen with it.
	if want := map[int64]PriceBand{1: AtLowest, 2: Above0, 3: Above25, 4: AtLowest, 5: BandUnknown, 6: BandUnknown}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEndings(t *testing.T) {
	known := Birth{After: clock(9, 15), Seen: clock(10, 15), TimeLeft: long, Band: Above5}
	day := known
	day.TimeLeft, day.Band = 4, AtLowest
	exit := func(units int32, o Outcome, listed time.Duration, b Birth) Exit {
		return Exit{Listing: commodity(1, units, 70), Units: units, Outcome: o, Listed: listed, Birth: b}
	}
	got := endingsOf([]Exit{
		exit(5, NotSold, 8*time.Hour, known),
		exit(2, Sold, time.Hour, known), exit(3, Sold, 62*time.Minute, known),
		exit(1, Sold, 2*time.Hour, known),
		exit(4, NotSold, 24*time.Hour, day),
		exit(7, Unknown, 0, Birth{Seen: clock(10, 15), TimeLeft: long, Band: AtLowest}), // age unknown
	})
	want := []Ending{{1312, 5}, {1322, 1}, {2143, 4}, {2332, 5}, {3000, 7}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRelists(t *testing.T) {
	births := Births{}
	before := []auction.Listing{commodityID(1, 20, 50), commodityID(2, 20, 55), commodityID(3, 20, 60), commodityID(4, 5, 70), commodityID(5, 30, 80), commodityID(6, 9, 90)}
	previous := moment(clock(10, 15), before...)
	addBirths(births, moment(clock(9, 15)), previous)
	current := moment(clock(11, 15),
		commodityID(5, 10, 80),                           // 20 of it sold: part of a listing is never a relist
		commodityID(6, 9, 90),                            // still there
		commodityID(10, 20, 54), commodityID(11, 20, 54), // explain 2 and 3; 1 was cheaper
		commodityID(12, 4, 60)) // another quantity than 4
	got := map[int64]bool{}
	for _, e := range Exits(auction.KindCommodity, previous, current, births) {
		if e.Outcome != Sold {
			t.Errorf("listing %d: %s, want sold", e.Listing.ID, e.Outcome)
		}
		got[e.Listing.ID] = e.Relisted
	}
	if want := map[int64]bool{1: false, 2: true, 3: true, 4: false, 5: false}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
