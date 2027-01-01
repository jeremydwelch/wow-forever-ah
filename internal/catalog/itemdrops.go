package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed item_drops.json
var itemDropsFile []byte

// Drop is something an item was looted from, and how often it had the item.
type Drop struct {
	Place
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

// The file is large, so it's read once.
var itemDrops = sync.OnceValues(func() (map[int32]ItemDrops, error) {
	var file struct {
		Places map[string]Place `json:"places"`
		Items  map[int32]struct {
			From []struct {
				Drop
				At string `json:"at"` // a key of Places
			} `json:"from"`
			More int `json:"more"`
		} `json:"items"`
	}
	if err := json.Unmarshal(itemDropsFile, &file); err != nil {
		return nil, fmt.Errorf("parsing item drops: %w", err)
	}
	out := make(map[int32]ItemDrops, len(file.Items))
	for id, item := range file.Items {
		drops := ItemDrops{From: make([]Drop, len(item.From)), More: item.More}
		for i, d := range item.From {
			place, ok := file.Places[d.At]
			if !ok {
				return nil, fmt.Errorf("item drops: item %d is at %q, which isn't a place", id, d.At)
			}
			d.Place = place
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
