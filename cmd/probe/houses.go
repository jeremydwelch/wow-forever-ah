package main

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// knownRulesets is the fallback when the ruleset index can't be read
// (1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP, per the community post).
var knownRulesets = []int64{1, 2, 3, 15}

// house is a (ruleset, auction house) pair; see auction.House.
type house = auction.House

// kinds are the two listing endpoints per house.
var kinds = auction.Kinds

func auctionsPath(h house, k auction.Kind) string {
	return blizzard.AuctionsPath(h.RulesetID, h.HouseID, k)
}

// discoverHouses reads the ruleset index (unless rulesets are given) and each
// ruleset's auctions index. Problems with individual rulesets are warnings.
func discoverHouses(ctx context.Context, c *blizzard.Client, only []int64) ([]blizzard.Entry, []house, error) {
	rulesets := listRulesets(ctx, c, only)
	var houses []house
	for _, rs := range rulesets {
		hs, err := c.AuctionHouses(ctx, rs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: ruleset %d auctions index: %v\n", rs.ID, err)
			continue
		}
		houses = append(houses, hs...)
	}
	if len(houses) == 0 {
		return rulesets, nil, fmt.Errorf("no auction houses found")
	}
	return rulesets, houses, nil
}

// listRulesets returns the given rulesets, else the ruleset index, else
// knownRulesets if the index can't be read or is empty.
func listRulesets(ctx context.Context, c *blizzard.Client, only []int64) []blizzard.Entry {
	if len(only) > 0 {
		return entriesFor(only)
	}
	rulesets, err := c.Rulesets(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: ruleset index: %v\n", err)
	}
	if len(rulesets) == 0 {
		fmt.Fprintf(os.Stderr, "warning: no rulesets found in index; falling back to %v\n", knownRulesets)
		return entriesFor(knownRulesets)
	}
	return rulesets
}

func entriesFor(ids []int64) []blizzard.Entry {
	out := make([]blizzard.Entry, len(ids))
	for i, id := range ids {
		out[i] = blizzard.Entry{ID: id}
	}
	return out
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
