package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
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

	if res, err := c.Get(ctx, fmt.Sprintf("/data/wow/item/%d", *itemID), c.StaticNamespace(), time.Time{}); err == nil {
		var item struct{ Name string }
		if res.OK() && json.Unmarshal(res.Body, &item) == nil && item.Name != "" {
			fmt.Printf("Item %d: %s\n\n", *itemID, item.Name)
		}
	}

	type row struct {
		h        house
		kind     auction.Kind
		err      string
		listings []blizzard.Auction
	}
	var rows []row
	for _, h := range houses {
		for _, k := range kinds {
			rows = append(rows, row{h: h, kind: k})
		}
	}
	forEach(len(rows), *parallel, func(i int) {
		r := &rows[i]
		res, err := c.Get(ctx, auctionsPath(r.h, r.kind), c.DynamicNamespace(), time.Time{})
		if err != nil {
			r.err = err.Error()
			return
		}
		if !res.OK() {
			r.err = fmt.Sprintf("HTTP %d", res.Status)
			return
		}
		doc, err := blizzard.ParseAuctions(res.Body)
		if err != nil {
			r.err = err.Error()
			return
		}
		for _, a := range doc.Auctions {
			if a.Item.ID == *itemID {
				r.listings = append(r.listings, a)
			}
		}
		sortByUnitPrice(r.listings)
	})
	if err := ctx.Err(); err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "RULESET\tHOUSE\tNAME\tKIND\tLISTINGS\tTOTAL QTY\tCHEAPEST (per unit x qty, time left)")
	for _, r := range rows {
		if r.err != "" {
			fmt.Fprintf(w, "%d\t%d\t%s\t%s\t-\t-\terror: %s\n", r.h.RulesetID, r.h.HouseID, r.h.HouseName, r.kind, truncate(r.err, 60))
			continue
		}
		if len(r.listings) == 0 {
			continue
		}
		var qty int64
		for _, a := range r.listings {
			qty += a.Quantity
		}
		var cheap []string
		for _, a := range r.listings[:min(*limit, len(r.listings))] {
			cheap = append(cheap, fmt.Sprintf("%s x%d %s", priceLabel(a), a.Quantity, a.TimeLeft))
		}
		fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%d\t%d\t%s\n", r.h.RulesetID, r.h.HouseID, r.h.HouseName, r.kind, len(r.listings), qty, strings.Join(cheap, "; "))
	}
	_ = w.Flush()
	fmt.Println("\nCompare these prices and quantities with your in-game AH to identify your house.")
	return nil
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
