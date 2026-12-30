package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jeremydwelch/wow-forever-ah/internal/money"
)

// TooltipLine is one line of an item's tooltip.
type TooltipLine struct {
	Text  string `json:"text"`
	Right string `json:"right,omitempty"` // at the right edge, such as a weapon's speed
	Style string `json:"style,omitempty"` // "", or one of the styles below
}

// Styles, which the site turns into colors.
const (
	styleEffect = "effect" // bonuses and effects, green in the game
	styleFlavor = "flavor" // descriptions, yellow in the game
	styleItem   = "item"   // the name of the item a recipe makes
	styleNote   = "note"
)

// TooltipLines is what the game shows under an item's name, in its order,
// from the API's preview_item. An empty preview has no lines.
func TooltipLines(preview json.RawMessage) ([]TooltipLine, error) {
	var p previewItem
	if err := json.Unmarshal(preview, &p); err != nil {
		return nil, fmt.Errorf("preview_item: %w", err)
	}
	return p.lines(), nil
}

// text is a value the API has already formatted.
type text struct {
	Text string `json:"display_string"`
}

// shown is a value whose formatted text is one level further down.
type shown struct {
	Display text `json:"display"`
}

type previewName struct {
	Name string `json:"name"`
}

// previewItem is the part of preview_item that the tooltip shows.
type previewItem struct {
	Name            string      `json:"name"`
	NameDescription text        `json:"name_description"` // a rank, such as "Expert"
	Binding         previewName `json:"binding"`
	Unique          string      `json:"unique_equipped"`
	LimitCategory   string      `json:"limit_category"`
	StartsQuest     text        `json:"item_starts_quest"`
	ContainerSlots  text        `json:"container_slots"`
	Slot            struct {
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"inventory_type"`
	Subclass       previewName `json:"item_subclass"`
	SubclassHidden bool        `json:"is_subclass_hidden"`
	Weapon         struct {
		Damage     text   `json:"damage"`
		Speed      text   `json:"attack_speed"`
		Additional []text `json:"additional_damage"`
		DPS        text   `json:"dps"`
	} `json:"weapon"`
	Armor shown `json:"armor"`
	Block shown `json:"shield_block"`
	Stats []struct {
		shown
		EquipBonus bool `json:"is_equip_bonus"`
	} `json:"stats"`
	Durability   text `json:"durability"`
	Requirements struct {
		Classes    text `json:"playable_classes"`
		Races      text `json:"playable_races"`
		Level      text `json:"level"`
		Skill      text `json:"skill"`
		Ability    text `json:"ability"`
		Reputation text `json:"reputation"`
	} `json:"requirements"`
	Spells []struct {
		Description string `json:"description"`
	} `json:"spells"`
	Charges text `json:"charges"`
	Set     struct {
		text
		Items []struct {
			Item previewName `json:"item"`
		} `json:"items"`
		Effects []text `json:"effects"`
	} `json:"set"`
	Description     string `json:"description"`
	CraftingReagent string `json:"crafting_reagent"`
	Recipe          struct {
		Item     *previewItem `json:"item"`
		Reagents string       `json:"reagents_display_string"`
	} `json:"recipe"`
	SellPrice struct {
		Value int64 `json:"value"`
	} `json:"sell_price"`
}

// tooltip collects lines, leaving out empty ones.
type tooltip []TooltipLine

func (t *tooltip) add(style string, texts ...string) {
	for _, s := range texts {
		if s != "" {
			*t = append(*t, TooltipLine{Text: s, Style: style})
		}
	}
}

func (t *tooltip) pair(left, right string) {
	if left == "" {
		left, right = right, ""
	}
	if left != "" {
		*t = append(*t, TooltipLine{Text: left, Right: right})
	}
}

func (p *previewItem) lines() []TooltipLine {
	t := tooltip{}
	t.add(styleEffect, p.NameDescription.Text)
	t.add("", p.Binding.Name, p.Unique, p.LimitCategory, p.StartsQuest.Text, p.ContainerSlots.Text)
	t.pair(p.slot())
	p.addNumbers(&t)
	r := p.Requirements
	t.add("", p.Durability.Text, r.Classes.Text, r.Races.Text, r.Level.Text, r.Skill.Text, r.Ability.Text, r.Reputation.Text)
	for _, s := range p.Spells {
		t.add(styleEffect, s.Description)
	}
	t.add("", p.Charges.Text)
	p.addSet(&t)
	if p.Description != "" {
		t.add(styleFlavor, `"`+p.Description+`"`)
	}
	t.add(styleNote, p.CraftingReagent)
	p.addRecipe(&t)
	if p.SellPrice.Value > 0 {
		t.add("", "Sell price: "+money.Format(p.SellPrice.Value))
	}
	return t
}

// slot is where an item is worn and its kind, such as "Chest" and "Leather".
// Bags say it in ContainerSlots.
func (p *previewItem) slot() (where, kind string) {
	if p.Slot.Type == "NON_EQUIP" || p.ContainerSlots.Text != "" {
		return "", ""
	}
	if p.SubclassHidden {
		return p.Slot.Name, ""
	}
	return p.Slot.Name, p.Subclass.Name
}

func (p *previewItem) addNumbers(t *tooltip) {
	t.pair(p.Weapon.Damage.Text, p.Weapon.Speed.Text)
	for _, d := range p.Weapon.Additional {
		t.add("", d.Text)
	}
	t.add("", p.Weapon.DPS.Text, p.Armor.Display.Text, p.Block.Display.Text)
	for _, s := range p.Stats {
		style := ""
		if s.EquipBonus {
			style = styleEffect
		}
		t.add(style, s.Display.Text)
	}
}

func (p *previewItem) addSet(t *tooltip) {
	t.add(styleFlavor, p.Set.Text)
	for _, it := range p.Set.Items {
		t.add(styleNote, it.Item.Name)
	}
	for _, e := range p.Set.Effects {
		t.add(styleNote, e.Text)
	}
}

// addRecipe adds the item a recipe makes, without its price: the recipe's own
// is the one that counts.
func (p *previewItem) addRecipe(t *tooltip) {
	if it := p.Recipe.Item; it != nil {
		made := *it
		made.SellPrice.Value = 0
		t.add(styleItem, strings.TrimSpace(made.Name))
		*t = append(*t, made.lines()...)
	}
	if p.Recipe.Reagents != "" {
		t.add("", "Requires "+p.Recipe.Reagents)
	}
}
