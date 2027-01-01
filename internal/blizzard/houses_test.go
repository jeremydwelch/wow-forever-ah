package blizzard

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestAuctionsPath(t *testing.T) {
	tests := []struct {
		kind auction.Kind
		want string
	}{
		{auction.KindRegular, "/data/wow/ruleset/2/auctions/114"},
		{auction.KindCommodity, "/data/wow/ruleset/2/auctions/114/commodities"},
	}
	for _, tt := range tests {
		if got := AuctionsPath(2, 114, tt.kind); got != tt.want {
			t.Errorf("AuctionsPath(%v) = %q, want %q", tt.kind, got, tt.want)
		}
	}
}

func TestParseHouses(t *testing.T) {
	got, err := parseHouses(Entry{ID: 2, Name: "Normal"}, fixture(t, "auctions_index.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []auction.House{
		{RulesetID: 2, RulesetName: "Normal", HouseID: 110, HouseName: "Alliance Auction House"},
		{RulesetID: 2, RulesetName: "Normal", HouseID: 113, HouseName: "Horde Auction House"},
		{RulesetID: 2, RulesetName: "Normal", HouseID: 116, HouseName: "Blackwater Auction House"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseHousesSkipsEntriesWithoutID(t *testing.T) {
	body := []byte(`{"auctions":[{"key":{"href":"https://h/no/id/here"},"name":"Mystery"}]}`)
	got, err := parseHouses(Entry{ID: 2}, body)
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v; want no houses", got, err)
	}
}

func TestParseHousesBadJSON(t *testing.T) {
	if _, err := parseHouses(Entry{ID: 2}, []byte(`{`)); err == nil {
		t.Error("want error")
	}
}

func TestRulesetsAndAuctionHouses(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data/wow/ruleset/index":
			_, _ = w.Write([]byte(`{"rulesets":[{"key":{"href":"https://h/data/wow/ruleset/2"},"id":2,"name":"Normal"}]}`))
		case "/data/wow/ruleset/2/auctions/index":
			_, _ = w.Write(fixture(t, "auctions_index.json"))
		default:
			http.NotFound(w, r)
		}
	})
	c := f.client(t, "secret")
	ctx := context.Background()

	rulesets, err := c.Rulesets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rulesets) != 1 || rulesets[0].ID != 2 || rulesets[0].Name != "Normal" {
		t.Fatalf("rulesets = %+v", rulesets)
	}
	houses, err := c.AuctionHouses(ctx, rulesets[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(houses) != 3 || houses[0].RulesetName != "Normal" {
		t.Errorf("houses = %+v", houses)
	}
}

func TestAuctionHousesNotFoundIsStatusError(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	_, err := f.client(t, "secret").AuctionHouses(context.Background(), Entry{ID: 9})
	var se *StatusError
	if !errors.As(err, &se) || se.Status != http.StatusNotFound {
		t.Fatalf("err = %v, want *StatusError 404", err)
	}
	if se.Error() == "" {
		t.Error("empty message")
	}
}

func TestRuleset(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data/wow/ruleset/2":
			_, _ = w.Write([]byte(`{"id":2,"name":"Normal","status":{"type":"UP","name":"Up"}}`))
		case "/data/wow/ruleset/3":
			_, _ = w.Write([]byte(`{"id":3,"name":{"en_US":"Roleplay"},"status":"UP"}`))
		default:
			http.NotFound(w, r)
		}
	})
	c := f.client(t, "secret")
	for _, want := range []Ruleset{{2, "Normal", "UP"}, {3, "Roleplay", "UP"}} {
		if got, err := c.Ruleset(context.Background(), want.ID); err != nil || got != want {
			t.Errorf("got %+v, %v; want %+v", got, err, want)
		}
	}
	if _, err := c.Ruleset(context.Background(), 4); !IsNotFound(err) {
		t.Errorf("missing ruleset: got %v, want not found", err)
	}
}
