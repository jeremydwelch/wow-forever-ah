package harvest

import (
	"os"
	"reflect"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// TestAddon runs the addon itself against a stand-in for the game
// (testdata/game.lua) and reads what it would save.
func TestAddon(t *testing.T) {
	state := lua.NewState()
	defer state.Close()
	run := func(code string) {
		t.Helper()
		if err := state.DoString(code); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"testdata/game.lua", "../../addon/ForeverHarvest/ForeverHarvest.lua"} {
		if err := state.DoFile(file); err != nil {
			t.Fatal(err)
		}
	}
	run(`at = "sumi" fire("MERCHANT_SHOW") fire("MERCHANT_UPDATE")`)
	run(`at = "saru" fire("TRAINER_SHOW")`)
	run(`at = "sian" fire("TRAINER_SHOW")`)
	run(`at = "pet" fire("MERCHANT_SHOW")`)

	got, err := saved(state)
	if err != nil {
		t.Fatal(err)
	}
	sumi := NPC[Sold]{Name: "Sumi", Map: 1454, Zone: "Orgrimmar", Build: "1.60.1.71619", Side: "Horde", Reaction: 5}
	sumi.Rows = []Sold{
		{ID: 2880, Price: 100, Count: 1, Stock: -1},
		{ID: 3857, Price: 500, Count: 1, Stock: -1},
		{ID: 5956, Price: 18, Count: 1, Stock: 2, Extra: true},
	}
	saru := NPC[Taught]{Name: "Saru Steelfury", Map: 1454, Zone: "Orgrimmar", Build: "1.60.1.71619", Side: "Horde", Reaction: 5}
	saru.Rows = []Taught{
		{Name: "Rough Sharpening Stone", Spell: 2660, Skill: "Blacksmithing", Rank: 1, Cost: 10},
		{Name: "Coarse Sharpening Stone", Spell: 2665, Skill: "Blacksmithing", Rank: 65, Cost: 100},
		{Name: "Golden Scale Coif", Spell: 3503, Skill: "Blacksmithing", Rank: 190, Cost: 5000},
	}
	want := Harvest{
		Vendors:  map[int32]NPC[Sold]{3356: sumi},
		Trainers: map[int32]NPC[Taught]{3355: saru},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("saved\n got %+v\nwant %+v", got, want)
	}

	run(`SlashCmdList.FOREVERHARVEST()`)
	if said := state.GetGlobal("printed").(*lua.LTable).RawGetInt(1).String(); said != "Forever Harvest: 1 vendors, 1 trainers, 0 kinds of loot" {
		t.Errorf("/harvest said %q", said)
	}
}

// TestAddonLoot loots through the addon, against the same stand-in.
func TestAddonLoot(t *testing.T) {
	state := lua.NewState()
	defer state.Close()
	for _, file := range []string{"testdata/game.lua", "../../addon/ForeverHarvest/ForeverHarvest.lua"} {
		if err := state.DoFile(file); err != nil {
			t.Fatal(err)
		}
	}
	err := state.DoString(`
		local boar = "Creature-0-4444-1-55-3099-00000"
		local vein = "GameObject-0-4444-1-55-1731-000001"
		local clam = "Item-4444-0-4000000012345678"

		-- One corpse: coins, meat and a quest item. Opening it again adds nothing.
		loot(coins(boar .. 1, 35), item(769, boar .. 1, 1), questItem(4862, boar .. 1, 1))
		loot(item(769, boar .. 1, 1))
		-- Two corpses in one window. The third has only coins.
		loot(item(769, boar .. 2, 1, boar .. 3, 2), item(771, boar .. 2, 1), coins(boar .. 4, 10))
		-- Skinning the first, then a kill long after the skinning spell.
		fire("UNIT_SPELLCAST_SUCCEEDED", "player", "Cast-1", 8613)
		loot(item(2318, boar .. 1, 2))
		fire("UNIT_SPELLCAST_SUCCEEDED", "party1", "Cast-2", 8613)
		fire("UNIT_SPELLCAST_SUCCEEDED", "player", "Cast-3", SECRET)
		now = now + 60
		loot(item(771, boar .. 5, 1))
		-- A vein somewhere else, a clam, and a bag item the game no longer knows.
		position = { 0.05, 0.999 }
		loot(item(2770, vein, 3))
		position = { 0.4231, 0.3178 }
		loot(item(5503, clam, 1), item(5498, clam, 1))
		loot(item(5503, "Item-4444-0-4000000000000000", 1))
		-- Disenchanting a dagger, and a clam opened right after: the spell was for
		-- the dagger only. Then another clam, right after a skinning and in a
		-- group: neither changes what a clam is.
		fire("UNIT_SPELLCAST_SUCCEEDED", "player", "Cast-4", 13262)
		loot(item(10940, "Item-4444-0-4000000012345679", 2))
		loot(item(5503, "Item-4444-0-4000000012345681", 1))
		fire("UNIT_SPELLCAST_SUCCEEDED", "player", "Cast-5", 8613)
		group = true
		loot(item(5503, "Item-4444-0-4000000012345680", 1))
		group = false
		now = now + 60
		-- Two catches off one bobber.
		fishing = true
		loot(item(6303, vein, 1))
		loot(item(6303, vein, 1), item(6358, vein, 1))
		fishing = false
		-- In a group, and in a dungeon, where the game hides the corpse.
		group = true
		position = nil
		loot(item(769, boar .. 6, 1))
		group = false
		loot(item(769, SECRET, 1), coins(boar .. 7, SECRET))
	`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := saved(state)
	if err != nil {
		t.Fatal(err)
	}
	at := func(s Source) Source {
		s.Map, s.Zone, s.Build = 1454, "Orgrimmar", "1.60.1.71619"
		return s
	}
	// Looted n times where the stand-in starts.
	start := func(n int) map[Spot]int { return map[Spot]int{{Map: 1454, X: 42, Y: 31}: n} }
	want := map[string]Source{
		// Only the first boar's name is known to the stand-in, so later loots keep it.
		"npc:3099": at(Source{Name: "Dire Mottled Boar", Opened: 5, Coins: 45, Spots: start(5), Items: map[int32]Found{
			769: {Seen: 3, Units: 4}, 771: {Seen: 2, Units: 2},
		}}),
		"npc:3099|spell:8613": at(Source{Name: "Dire Mottled Boar", Opened: 1, Spots: start(1), Items: map[int32]Found{2318: {Seen: 1, Units: 2}}}),
		// In the dungeon there is no position, and a clam opens anywhere.
		"npc:3099|group":        at(Source{Opened: 1, Items: map[int32]Found{769: {Seen: 1, Units: 1}}}),
		"object:1731":           at(Source{Opened: 1, Spots: map[Spot]int{{Map: 1454, X: 5, Y: 99}: 1}, Items: map[int32]Found{2770: {Seen: 1, Units: 3}}}),
		"item:5523":             at(Source{Opened: 3, Items: map[int32]Found{5503: {Seen: 3, Units: 3}, 5498: {Seen: 1, Units: 1}}}),
		"item:2140|spell:13262": at(Source{Opened: 1, Items: map[int32]Found{10940: {Seen: 1, Units: 2}}}),
		"fishing:1454":          at(Source{Opened: 2, Spots: start(2), Items: map[int32]Found{6303: {Seen: 2, Units: 2}, 6358: {Seen: 1, Units: 1}}}),
	}
	if !reflect.DeepEqual(got.Loot, want) {
		for key, source := range got.Loot {
			if !reflect.DeepEqual(source, want[key]) {
				t.Errorf("%s\n got %+v\nwant %+v", key, source, want[key])
			}
		}
		t.Errorf("loot has %d sources, want %d", len(got.Loot), len(want))
	}
}

// TestRead reads a file laid out the way the game writes saved variables.
func TestRead(t *testing.T) {
	file, err := os.Open("testdata/ForeverHarvest.lua")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := Read(file)
	if err != nil {
		t.Fatal(err)
	}
	want := Harvest{
		Vendors: map[int32]NPC[Sold]{
			3356: {
				Name: "Sumi", Map: 1454, Zone: "Orgrimmar", Build: "1.60.1.71619", Side: "Horde", Reaction: 5,
				Rows: []Sold{{ID: 2880, Price: 100, Count: 1, Stock: -1}, {ID: 5956, Price: 18, Count: 1, Stock: 2, Extra: true}},
			},
			1: {Name: "A vendor numbered 1, with nothing to sell"},
		},
		Trainers: map[int32]NPC[Taught]{
			3355: {Name: "Saru Steelfury", Rows: []Taught{{Name: "Coarse Sharpening Stone", Spell: 2665, Skill: "Blacksmithing", Rank: 65, Cost: 100}}},
		},
		Loot: map[string]Source{
			"npc:3099|spell:8613": {
				Name: "Dire Mottled Boar", Map: 1411, Zone: "Durotar", Build: "1.60.1.71619", Opened: 2,
				Items: map[int32]Found{2318: {Seen: 2, Units: 3}},
				Spots: map[Spot]int{{Map: 1411, X: 52, Y: 43}: 2},
			},
			"fishing:1411": {Opened: 1},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read\n got %+v\nwant %+v", got, want)
	}
}
