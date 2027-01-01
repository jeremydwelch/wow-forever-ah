package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/money"
)

func runFind(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("find", flag.ExitOnError)
	var cf common
	cf.register(fs)
	itemID := fs.Int64("item", 0, "item ID to look for (required; find it on Wowhead or in-game)")
	limit := fs.Int("limit", 5, "cheapest listings to show per house")
	parallel := fs.Int("parallel", 4, "concurrent requests")
	_ = fs.Parse(args)
	if *itemID == 0 {
		fs.Usage()
		return fmt.Errorf("-item is required")
	}

	c, err := cf.client()
	if err != nil {
		return err
	}
	only, err := cf.rulesetIDs()
	if err != nil {
		return err
	}
	houses, err := discoverHouses(ctx, c, only)
	if err != nil {
		return err
	}

	if name := itemName(ctx, c, *itemID); name != "" {
		fmt.Printf("Item %d: %s\n\n", *itemID, name)
	}
	rows := findItem(ctx, c, houses, *itemID, *parallel)
	if err := ctx.Err(); err != nil {
		return err
	}
	printFound(os.Stdout, rows, *limit)
	return nil
}

// foundRow is one endpoint's listings of the item, cheapest first, or why it
// couldn't be read.
type foundRow struct {
	h        house
	kind     auction.Kind
	err      error
	listings []blizzard.Auction
}

// itemName is the item's name, or "" if it can't be read.
func itemName(ctx context.Context, c *blizzard.Client, itemID int64) string {
	res, err := c.Get(ctx, fmt.Sprintf("/data/wow/item/%d", itemID), c.StaticNamespace(), time.Time{})
	var item struct{ Name string }
	if err != nil || !res.OK() || json.Unmarshal(res.Body, &item) != nil {
		return ""
	}
	return item.Name
}

// findItem looks for the item in both endpoints of every house.
func findItem(ctx context.Context, c *blizzard.Client, houses []house, itemID int64, parallel int) []foundRow {
	var rows []foundRow
	for _, h := range houses {
		for _, k := range kinds {
			rows = append(rows, foundRow{h: h, kind: k})
		}
	}
	forEach(len(rows), parallel, func(i int) {
		r := &rows[i]
		var all []blizzard.Auction
		all, r.err = fetchAuctions(ctx, c, r.h, r.kind)
		r.listings = listingsOf(all, itemID)
	})
	return rows
}

func fetchAuctions(ctx context.Context, c *blizzard.Client, h house, k auction.Kind) ([]blizzard.Auction, error) {
	res, err := c.Get(ctx, auctionsPath(h, k), c.DynamicNamespace(), time.Time{})
	if err != nil {
		return nil, err
	}
	if !res.OK() {
		return nil, fmt.Errorf("HTTP %d", res.Status)
	}
	doc, err := blizzard.ParseAuctions(res.Body)
	if err != nil {
		return nil, err
	}
	return doc.Auctions, nil
}

// listingsOf returns the item's listings, cheapest first.
func listingsOf(all []blizzard.Auction, itemID int64) []blizzard.Auction {
	var out []blizzard.Auction
	for _, a := range all {
		if a.Item.ID == itemID {
			out = append(out, a)
		}
	}
	sortByUnitPrice(out)
	return out
}

// printFound prints each house that has the item, with its cheapest listings.
func printFound(out io.Writer, rows []foundRow, limit int) {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "RULESET\tHOUSE\tNAME\tKIND\tLISTINGS\tTOTAL QTY\tCHEAPEST (per unit x qty, time left)")
	for _, r := range rows {
		if r.err == nil && len(r.listings) == 0 {
			continue
		}
		fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%s\n", r.h.RulesetID, r.h.HouseID, r.h.HouseName, r.kind, r.found(limit))
	}
	_ = w.Flush()
	fmt.Fprintln(out, "\nCompare these prices and quantities with your in-game AH to identify your house.")
}

// found is the last three columns of the table.
func (r foundRow) found(limit int) string {
	if r.err != nil {
		return "-\t-\terror: " + truncate(r.err.Error(), 60)
	}
	var qty int64
	var cheap []string
	for i, a := range r.listings {
		qty += a.Quantity
		if i < limit {
			cheap = append(cheap, fmt.Sprintf("%s x%d %s", priceLabel(a), a.Quantity, a.TimeLeft))
		}
	}
	return fmt.Sprintf("%d\t%d\t%s", len(r.listings), qty, strings.Join(cheap, "; "))
}

// sortByUnitPrice orders listings cheapest first, with listings that have no
// buyout or unit price (bid-only) last.
func sortByUnitPrice(listings []blizzard.Auction) {
	sort.SliceStable(listings, func(a, b int) bool {
		pa, oka := listings[a].PerUnit()
		pb, okb := listings[b].PerUnit()
		if oka != okb {
			return oka
		}
		return pa < pb
	})
}

// priceLabel is the per-unit price, or "bid only" when there's no buyout.
func priceLabel(a blizzard.Auction) string {
	if p, ok := a.PerUnit(); ok {
		return money.Format(p)
	}
	if a.Bid != nil {
		return "bid only (" + money.Format(*a.Bid) + ")"
	}
	return "bid only"
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
