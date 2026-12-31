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
	want := Drop{Place: Place{Name: "Fishing", Zone: "Stranglethorn Vale"}, Seen: 80, Looted: 275}
	if len(fish.From) != 5 || fish.From[0] != want || fish.More != 4 {
		t.Errorf("a fish: got %+v, want 5 places with %+v first and 4 more", fish, want)
	}
	// Light Leather is skinned.
	if leather, _ := DropsOf(2318); len(leather.From) == 0 || leather.From[0].How != "skinning" {
		t.Errorf("leather: got %+v, want it skinned", leather.From)
	}
	if none, _ := DropsOf(1); !reflect.DeepEqual(none, ItemDrops{From: []Drop{}}) {
		t.Errorf("an item nobody recorded: got %+v, want none", none)
	}
}
