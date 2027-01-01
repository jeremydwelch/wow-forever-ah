package catalog

import (
	"bytes"
	"fmt"
	"strings"

	saved "github.com/jeremydwelch/wow-forever-ah/addon/harvest"
	"github.com/jeremydwelch/wow-forever-ah/internal/harvest"
)

// lootHow names the spells that loot a corpse a second way, as Drop.How does.
var lootHow = map[string]string{
	"8613": "skinning", "8617": "skinning", "8618": "skinning", "10768": "skinning",
	"2575": "mining", "2576": "mining", "3564": "mining", "10248": "mining",
	"921": "pick pocket",
}

// lootSource is a place and how it was looted.
type lootSource struct{ at, how string }

// parseLootKey splits a key of harvest.Harvest.Loot. It's false for loot that
// item_drops.json doesn't have, such as a disenchanted item's.
// Group loots count with solo ones, as they do in item_drops.json.
func parseLootKey(key string) (lootSource, bool) {
	at, rest, _ := strings.Cut(key, "|")
	rest = strings.TrimSuffix(strings.TrimSuffix(rest, "group"), "|")
	if rest == "" {
		return lootSource{at: at}, true
	}
	how, ok := lootHow[strings.TrimPrefix(rest, "spell:")]
	return lootSource{at, how}, ok
}

// ownLoot reads what the owner looted, from the addon's file.
func ownLoot() (map[string]harvest.Source, error) {
	h, err := harvest.Read(bytes.NewReader(saved.File))
	if err != nil {
		return nil, fmt.Errorf("reading the addon's file: %w", err)
	}
	return h.Loot, nil
}

// addLoot adds the owner's loot to the sources each item already lists. A source
// an item doesn't list stays out: it may be one of those left out, whose counts
// we don't have.
func (f *dropFile) addLoot(loot map[string]harvest.Source) {
	own := map[lootSource][]harvest.Source{}
	for key, l := range loot {
		if source, ok := parseLootKey(key); ok {
			own[source] = append(own[source], l)
		}
	}
	for id, item := range f.Items {
		for i := range item.From {
			d := &item.From[i]
			for _, l := range own[lootSource{d.At, d.How}] {
				d.Looted += l.Opened // also when it didn't have the item
				d.Seen += l.Items[id].Seen
			}
		}
	}
}
