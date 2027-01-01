// Package harvest reads the file our addon saves in the game: what vendors
// sell, what profession trainers teach and what the character looted. See
// addon/README.md.
package harvest

import (
	"encoding/json"
	"fmt"
	"io"

	lua "github.com/yuin/gopher-lua"
)

// Harvest is everything the addon recorded: vendors and trainers by their
// number, and loot by where it came from.
type Harvest struct {
	Vendors  map[int32]NPC[Sold]   `json:"vendors"`
	Trainers map[int32]NPC[Taught] `json:"trainers"`
	// Loot's keys are EG Link's: "npc:3099" for a corpse, "npc:3099|spell:8613"
	// for skinning it, "object:1731" for a node or chest, "item:5523" for a
	// container, "item:2140|spell:13262" for disenchanting an item and
	// "fishing:1411" for a map. "|group" follows a corpse or chest when the
	// character was in a group, and saw only its share.
	Loot map[string]Source `json:"loot"`
}

// Source is everything looted from one kind of corpse, node, container,
// disenchanted item or fishing map, added up.
type Source struct {
	// Name is a corpse's; the others have none.
	Name string `json:"name"`
	// Map and Zone are where it was last looted.
	Map   int    `json:"map"`
	Zone  string `json:"zone"`
	Build string `json:"build"`
	// Opened is how many times it was looted.
	Opened int `json:"opened"`
	// Coins is all the copper found.
	Coins int64 `json:"coins"`
	// Items leaves out quest items.
	Items map[int32]Found `json:"items"`
	// Spots is how many times it was looted at each place. Containers have none,
	// nor does loot in a dungeon.
	Spots map[Spot]int `json:"spots"`
}

// Spot is where the character stood: a map, and X and Y in hundredths of it,
// from its top left.
type Spot struct{ Map, X, Y int }

// UnmarshalText reads the addon's "map:x:y".
func (s *Spot) UnmarshalText(text []byte) error {
	_, err := fmt.Sscanf(string(text), "%d:%d:%d", &s.Map, &s.X, &s.Y)
	return err
}

// Found is how often an item was in the loot, and how many in all.
type Found struct {
	Seen  int   `json:"seen"`
	Units int64 `json:"units"`
}

// NPC is a vendor or trainer as last seen, with its rows.
type NPC[Row any] struct {
	Name string `json:"name"`
	// Map is the game's number for the map the character stood on.
	Map   int    `json:"map"`
	Zone  string `json:"zone"`
	Build string `json:"build"`
	// Side is the character's: "Horde" or "Alliance".
	Side string `json:"side"`
	// Reaction is how the NPC sees the character: 4 is neutral, 8 exalted. It
	// doesn't tell a discount: at 5, some vendors charge full price and others 5% less.
	Reaction int   `json:"reaction"`
	Rows     []Row `json:"rows"`
}

// Sold is one item a vendor sells.
type Sold struct {
	ID int32 `json:"id"`
	// Price is in copper, for Count units, after any discount for standing.
	Price int64 `json:"price"`
	Count int   `json:"count"`
	// Stock is how many were left, or -1 when it never runs out.
	Stock int `json:"stock"`
	// Extra is true when it costs more than money.
	Extra bool `json:"extra"`
}

// Taught is one thing a profession trainer teaches.
type Taught struct {
	Name  string `json:"name"`
	Spell int32  `json:"spell"`
	// Skill and Rank are the profession and the skill in it that the trainer asks.
	Skill string `json:"skill"`
	Rank  int    `json:"rank"`
	// Cost is in copper.
	Cost  int64 `json:"cost"`
	Level int   `json:"level"`
}

// Read runs the saved file, which is Lua that sets one table, and returns the
// table.
func Read(r io.Reader) (Harvest, error) {
	src, err := io.ReadAll(r)
	if err != nil {
		return Harvest{}, err
	}
	// No libraries: the file only builds a table.
	state := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer state.Close()
	if err := state.DoString(string(src)); err != nil {
		return Harvest{}, fmt.Errorf("run the saved file: %w", err)
	}
	return saved(state)
}

// saved turns the addon's table into a Harvest, by way of JSON.
func saved(state *lua.LState) (Harvest, error) {
	var h Harvest
	raw, err := json.Marshal(plain(state.GetGlobal("ForeverHarvestDB")))
	if err != nil {
		return h, err
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return h, fmt.Errorf("read ForeverHarvestDB: %w", err)
	}
	return h, nil
}

// plain turns a Lua value into what encoding/json writes. A table whose keys
// are 1 to n becomes a list, any other a map, and an empty one nil, which fits
// both.
func plain(v lua.LValue) any {
	switch v := v.(type) {
	case lua.LBool:
		return bool(v)
	case lua.LNumber:
		return float64(v)
	case lua.LString:
		return string(v)
	case *lua.LTable:
		byKey := map[string]any{}
		v.ForEach(func(key, value lua.LValue) { byKey[key.String()] = plain(value) })
		if len(byKey) == 0 {
			return nil
		}
		if v.Len() != len(byKey) {
			return byKey
		}
		list := make([]any, v.Len())
		for i := range list {
			list[i] = plain(v.RawGetInt(i + 1))
		}
		return list
	}
	return nil
}
