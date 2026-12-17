package blizzard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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
	// Extra holds fields this struct doesn't know, verbatim, so nothing the
	// API sends is lost. If the item object has unknown fields, Extra["item"]
	// is the whole item object. Set by DecodeAuctions only.
	Extra map[string]json.RawMessage `json:"-"`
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

// ParseAuctions decodes a whole document in memory, with shape statistics
// for the probe. The scraper uses DecodeAuctions instead.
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

// DecodeAuctions reads an auctions or commodities document and calls fn for
// each listing, in order, without building the whole list in memory. found is
// false when the document has no auctions array (an empty house). An error
// from fn stops decoding and is returned as is.
func DecodeAuctions(r io.Reader, fn func(Auction) error) (found bool, err error) {
	dec := json.NewDecoder(r)
	if err := expectDelim(dec, '{'); err != nil {
		return false, err
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return found, fmt.Errorf("auctions document: %w", err)
		}
		if key != "auctions" {
			if err := skipValue(dec); err != nil {
				return found, err
			}
			continue
		}
		found = true
		if err := decodeAuctionArray(dec, fn); err != nil {
			return found, err
		}
	}
	return found, expectDelim(dec, '}')
}

// decodeAuctionArray reads a JSON array of listings, calling fn for each.
func decodeAuctionArray(dec *json.Decoder, fn func(Auction) error) error {
	if err := expectDelim(dec, '['); err != nil {
		return err
	}
	for i := 0; dec.More(); i++ {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return fmt.Errorf("auction %d: %w", i, err)
		}
		a, err := parseAuction(raw)
		if err != nil {
			return fmt.Errorf("auction %d: %w", i, err)
		}
		if err := fn(a); err != nil {
			return err
		}
	}
	return expectDelim(dec, ']')
}

// parseAuction decodes one listing, keeping unknown fields in Extra.
func parseAuction(raw json.RawMessage) (Auction, error) {
	var a Auction
	if err := json.Unmarshal(raw, &a); err != nil {
		return Auction{}, err
	}
	extra, err := unknownFields(raw)
	if err != nil {
		return Auction{}, err
	}
	a.Extra = extra
	return a, nil
}

var (
	knownAuctionFields = map[string]bool{"id": true, "item": true, "quantity": true, "buyout": true, "unit_price": true, "bid": true, "time_left": true}
	knownItemFields    = map[string]bool{"id": true, "bonus_lists": true}
)

// unknownFields returns the listing's fields that Auction doesn't model, or
// nil if there are none. An item with unknown fields is kept whole as "item".
func unknownFields(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	extra := map[string]json.RawMessage{}
	for k, v := range fields {
		if !knownAuctionFields[k] {
			extra[k] = v
		}
	}
	itemHasExtra, err := hasUnknownKeys(fields["item"], knownItemFields)
	if err != nil {
		return nil, fmt.Errorf("item: %w", err)
	}
	if itemHasExtra {
		extra["item"] = fields["item"]
	}
	if len(extra) == 0 {
		return nil, nil
	}
	return extra, nil
}

// hasUnknownKeys reports whether the JSON object raw has a key not in known.
// An absent value (nil) has none.
func hasUnknownKeys(raw json.RawMessage, known map[string]bool) (bool, error) {
	if raw == nil {
		return false, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false, err
	}
	for k := range obj {
		if !known[k] {
			return true, nil
		}
	}
	return false, nil
}

// expectDelim reads the next token and checks that it is want.
func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("auctions document: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return fmt.Errorf("auctions document: got %v, want %q", tok, want)
	}
	return nil
}

// skipValue reads and discards the next value.
func skipValue(dec *json.Decoder) error {
	var discard json.RawMessage
	if err := dec.Decode(&discard); err != nil {
		return fmt.Errorf("auctions document: %w", err)
	}
	return nil
}
