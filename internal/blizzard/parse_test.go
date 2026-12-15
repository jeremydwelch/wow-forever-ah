package blizzard

import (
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEntriesFromAuctionsIndex(t *testing.T) {
	got, err := Entries(fixture(t, "auctions_index.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{ID: 110, Name: "Alliance Auction House"},
		{ID: 113, Name: "Horde Auction House"},
		{ID: 116, Name: "Blackwater Auction House"}, // ID from href, localized name map
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Name != want[i].Name || got[i].Href == "" {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestEntriesDoesNotDescendIntoEntries(t *testing.T) {
	doc := `{"rulesets":[{"key":{"href":"https://h/data/wow/ruleset/2"},"id":2,"name":"Normal",
	  "region":{"key":{"href":"https://h/data/wow/region/91"},"id":91}}]}`
	got, err := Entries([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 2 {
		t.Errorf("got %+v, want only ruleset 2", got)
	}
}

func TestEntriesUnder(t *testing.T) {
	doc := `{"name":"Tailoring","skill_tiers":[{"key":{"href":"https://h/data/wow/profession/197/skill-tier/2537"},"id":2537}],
	  "specializations":[{"key":{"href":"https://h/x/9"},"id":9}]}`
	got, err := EntriesUnder([]byte(doc), "skill_tiers")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 2537 {
		t.Errorf("got %+v", got)
	}
	if got, _ := EntriesUnder([]byte(doc), "missing"); got != nil {
		t.Errorf("missing field: got %+v", got)
	}
}

func TestParseRegularAuctions(t *testing.T) {
	doc, err := ParseAuctions(fixture(t, "auctions_regular.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.HasAuctionsKey || len(doc.Auctions) != 2 || len(doc.RawAuctions) != 2 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	a := doc.Auctions[1]
	if len(a.Item.BonusLists) != 2 || a.Bid == nil || a.UnitPrice != nil {
		t.Errorf("auction fields: %+v", a)
	}
	if p, ok := doc.Auctions[0].PerUnit(); !ok || p != 200 {
		t.Errorf("PerUnit = %d, %v; want 200 (4000/20)", p, ok)
	}
	if doc.AuctionFields["bonus_lists"] != 0 || doc.AuctionFields["bid"] != 1 || doc.AuctionFields["buyout"] != 2 {
		t.Errorf("field counts: %v", doc.AuctionFields)
	}
	if doc.AuctionsSHA256 == "" {
		t.Error("missing hash")
	}
}

func TestParseCommodities(t *testing.T) {
	doc, err := ParseAuctions(fixture(t, "auctions_commodities.json"))
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := doc.Auctions[0].PerUnit(); !ok || p != 35 {
		t.Errorf("PerUnit = %d, %v; want 35", p, ok)
	}
}

func TestParseEmptyHouse(t *testing.T) {
	doc, err := ParseAuctions(fixture(t, "auctions_empty.json"))
	if err != nil {
		t.Fatal(err)
	}
	if doc.HasAuctionsKey || len(doc.Auctions) != 0 {
		t.Errorf("empty house parsed as %+v", doc)
	}
	if len(doc.TopLevelKeys) != 1 || doc.TopLevelKeys[0] != "_links" {
		t.Errorf("top-level keys: %v", doc.TopLevelKeys)
	}
}

func TestLocalized(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{"Coarse Thread", "Coarse Thread"},
		{map[string]any{"de_DE": "Grober Faden", "en_US": "Coarse Thread"}, "Coarse Thread"},
		{map[string]any{"de_DE": "Grober Faden"}, ""},
		{nil, ""},
	}
	for _, c := range cases {
		if got := Localized(c.in); got != c.want {
			t.Errorf("Localized(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
