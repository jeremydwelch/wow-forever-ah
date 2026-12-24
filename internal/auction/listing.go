package auction

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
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
