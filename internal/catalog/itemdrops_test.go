package catalog

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func TestItemDrops(t *testing.T) {
	all, err := itemDrops()
	if err != nil {
		t.Fatal(err)
	}
	for id, drops := range all {
		if len(drops.From) == 0 {
			t.Errorf("item %d has no drops: leave it out instead", id)
		}
		listed := map[Drop]bool{}
		for _, d := range drops.From {
			// The site shows the name, the zone and how: two the same would look like a mistake.
			where := Drop{Place: d.Place, How: d.How}
			if listed[where] {
				t.Errorf("item %d lists %+v twice", id, where)
			}
			listed[where] = true
			if d.Name == "" || d.Seen < 1 || d.Seen > d.Looted {
				t.Errorf("item %d: %+v can't be right", id, d)
			}
			// EG Link keeps some names in the uploader's language.
			if strings.ContainsFunc(d.Name+d.Zone, func(r rune) bool { return r > unicode.MaxLatin1 }) {
				t.Errorf("item %d: %q in %q isn't English", id, d.Name, d.Zone)
			}
		}
	}
}

func TestDropsOf(t *testing.T) {
	// Oily Blackmouth, a fish.
	fish, err := DropsOf(6358)
	if err != nil {
		t.Fatal(err)
	}
	if len(fish.From) != 5 || fish.More != 4 {
		t.Fatalf("a fish: got %+v, want 5 places and 4 more", fish)
	}
	// The owner's loot adds to the file's 80 of 328.
	got := fish.From[1]
	if got.Seen < 80 || got.Looted < 328 {
		t.Errorf("a fish: got %+v second, want at least 80 of 328", got)
	}
	got.Seen, got.Looted = 0, 0
	if want := (Drop{Place: Place{Name: "Fishing", Zone: "Stranglethorn Vale"}, Kind: DropGather}); got != want {
		t.Errorf("a fish: got %+v second, want %+v", got, want)
	}
	// Copper Ore: 297 of 298 is surer than 70 of 70.
	copper, err := DropsOf(2770)
	if err != nil {
		t.Fatal(err)
	}
	if len(copper.From) < 2 || copper.From[0].Name != "Copper Vein" || copper.From[1].Name != "Poor Copper Vein" {
		t.Errorf("copper: got %+v, want the vein with the most loots first", copper.From)
	}
	// Light Leather is skinned.
	if leather, _ := DropsOf(2318); len(leather.From) == 0 || leather.From[0].How != "skinning" {
		t.Errorf("leather: got %+v, want it skinned", leather.From)
	}
	if none, _ := DropsOf(1); !reflect.DeepEqual(none, ItemDrops{From: []Drop{}}) {
		t.Errorf("an item nobody recorded: got %+v, want none", none)
	}
}

func TestDropKind(t *testing.T) {
	for _, tt := range []struct{ source, name, how, want string }{
		{"object", "Copper Vein", "", DropGather},
		{"object", "Mithril Deposit", "", DropGather},
		{"object", "Wilted Peacebloom", "", DropGather},
		{"object", "Battered Chest", "", DropOther},
		{"item", "Small Barnacled Clam", "", DropOther},
		{"fishing", "Fishing", "", DropGather},
		{"npc", "Great Goretusk", "skinning", DropGather},
		{"npc", "Great Goretusk", "", DropMob},
		{"npc", "Defias Pillager", "pick pocket", DropMob},
		{"encounter", "Lord Roccor", "", DropMob},
	} {
		if got := dropKind(tt.source, tt.name, tt.how); got != tt.want {
			t.Errorf("dropKind(%q, %q, %q) = %q, want %q", tt.source, tt.name, tt.how, got, tt.want)
		}
	}
}
