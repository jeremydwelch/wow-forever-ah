package blizzard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func TestKindString(t *testing.T) {
	for k, want := range map[Kind]string{KindRegular: "regular", KindCommodity: "commodities", Kind('x'): "Kind(120)"} {
		if got := k.String(); got != want {
			t.Errorf("Kind(%q).String() = %q, want %q", byte(k), got, want)
		}
	}
}

func TestKindMarshalsByName(t *testing.T) {
	b, err := json.Marshal(struct{ K Kind }{KindCommodity})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"K":"commodities"}` {
		t.Errorf("got %s", b)
	}
}

func TestHouseFaction(t *testing.T) {
	for name, want := range map[string]string{
		"Horde Auction House":      "Horde",
		"Alliance Auction House":   "Alliance",
		"Blackwater Auction House": "Blackwater",
		"Goblin Auction House":     "",
		"":                         "",
	} {
		if got := (House{HouseName: name}).Faction(); got != want {
			t.Errorf("Faction(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestHouseString(t *testing.T) {
	if got := (House{RulesetID: 2, HouseID: 114}).String(); got != "r2/h114" {
		t.Errorf("got %q", got)
	}
}

func TestAuctionsPath(t *testing.T) {
	tests := []struct {
		kind Kind
		want string
	}{
		{KindRegular, "/data/wow/ruleset/2/auctions/114"},
		{KindCommodity, "/data/wow/ruleset/2/auctions/114/commodities"},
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
	want := []House{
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
