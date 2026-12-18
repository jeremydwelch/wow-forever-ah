// Package ingest turns API listings into raw.listing_versions rows and works
// out what changed between snapshots. It is pure: no database, no HTTP.
package ingest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// Listing is one listing as stored in raw.listing_versions. Field types match
// the columns; nil pointers and slices are SQL NULLs.
type Listing struct {
	ID         int64
	ItemID     int32
	BonusLists []int32 // nil = field absent; order preserved
	Quantity   int32
	UnitPrice  *int64 // copper; commodities
	Buyout     *int64 // copper; regular, whole listing; nil = bid-only
	Bid        *int64 // copper
	TimeLeft   int16  // 1 SHORT, 2 MEDIUM, 3 LONG, 4 VERY_LONG; the band when the version started
	Extra      []byte // JSON object of fields blizzard.Auction doesn't model; nil = none
}

// FromAuction converts one decoded API listing.
func FromAuction(a blizzard.Auction) (Listing, error) {
	itemID, err := toInt32(a.Item.ID, "item id")
	if err != nil {
		return Listing{}, err
	}
	qty, err := toInt32(a.Quantity, "quantity")
	if err != nil {
		return Listing{}, err
	}
	bonus, err := toInt32s(a.Item.BonusLists, "bonus list")
	if err != nil {
		return Listing{}, err
	}
	tl, err := TimeLeftCode(a.TimeLeft)
	if err != nil {
		return Listing{}, err
	}
	extra, err := extraJSON(a.Extra)
	if err != nil {
		return Listing{}, err
	}
	return Listing{
		ID: a.ID, ItemID: itemID, BonusLists: bonus, Quantity: qty,
		UnitPrice: a.UnitPrice, Buyout: a.Buyout, Bid: a.Bid,
		TimeLeft: tl, Extra: extra,
	}, nil
}

// TimeLeftCode maps the API's time_left band to its stored code.
func TimeLeftCode(s string) (int16, error) {
	switch s {
	case "SHORT":
		return 1, nil
	case "MEDIUM":
		return 2, nil
	case "LONG":
		return 3, nil
	case "VERY_LONG":
		return 4, nil
	}
	return 0, fmt.Errorf("unknown time_left %q", s)
}

// toInt32 narrows v, failing if it doesn't fit an integer column.
func toInt32(v int64, field string) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%s %d out of range", field, v)
	}
	return int32(v), nil
}

// toInt32s narrows each value. nil stays nil, so "absent" is kept.
func toInt32s(vs []int64, field string) ([]int32, error) {
	if vs == nil {
		return nil, nil
	}
	out := make([]int32, len(vs))
	for i, v := range vs {
		n, err := toInt32(v, field)
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

// extraJSON encodes unknown fields as one JSON object, or nil if there are
// none. Keys come out sorted, so equal fields give equal bytes.
func extraJSON(extra map[string]json.RawMessage) ([]byte, error) {
	if len(extra) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(extra)
	if err != nil {
		return nil, fmt.Errorf("extra fields: %w", err)
	}
	return b, nil
}

// Same reports whether two versions of a listing are identical, so no new
// version is needed. TimeLeft is ignored: the band only counts down, and a
// new version for each step was over a third of all versions stored.
func (l Listing) Same(o Listing) bool {
	return l.ID == o.ID &&
		l.ItemID == o.ItemID &&
		slices.Equal(l.BonusLists, o.BonusLists) &&
		(l.BonusLists == nil) == (o.BonusLists == nil) &&
		l.Quantity == o.Quantity &&
		sameInt64(l.UnitPrice, o.UnitPrice) &&
		sameInt64(l.Buyout, o.Buyout) &&
		sameInt64(l.Bid, o.Bid) &&
		sameJSON(l.Extra, o.Extra)
}

// sameJSON compares JSON by meaning, not bytes: Postgres jsonb reorders keys
// and changes spacing, so stored and freshly encoded extras differ as bytes.
// nil (no extra fields) only equals nil. Invalid JSON is never the same.
func sameJSON(a, b []byte) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if bytes.Equal(a, b) {
		return true
	}
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// sameInt64 compares optional values: both absent, or both present and equal.
func sameInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
