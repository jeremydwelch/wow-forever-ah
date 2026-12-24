package store

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

func p64(v int64) *int64 { return &v }

func TestSnapshotParams(t *testing.T) {
	at := time.Date(2026, 12, 17, 21, 34, 0, 0, time.UTC)
	got, err := snapshotParams(SnapshotWrite{HouseKey: 3, Kind: auction.KindCommodity, ViaRuleset: 2, FetchedAt: at,
		RowCount: 7, SHA256: []byte{9}, Status: auction.StatusOK})
	if err != nil {
		t.Fatal(err)
	}
	want := db.InsertSnapshotParams{HouseKey: 3, Kind: auction.KindCommodity, FetchedViaRuleset: 2, FetchedAt: at,
		LastModified: nil, RowCount: 7, PayloadSha256: []byte{9}, Status: auction.StatusOK}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if _, err := snapshotParams(SnapshotWrite{RowCount: math.MaxInt32 + 1}); err == nil {
		t.Error("huge row count: want error")
	}
}

func TestVersionRows(t *testing.T) {
	at := time.Date(2026, 12, 17, 21, 34, 0, 0, time.UTC)
	l := auction.Listing{ID: 1, ItemID: 2, BonusLists: []int32{3}, Quantity: 4, UnitPrice: p64(5), Buyout: p64(6), Bid: p64(7), TimeLeft: 2, Extra: []byte(`{}`)}
	got := versionRows(SnapshotWrite{HouseKey: 3, Kind: auction.KindRegular, FetchedAt: at, Changes: auction.Changes{Insert: []auction.Listing{l}}}, 42)
	want := []db.InsertListingVersionsParams{{HouseKey: 3, Kind: auction.KindRegular, ListingID: 1, ItemID: 2, BonusLists: []int32{3},
		Quantity: 4, UnitPrice: p64(5), Buyout: p64(6), Bid: p64(7), TimeLeft: 2, Extra: []byte(`{}`), ValidFromSnapshot: 42, ObservedFrom: at}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if rows := versionRows(SnapshotWrite{}, 1); len(rows) != 0 {
		t.Errorf("no inserts gave %d rows", len(rows))
	}
}

func TestListingFromRow(t *testing.T) {
	row := db.OpenListingsRow{ListingID: 1, ItemID: 2, BonusLists: []int32{3}, Quantity: 4, UnitPrice: p64(5), Buyout: p64(6), Bid: p64(7), TimeLeft: 2, Extra: []byte(`{}`)}
	want := auction.Listing{ID: 1, ItemID: 2, BonusLists: []int32{3}, Quantity: 4, UnitPrice: p64(5), Buyout: p64(6), Bid: p64(7), TimeLeft: 2, Extra: []byte(`{}`)}
	if got := listingFromRow(row); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestToInt16AndToInt32(t *testing.T) {
	if v, err := toInt16(math.MaxInt16, "x"); err != nil || v != math.MaxInt16 {
		t.Errorf("toInt16(max) = %d, %v", v, err)
	}
	if _, err := toInt16(math.MaxInt16+1, "x"); err == nil {
		t.Error("toInt16 overflow: want error")
	}
	if _, err := toInt16(math.MinInt16-1, "x"); err == nil {
		t.Error("toInt16 underflow: want error")
	}
	if v, err := toInt32(math.MinInt32, "x"); err != nil || v != math.MinInt32 {
		t.Errorf("toInt32(min) = %d, %v", v, err)
	}
	if _, err := toInt32(math.MaxInt32+1, "x"); err == nil {
		t.Error("toInt32 overflow: want error")
	}
}

func TestNilIfEmptyAndNilIfZero(t *testing.T) {
	if nilIfEmpty("") != nil || *nilIfEmpty("a") != "a" {
		t.Error("nilIfEmpty")
	}
	at := time.Unix(1, 0)
	if nilIfZero(time.Time{}) != nil || !nilIfZero(at).Equal(at) {
		t.Error("nilIfZero")
	}
}
