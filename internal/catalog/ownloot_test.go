package catalog

import (
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/harvest"
)

func TestParseLootKey(t *testing.T) {
	for _, tt := range []struct {
		key  string
		want lootSource
		ok   bool
	}{
		{"npc:3099", lootSource{at: "npc:3099"}, true},
		{"npc:3099|group", lootSource{at: "npc:3099"}, true},
		{"npc:3099|spell:8613", lootSource{"npc:3099", "skinning"}, true},
		{"npc:3099|spell:921|group", lootSource{"npc:3099", "pick pocket"}, true},
		{"fishing:1424", lootSource{at: "fishing:1424"}, true},
		{"item:5523", lootSource{at: "item:5523"}, true},
		{"item:727|spell:13262", lootSource{at: "item:727"}, false}, // disenchanted, not opened
	} {
		if got, ok := parseLootKey(tt.key); got != tt.want || ok != tt.ok {
			t.Errorf("%s: got %+v, %v, want %+v, %v", tt.key, got, ok, tt.want, tt.ok)
		}
	}
}

func TestAddLoot(t *testing.T) {
	drop := func(at, how string, seen, looted int) listedDrop {
		return listedDrop{Drop: Drop{How: how, Seen: seen, Looted: looted}, At: at}
	}
	const meat, leather, fish = 769, 2318, 6289
	file := dropFile{Items: map[int32]droppedItem{
		meat:    {From: []listedDrop{drop("npc:1", "", 5, 10), drop("npc:2", "", 3, 4)}},
		leather: {From: []listedDrop{drop("npc:1", "skinning", 7, 8)}},
		fish:    {From: []listedDrop{drop("fishing:1", "", 1, 2)}, More: 1},
	}}
	file.addLoot(map[string]harvest.Source{
		"npc:1":            {Opened: 3, Items: map[int32]harvest.Found{meat: {Seen: 2, Units: 4}}},
		"npc:1|group":      {Opened: 1},
		"npc:1|spell:8613": {Opened: 1, Items: map[int32]harvest.Found{leather: {Seen: 1, Units: 2}}},
		"fishing:2":        {Opened: 9, Items: map[int32]harvest.Found{fish: {Seen: 9, Units: 9}}},
	})
	want := map[int32]droppedItem{
		meat:    {From: []listedDrop{drop("npc:1", "", 7, 14), drop("npc:2", "", 3, 4)}},
		leather: {From: []listedDrop{drop("npc:1", "skinning", 8, 9)}},
		fish:    {From: []listedDrop{drop("fishing:1", "", 1, 2)}, More: 1},
	}
	if !reflect.DeepEqual(file.Items, want) {
		t.Errorf("got  %+v\nwant %+v", file.Items, want)
	}
}
