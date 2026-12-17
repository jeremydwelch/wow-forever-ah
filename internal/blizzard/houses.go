package blizzard

import (
	"context"
	"fmt"
	"strings"
	"time"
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

// AuctionsPath is the API path of one house's regular or commodity listings.
func AuctionsPath(rulesetID, houseID int64, k Kind) string {
	p := fmt.Sprintf("/data/wow/ruleset/%d/auctions/%d", rulesetID, houseID)
	if k == KindCommodity {
		p += "/commodities"
	}
	return p
}

// StatusError is a non-200 answer where the caller needed a document.
type StatusError struct {
	URL     string
	Status  int
	Snippet string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: HTTP %d: %s", e.URL, e.Status, e.Snippet)
}

// getOK fetches path and returns the body, or a *StatusError if it isn't 200.
func (c *Client) getOK(ctx context.Context, path, namespace string) ([]byte, error) {
	res, err := c.Get(ctx, path, namespace, time.Time{})
	if err != nil {
		return nil, err
	}
	if !res.OK() {
		return nil, &StatusError{URL: res.URL, Status: res.Status, Snippet: res.Snippet()}
	}
	return res.Body, nil
}

// Rulesets lists the region's rulesets from the ruleset index.
func (c *Client) Rulesets(ctx context.Context) ([]Entry, error) {
	body, err := c.getOK(ctx, "/data/wow/ruleset/index", c.DynamicNamespace())
	if err != nil {
		return nil, err
	}
	return Entries(body)
}

// AuctionHouses lists the houses in one ruleset's auctions index.
func (c *Client) AuctionHouses(ctx context.Context, rs Entry) ([]House, error) {
	path := fmt.Sprintf("/data/wow/ruleset/%d/auctions/index", rs.ID)
	body, err := c.getOK(ctx, path, c.DynamicNamespace())
	if err != nil {
		return nil, err
	}
	return parseHouses(rs, body)
}

// parseHouses reads an auctions index. Entries without a house ID are skipped.
func parseHouses(rs Entry, body []byte) ([]House, error) {
	entries, err := Entries(body)
	if err != nil {
		return nil, fmt.Errorf("ruleset %d auctions index: %w", rs.ID, err)
	}
	var houses []House
	for _, e := range entries {
		if e.ID == 0 {
			continue
		}
		houses = append(houses, House{RulesetID: rs.ID, RulesetName: rs.Name, HouseID: e.ID, HouseName: e.Name})
	}
	return houses, nil
}
