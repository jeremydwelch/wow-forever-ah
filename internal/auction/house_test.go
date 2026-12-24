package auction

import (
	"encoding/json"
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
