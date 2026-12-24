// Package ingest turns API listings into raw.listing_versions rows and works
// out what changed between snapshots. It is pure: no database, no HTTP.
package ingest

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// FromAuction converts one decoded API listing.
func FromAuction(a blizzard.Auction) (auction.Listing, error) {
	itemID, err := toInt32(a.Item.ID, "item id")
	if err != nil {
		return auction.Listing{}, err
	}
	qty, err := toInt32(a.Quantity, "quantity")
	if err != nil {
		return auction.Listing{}, err
	}
	bonus, err := toInt32s(a.Item.BonusLists, "bonus list")
	if err != nil {
		return auction.Listing{}, err
	}
	tl, err := TimeLeftCode(a.TimeLeft)
	if err != nil {
		return auction.Listing{}, err
	}
	extra, err := extraJSON(a.Extra)
	if err != nil {
		return auction.Listing{}, err
	}
	return auction.Listing{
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
