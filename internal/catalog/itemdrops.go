package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed item_drops.json
var itemDropsFile []byte

// The kinds of Drop: different ways to farm an item.
const (
	DropGather = "gather" // mining, herbs, skinning and fishing
	DropMob    = "mob"    // a corpse, a boss or a pocket
	DropOther  = "other"  // a chest, a container or something on the ground
)

// EG Link doesn't say which objects are herbs. Veins and deposits are known by name.
var herbs = map[string]bool{
	"Arthas' Tears": true, "Black Lotus": true, "Blindweed": true, "Briarthorn": true, "Bruiseweed": true,
	"Demonsage": true, "Dreamfoil": true, "Earthroot": true, "Fadeleaf": true, "Firebloom": true,
	"Ghost Mushroom": true, "Golden Sansam": true, "Goldthorn": true, "Grave Moss": true, "Gromsblood": true,
	"Icecap": true, "Khadgar's Whisker": true, "Kingsblood": true, "Liferoot": true, "Mageroyal": true,
	"Marefoil": true, "Mountain Silversage": true, "Peacebloom": true, "Plaguebloom": true, "Purple Lotus": true,
	"Silverleaf": true, "Stranglekelp": true, "Stunted Silverleaf": true, "Sungrass": true,
	"Wild Steelbloom": true, "Wilted Peacebloom": true, "Wintersbite": true,
}

// dropKind tells the kinds apart. source is the first part of a key of places, such as "npc".
func dropKind(source, name, how string) string {
	switch source {
	case "fishing":
		return DropGather
	case "encounter":
		return DropMob
	case "npc":
		if how == "skinning" || how == "mining" {
			return DropGather
		}
		return DropMob
	case "object":
		if herbs[name] || strings.HasSuffix(name, " Vein") || strings.HasSuffix(name, " Deposit") {
			return DropGather
		}
	}
	return DropOther
}

// Drop is something an item was looted from, and how often it had the item.
type Drop struct {
	Place
	Kind   string `json:"kind"`          // DropGather, DropMob or DropOther
	How    string `json:"how,omitempty"` // for a mob, if not from its corpse: skinning, mining or pick pocket
	Seen   int    `json:"seen"`          // loots that had the item
	Looted int    `json:"looted"`        // loots recorded; for a dungeon boss, kills
}

// ItemDrops is the best of what players recorded an item being looted from
// (docs/discovery.md). The counts are small, so how often is rough.
type ItemDrops struct {
	From []Drop `json:"from"` // by how often we can be confident they have it at least, up to 5 mobs and 5 others
	More int    `json:"more"` // other places it was seen, left out
}

// dropFile is item_drops.json.
type dropFile struct {
	Places map[string]Place      `json:"places"`
	Items  map[int32]droppedItem `json:"items"`
}

type droppedItem struct {
	From []listedDrop `json:"from"`
	More int          `json:"more"`
}

type listedDrop struct {
	Drop
	At string `json:"at"` // a key of Places
}

// The file is large, so it's read once.
var itemDrops = sync.OnceValues(func() (map[int32]ItemDrops, error) {
	var file dropFile
	if err := json.Unmarshal(itemDropsFile, &file); err != nil {
		return nil, fmt.Errorf("parsing item drops: %w", err)
	}
	loot, err := ownLoot()
	if err != nil {
		return nil, err
	}
	file.addLoot(loot)
	out := make(map[int32]ItemDrops, len(file.Items))
	for id, item := range file.Items {
		drops := ItemDrops{From: make([]Drop, len(item.From)), More: item.More}
		for i, d := range item.From {
			place, ok := file.Places[d.At]
			if !ok {
				return nil, fmt.Errorf("item drops: item %d is at %q, which isn't a place", id, d.At)
			}
			source, _, _ := strings.Cut(d.At, ":")
			d.Place, d.Kind = place, dropKind(source, place.Name, d.How)
			drops.From[i] = d.Drop
		}
		out[id] = drops
	}
	return out, nil
})

// DropsOf returns what an item was looted from. From is empty, not nil, for an
// item nobody recorded: that means "not known", not "nothing drops it".
func DropsOf(item int32) (ItemDrops, error) {
	all, err := itemDrops()
	if err != nil {
		return ItemDrops{}, err
	}
	if drops, ok := all[item]; ok {
		return drops, nil
	}
	return ItemDrops{From: []Drop{}}, nil
}
