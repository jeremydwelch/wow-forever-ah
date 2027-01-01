package blizzard

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

// AuctionsPath is the API path of one house's regular or commodity listings.
func AuctionsPath(rulesetID, houseID int64, k auction.Kind) string {
	p := fmt.Sprintf("/data/wow/ruleset/%d/auctions/%d", rulesetID, houseID)
	if k == auction.KindCommodity {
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

// Ruleset is a ruleset's own document: the index has only IDs.
type Ruleset struct {
	ID     int64
	Name   string
	Status string // e.g. "UP"
}

// Ruleset gets one ruleset's name and status.
func (c *Client) Ruleset(ctx context.Context, id int64) (Ruleset, error) {
	body, err := c.getOK(ctx, fmt.Sprintf("/data/wow/ruleset/%d", id), c.DynamicNamespace())
	if err != nil {
		return Ruleset{}, err
	}
	var doc struct {
		Name   any `json:"name"`
		Status any `json:"status"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return Ruleset{}, fmt.Errorf("ruleset %d: %w", id, err)
	}
	return Ruleset{ID: id, Name: Localized(doc.Name), Status: statusType(doc.Status)}, nil
}

// statusType reads a status that is either plain text or an object with a type,
// as elsewhere in the API. We haven't recorded which one rulesets use.
func statusType(v any) string {
	if m, ok := v.(map[string]any); ok {
		v = m["type"]
	}
	s, _ := v.(string)
	return s
}

// AuctionHouses lists the houses in one ruleset's auctions index.
func (c *Client) AuctionHouses(ctx context.Context, rs Entry) ([]auction.House, error) {
	path := fmt.Sprintf("/data/wow/ruleset/%d/auctions/index", rs.ID)
	body, err := c.getOK(ctx, path, c.DynamicNamespace())
	if err != nil {
		return nil, err
	}
	return parseHouses(rs, body)
}

// parseHouses reads an auctions index. Entries without a house ID are skipped.
func parseHouses(rs Entry, body []byte) ([]auction.House, error) {
	entries, err := Entries(body)
	if err != nil {
		return nil, fmt.Errorf("ruleset %d auctions index: %w", rs.ID, err)
	}
	var houses []auction.House
	for _, e := range entries {
		if e.ID == 0 {
			continue
		}
		houses = append(houses, auction.House{RulesetID: rs.ID, RulesetName: rs.Name, HouseID: e.ID, HouseName: e.Name})
	}
	return houses, nil
}
