package auction

import (
	"fmt"
	"strings"
)

// Kind is one of a house's two listing endpoints. Its value matches the
// raw.snapshots.kind column.
type Kind byte

const (
	KindRegular   Kind = 'r'
	KindCommodity Kind = 'c'
)

// Kinds lists both endpoints, regular first.
var Kinds = []Kind{KindRegular, KindCommodity}

// String returns the endpoint's name, as used in reports: "regular" or "commodities".
func (k Kind) String() string {
	switch k {
	case KindRegular:
		return "regular"
	case KindCommodity:
		return "commodities"
	}
	return fmt.Sprintf("Kind(%d)", byte(k))
}

// MarshalText makes a Kind appear by name in JSON.
func (k Kind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// House is one auction house as listed under one ruleset. Houses are
// region-wide, so the same house ID can appear under several rulesets.
type House struct {
	RulesetID   int64  `json:"ruleset_id"`
	RulesetName string `json:"ruleset_name,omitempty"`
	HouseID     int64  `json:"house_id"`
	HouseName   string `json:"house_name,omitempty"`
}

func (h House) String() string { return fmt.Sprintf("r%d/h%d", h.RulesetID, h.HouseID) }

// Faction is the first word of the house name when it's a known faction
// ("Horde Auction House" -> "Horde"), else "".
func (h House) Faction() string {
	first, _, _ := strings.Cut(h.HouseName, " ")
	switch first {
	case "Alliance", "Horde", "Blackwater":
		return first
	}
	return ""
}
