package blizzard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// Auction is one listing from an auctions or commodities document. Optional
// fields are pointers because absent is not the same as zero.
type Auction struct {
	ID        int64       `json:"id"`
	Item      AuctionItem `json:"item"`
	Quantity  int64       `json:"quantity"`
	Buyout    *int64      `json:"buyout,omitempty"`     // regular: whole listing, copper
	UnitPrice *int64      `json:"unit_price,omitempty"` // commodity: per unit, copper
	Bid       *int64      `json:"bid,omitempty"`
	TimeLeft  string      `json:"time_left"` // SHORT, MEDIUM, LONG, VERY_LONG
}

// AuctionItem identifies the item and its variant.
type AuctionItem struct {
	ID         int64   `json:"id"`
	BonusLists []int64 `json:"bonus_lists,omitempty"`
}

// PerUnit returns the per-unit asking price: unit_price for commodities,
// buyout / quantity for regular listings.
func (a Auction) PerUnit() (int64, bool) {
	switch {
	case a.UnitPrice != nil:
		return *a.UnitPrice, true
	case a.Buyout != nil && a.Quantity > 0:
		return *a.Buyout / a.Quantity, true
	}
	return 0, false
}

// AuctionsDoc is a parsed auctions/commodities response plus facts about its
// shape, which the discovery probe reports.
type AuctionsDoc struct {
	Auctions    []Auction
	RawAuctions []json.RawMessage // as received, to save unmodified samples
	// HasAuctionsKey is false for an empty house (HTTP 200 with no auctions array).
	HasAuctionsKey bool
	TopLevelKeys   []string
	AuctionFields  map[string]int // field name -> listings that have it
	// AuctionsSHA256 hashes the raw auctions array, to spot identical content
	// served under different rulesets.
	AuctionsSHA256 string
}

// ParseAuctions decodes a whole document in memory. That's fine for the
// probe; the scraper will stream-decode instead.
func ParseAuctions(body []byte) (*AuctionsDoc, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, fmt.Errorf("auctions document: %w", err)
	}
	doc := &AuctionsDoc{AuctionFields: map[string]int{}}
	for k := range top {
		doc.TopLevelKeys = append(doc.TopLevelKeys, k)
	}
	sort.Strings(doc.TopLevelKeys)

	raw, ok := top["auctions"]
	if !ok {
		return doc, nil
	}
	doc.HasAuctionsKey = true
	sum := sha256.Sum256(raw)
	doc.AuctionsSHA256 = hex.EncodeToString(sum[:])

	if err := json.Unmarshal(raw, &doc.RawAuctions); err != nil {
		return nil, fmt.Errorf("auctions array: %w", err)
	}
	doc.Auctions = make([]Auction, len(doc.RawAuctions))
	for i, r := range doc.RawAuctions {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(r, &fields); err != nil {
			return nil, fmt.Errorf("auction %d: %w", i, err)
		}
		for k := range fields {
			doc.AuctionFields[k]++
		}
		if err := json.Unmarshal(r, &doc.Auctions[i]); err != nil {
			return nil, fmt.Errorf("auction %d: %w", i, err)
		}
	}
	return doc, nil
}
