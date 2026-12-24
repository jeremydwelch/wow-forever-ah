package store_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
)

// The Phase 1 acceptance test (PLAN.md, Phases): API document -> decode -> store ->
// rebuild gives back the document's own JSON, for both kinds of listing.
func TestRecordedPayloadRoundTrip(t *testing.T) {
	for _, tt := range []struct {
		file string
		kind auction.Kind
	}{
		{"auctions_regular.json", auction.KindRegular},
		{"auctions_commodities.json", auction.KindCommodity},
	} {
		t.Run(tt.file, func(t *testing.T) {
			raw, owner, base := newRaw(t)
			key := houseKey(t, raw, 114, base)
			doc, err := os.ReadFile(filepath.Join("..", "blizzard", "testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			listings := decodePayload(t, doc)
			want := payloadAuctions(t, doc)

			first := ingestKind(t, raw, key, tt.kind, base, listings)
			ingestKind(t, raw, key, tt.kind, base.Add(time.Hour), listings[1:]) // one listing leaves
			last := ingestKind(t, raw, key, tt.kind, base.Add(2*time.Hour), listings)

			for name, id := range map[string]int64{"first": first, "last": last} {
				got := auctionsJSON(t, slices.Collect(maps.Values(rebuildKind(t, owner, key, tt.kind, id))))
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s snapshot rebuilt as\n%v\nwant\n%v", name, got, want)
				}
			}
		})
	}
}

// decodePayload runs the scraper's decoding steps on an API document.
func decodePayload(t *testing.T, doc []byte) []auction.Listing {
	t.Helper()
	var out []auction.Listing
	found, err := blizzard.DecodeAuctions(bytes.NewReader(doc), func(a blizzard.Auction) error {
		l, err := ingest.FromAuction(a)
		out = append(out, l)
		return err
	})
	if err != nil || !found || len(out) < 2 {
		t.Fatalf("decoded %d listings, found %v, err %v", len(out), found, err)
	}
	return out
}

// payloadAuctions returns a document's listings by ID, as generic JSON that
// owes nothing to our own types.
func payloadAuctions(t *testing.T, doc []byte) map[float64]any {
	t.Helper()
	var d struct {
		Auctions []map[string]any `json:"auctions"`
	}
	if err := json.Unmarshal(doc, &d); err != nil {
		t.Fatal(err)
	}
	byID := map[float64]any{}
	for _, a := range d.Auctions {
		byID[a["id"].(float64)] = a
	}
	return byID
}

// auctionsJSON turns stored listings back into the API's JSON shape.
func auctionsJSON(t *testing.T, listings []auction.Listing) map[float64]any {
	t.Helper()
	auctions := make([]map[string]any, len(listings))
	for i, l := range listings {
		auctions[i] = auctionJSON(t, l)
	}
	doc, err := json.Marshal(map[string]any{"auctions": auctions})
	if err != nil {
		t.Fatal(err)
	}
	return payloadAuctions(t, doc)
}

func auctionJSON(t *testing.T, l auction.Listing) map[string]any {
	t.Helper()
	item := map[string]any{"id": l.ItemID}
	if l.BonusLists != nil {
		item["bonus_lists"] = l.BonusLists
	}
	a := map[string]any{"id": l.ID, "item": item, "quantity": l.Quantity,
		"time_left": []string{"", "SHORT", "MEDIUM", "LONG", "VERY_LONG"}[l.TimeLeft]}
	for name, v := range map[string]*int64{"unit_price": l.UnitPrice, "buyout": l.Buyout, "bid": l.Bid} {
		if v != nil {
			a[name] = *v
		}
	}
	if l.Extra != nil { // fields we don't model, verbatim
		if err := json.Unmarshal(l.Extra, &a); err != nil {
			t.Fatal(err)
		}
	}
	return a
}
