package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// knownRulesets is the fallback when the ruleset index can't be read
// (1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP, per the community post).
var knownRulesets = []int64{1, 2, 3, 15}

// house is one (ruleset, auction house) pair from an auctions index. The same
// house ID can appear under several rulesets.
type house struct {
	RulesetID   int64  `json:"ruleset_id"`
	RulesetName string `json:"ruleset_name,omitempty"`
	HouseID     int64  `json:"house_id"`
	HouseName   string `json:"house_name,omitempty"`
}

func (h house) String() string { return fmt.Sprintf("r%d/h%d", h.RulesetID, h.HouseID) }

// kinds are the two listing endpoints per house.
var kinds = []string{"regular", "commodities"}

func auctionsPath(h house, kind string) string {
	p := fmt.Sprintf("/data/wow/ruleset/%d/auctions/%d", h.RulesetID, h.HouseID)
	if kind == "commodities" {
		p += "/commodities"
	}
	return p
}

// discoverHouses reads the ruleset index (unless rulesets are given) and each
// ruleset's auctions index. Problems with individual rulesets are warnings.
func discoverHouses(ctx context.Context, c *blizzard.Client, only []int64) ([]blizzard.Entry, []house, error) {
	var rulesets []blizzard.Entry
	if len(only) > 0 {
		for _, id := range only {
			rulesets = append(rulesets, blizzard.Entry{ID: id})
		}
	} else {
		res, err := c.Get(ctx, "/data/wow/ruleset/index", c.DynamicNamespace(), time.Time{})
		if err != nil {
			return nil, nil, err
		}
		if res.OK() {
			if rulesets, err = blizzard.Entries(res.Body); err != nil {
				return nil, nil, fmt.Errorf("ruleset index: %w", err)
			}
		} else {
			fmt.Fprintf(os.Stderr, "warning: ruleset index: HTTP %d: %s\n", res.Status, res.Snippet())
		}
		if len(rulesets) == 0 {
			fmt.Fprintf(os.Stderr, "warning: no rulesets found in index; falling back to %v\n", knownRulesets)
			for _, id := range knownRulesets {
				rulesets = append(rulesets, blizzard.Entry{ID: id})
			}
		}
	}

	var houses []house
	for _, rs := range rulesets {
		path := fmt.Sprintf("/data/wow/ruleset/%d/auctions/index", rs.ID)
		res, err := c.Get(ctx, path, c.DynamicNamespace(), time.Time{})
		if err != nil {
			return nil, nil, err
		}
		if !res.OK() {
			fmt.Fprintf(os.Stderr, "warning: ruleset %d auctions index: HTTP %d: %s\n", rs.ID, res.Status, res.Snippet())
			continue
		}
		entries, err := blizzard.Entries(res.Body)
		if err != nil {
			return nil, nil, fmt.Errorf("ruleset %d auctions index: %w", rs.ID, err)
		}
		for _, e := range entries {
			if e.ID == 0 {
				fmt.Fprintf(os.Stderr, "warning: ruleset %d: entry without a house ID: %s\n", rs.ID, e.Href)
				continue
			}
			houses = append(houses, house{RulesetID: rs.ID, RulesetName: rs.Name, HouseID: e.ID, HouseName: e.Name})
		}
	}
	if len(houses) == 0 {
		return rulesets, nil, fmt.Errorf("no auction houses found")
	}
	return rulesets, houses, nil
}

// forEach runs fn for i in [0,n) with at most limit concurrent calls. A limit
// below 1 is treated as 1.
func forEach(n, limit int, fn func(i int)) {
	sem := make(chan struct{}, max(limit, 1))
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			fn(i)
		}()
	}
	wg.Wait()
}
