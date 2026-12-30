package catalog

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The previews are shortened from real ones.
func TestTooltipLines(t *testing.T) {
	for _, tt := range []struct {
		name, preview string
		want          []TooltipLine
	}{
		{"none", `{}`, []TooltipLine{}},
		{"weapon", `{"name":"Flurry Axe","item_subclass":{"name":"Axe"},"inventory_type":{"type":"WEAPON","name":"One-Hand"},
			"binding":{"name":"Binds when equipped"},"unique_equipped":"Unique",
			"weapon":{"damage":{"display_string":"37 - 69 Damage"},"attack_speed":{"display_string":"Speed 1.50"},
				"dps":{"display_string":"(35.3 damage per second)"},"additional_damage":[{"display_string":"+ 1 - 7 Shadow Damage"}]},
			"spells":[{"description":"Chance on hit: Grants 1 extra attack on your next swing."}],
			"sell_price":{"value":29627},"requirements":{"level":{"display_string":"Requires Level 42"}},
			"durability":{"display_string":"Durability 105 / 105"}}`,
			[]TooltipLine{
				{Text: "Binds when equipped"}, {Text: "Unique"}, {Text: "One-Hand", Right: "Axe"},
				{Text: "37 - 69 Damage", Right: "Speed 1.50"}, {Text: "+ 1 - 7 Shadow Damage"}, {Text: "(35.3 damage per second)"},
				{Text: "Durability 105 / 105"}, {Text: "Requires Level 42"},
				{Text: "Chance on hit: Grants 1 extra attack on your next swing.", Style: "effect"},
				{Text: "Sell price: 2g 96s 27c"},
			}},
		{"armor of a set", `{"item_subclass":{"name":"Cloth"},"is_subclass_hidden":true,"inventory_type":{"type":"CLOAK","name":"Back"},
			"armor":{"display":{"display_string":"49 Armor"}},
			"stats":[{"display":{"display_string":"+8 Stamina"}},{"display":{"display_string":"+9 Hit"},"is_equip_bonus":true}],
			"set":{"display_string":"Defias Leather (0/5)","items":[{"item":{"name":"Blackened Defias Belt"}}],
				"effects":[{"display_string":"(2) Set: +10 Armor."}]},"description":"Old."}`,
			[]TooltipLine{
				{Text: "Back"}, {Text: "49 Armor"}, {Text: "+8 Stamina"}, {Text: "+9 Hit", Style: "effect"},
				{Text: "Defias Leather (0/5)", Style: "flavor"}, {Text: "Blackened Defias Belt", Style: "note"},
				{Text: "(2) Set: +10 Armor.", Style: "note"}, {Text: `"Old."`, Style: "flavor"},
			}},
		{"bag", `{"inventory_type":{"type":"BAG","name":"Bag"},"item_subclass":{"name":"Bag"},"container_slots":{"display_string":"14 Slot Bag"}}`,
			[]TooltipLine{{Text: "14 Slot Bag"}}},
		{"recipe, with only its own price", `{"inventory_type":{"type":"NON_EQUIP","name":"Non-equippable"},"sell_price":{"value":500},
			"requirements":{"skill":{"display_string":"Requires Tailoring (235)"}},
			"recipe":{"item":{"name":"\nRed Mageweave Shoulders","inventory_type":{"type":"SHOULDER","name":"Shoulder"},"item_subclass":{"name":"Cloth"},
				"sell_price":{"value":9999}},"reagents_display_string":"Red Dye (2)"}}`,
			[]TooltipLine{
				{Text: "Requires Tailoring (235)"}, {Text: "Red Mageweave Shoulders", Style: "item"}, {Text: "Shoulder", Right: "Cloth"},
				{Text: "Requires Red Dye (2)"}, {Text: "Sell price: 5s 00c"},
			}},
	} {
		got, err := TooltipLines(json.RawMessage(tt.preview))
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\ngot  %+v, %v\nwant %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestTooltipLinesBadPreview(t *testing.T) {
	if _, err := TooltipLines(json.RawMessage(`{"stats":3}`)); err == nil {
		t.Error("want an error")
	}
}
