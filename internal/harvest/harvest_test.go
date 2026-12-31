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
	if said := state.GetGlobal("printed").(*lua.LTable).RawGetInt(1).String(); said != "Forever Harvest: 1 vendors, 1 trainers" {
		t.Errorf("/harvest said %q", said)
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
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read\n got %+v\nwant %+v", got, want)
	}
}
