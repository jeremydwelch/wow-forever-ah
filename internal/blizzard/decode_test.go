package blizzard

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func ptr(v int64) *int64 { return &v }

// decodeAll collects every listing DecodeAuctions yields.
func decodeAll(t *testing.T, doc string) ([]Auction, bool, error) {
	t.Helper()
	var got []Auction
	found, err := DecodeAuctions(strings.NewReader(doc), func(a Auction) error {
		got = append(got, a)
		return nil
	})
	return got, found, err
}

func TestDecodeAuctionsRegular(t *testing.T) {
	got, found, err := decodeAll(t, string(fixture(t, "auctions_regular.json")))
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	want := []Auction{
		{ID: 1001, Item: AuctionItem{ID: 2589}, Quantity: 20, Buyout: ptr(4000), TimeLeft: "LONG"},
		{ID: 1002, Item: AuctionItem{ID: 15234, BonusLists: []int64{1201, 6646}}, Quantity: 1, Buyout: ptr(1250000), Bid: ptr(1000000), TimeLeft: "SHORT"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestDecodeAuctionsCommodities(t *testing.T) {
	got, found, err := decodeAll(t, string(fixture(t, "auctions_commodities.json")))
	if err != nil || !found || len(got) != 2 {
		t.Fatalf("got %d listings, found %v, err %v", len(got), found, err)
	}
	if *got[0].UnitPrice != 35 || got[0].Buyout != nil || got[0].Extra != nil {
		t.Errorf("first listing = %+v", got[0])
	}
}

func TestDecodeAuctionsEmptyHouse(t *testing.T) {
	got, found, err := decodeAll(t, string(fixture(t, "auctions_empty.json")))
	if err != nil || found || len(got) != 0 {
		t.Errorf("got %d listings, found %v, err %v; want none, not found", len(got), found, err)
	}
}

func TestDecodeAuctionsEmptyArrayIsFound(t *testing.T) {
	got, found, err := decodeAll(t, `{"auctions":[]}`)
	if err != nil || !found || len(got) != 0 {
		t.Errorf("got %d listings, found %v, err %v", len(got), found, err)
	}
}

func TestDecodeAuctionsSkipsOtherKeys(t *testing.T) {
	doc := `{"_links":{"self":{"href":"x"}},"auctions":[{"id":1,"item":{"id":2},"quantity":1,"buyout":5,"time_left":"LONG"}],"connected_realm":{"x":[1,2]}}`
	got, found, err := decodeAll(t, doc)
	if err != nil || !found || len(got) != 1 || got[0].ID != 1 {
		t.Errorf("got %+v, found %v, err %v", got, found, err)
	}
}

func TestDecodeAuctionsKeepsUnknownFields(t *testing.T) {
	doc := `{"auctions":[{"id":1,"item":{"id":2,"modifiers":[{"type":9}]},"quantity":1,"buyout":5,"time_left":"LONG","pet_level":3}]}`
	got, _, err := decodeAll(t, doc)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]json.RawMessage{
		"pet_level": json.RawMessage(`3`),
		"item":      json.RawMessage(`{"id":2,"modifiers":[{"type":9}]}`),
	}
	if !reflect.DeepEqual(got[0].Extra, want) {
		t.Errorf("Extra = %s, want %s", got[0].Extra, want)
	}
}

func TestDecodeAuctionsStopsOnCallbackError(t *testing.T) {
	stop := errors.New("stop")
	calls := 0
	_, err := DecodeAuctions(bytes.NewReader(fixture(t, "auctions_regular.json")), func(Auction) error {
		calls++
		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("err %v after %d calls; want stop after 1", err, calls)
	}
}

func TestDecodeAuctionsMalformed(t *testing.T) {
	for name, doc := range map[string]string{
		"not an object":      `[1,2]`,
		"truncated":          `{"auctions":[{"id":1`,
		"auctions not array": `{"auctions":{"id":1}}`,
		"bad listing type":   `{"auctions":[{"id":"one"}]}`,
		"item not object":    `{"auctions":[{"id":1,"item":7}]}`,
		"empty input":        ``,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := decodeAll(t, doc); err == nil {
				t.Error("want error")
			}
		})
	}
}

func TestUnknownFields(t *testing.T) {
	tests := []struct {
		name, raw string
		want      []string // keys of the result; nil = no extra
	}{
		{"all known", `{"id":1,"item":{"id":2,"bonus_lists":[3]},"quantity":1,"buyout":5,"bid":4,"unit_price":1,"time_left":"LONG"}`, nil},
		{"no item", `{"id":1}`, nil},
		{"unknown top-level", `{"id":1,"new_field":true}`, []string{"new_field"}},
		{"unknown in item", `{"id":1,"item":{"id":2,"context":5}}`, []string{"item"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := unknownFields(json.RawMessage(tt.raw))
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for k := range got {
				keys = append(keys, k)
			}
			if !reflect.DeepEqual(keys, tt.want) {
				t.Errorf("keys = %v, want %v", keys, tt.want)
			}
		})
	}
}

func TestHasUnknownKeys(t *testing.T) {
	known := map[string]bool{"id": true}
	tests := []struct {
		raw  json.RawMessage
		want bool
	}{
		{nil, false},
		{json.RawMessage(`{}`), false},
		{json.RawMessage(`{"id":1}`), false},
		{json.RawMessage(`{"id":1,"x":2}`), true},
	}
	for _, tt := range tests {
		if got, err := hasUnknownKeys(tt.raw, known); err != nil || got != tt.want {
			t.Errorf("hasUnknownKeys(%s) = %v, %v; want %v", tt.raw, got, err, tt.want)
		}
	}
	if _, err := hasUnknownKeys(json.RawMessage(`[1]`), known); err == nil {
		t.Error("array: want error")
	}
}
