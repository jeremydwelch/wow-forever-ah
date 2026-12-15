package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/money"
)

type reagentRow struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Recipes       int      `json:"recipes"`
	Professions   []string `json:"professions"`
	PurchasePrice int64    `json:"purchase_price"`
	PurchaseQty   int64    `json:"purchase_quantity"`
	SellPrice     int64    `json:"sell_price"`
	Vendor        bool     `json:"vendor"`
}

type vendorProblem struct {
	ID      int64  `json:"id"`
	Listed  string `json:"listed_name"`
	Problem string `json:"problem"`
}

type reagentsReport struct {
	Namespace      string          `json:"namespace"`
	Recipes        int             `json:"recipes"`
	RecipeFailures int             `json:"recipe_fetch_failures"`
	ItemFailures   int             `json:"item_fetch_failures"`
	Reagents       []reagentRow    `json:"reagents"`
	VendorProblems []vendorProblem `json:"vendor_list_problems"`
}

// incomplete reports whether any request failed, which makes "not found"
// and "not a reagent" findings unreliable.
func (r *reagentsReport) incomplete() bool { return r.RecipeFailures > 0 || r.ItemFailures > 0 }

// runReagents walks every recipe in the static namespace, lists each reagent
// with its prices, marks the ones in the vendor item list, and checks every
// vendor list entry against the API (the ID exists and the name matches).
func runReagents(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("reagents", flag.ExitOnError)
	var cf common
	cf.register(fs)
	vendorFile := fs.String("vendor-items", "", "vendor item list to check (default: the built-in internal/catalog/vendor_items.json)")
	concurrency := fs.Int("concurrency", 8, "parallel requests")
	_ = fs.Parse(args)

	vendor, err := catalog.LoadVendorItems(*vendorFile)
	if err != nil {
		return err
	}
	c, err := cf.client()
	if err != nil {
		return err
	}
	rep, err := buildReagentsReport(ctx, c, vendor, *concurrency)
	if err != nil {
		return err
	}

	runDir := filepath.Join(cf.outDir, "reagents-"+time.Now().UTC().Format("20060102T150405Z"))
	if err := writeJSON(filepath.Join(runDir, "report.json"), rep); err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "VENDOR\tID\tNAME\tRECIPES\tPURCHASE\tPER\tSELL\tPROFESSIONS")
	for _, r := range rep.Reagents {
		mark := ""
		if r.Vendor {
			mark = "yes"
		}
		fmt.Fprintf(w, "%s\t%d\t%s\t%d\t%s\t%d\t%s\t%s\n", mark, r.ID, r.Name, r.Recipes,
			money.Format(r.PurchasePrice), r.PurchaseQty, money.Format(r.SellPrice), strings.Join(r.Professions, ", "))
	}
	_ = w.Flush()
	fmt.Printf("\n%d recipes, %d distinct reagents, %d in the vendor list.\n", rep.Recipes, len(rep.Reagents), len(vendor.Items))
	if len(rep.VendorProblems) > 0 {
		fmt.Println("\nVendor list problems:")
		for _, p := range rep.VendorProblems {
			fmt.Printf("  %d %q: %s\n", p.ID, p.Listed, p.Problem)
		}
	}
	fmt.Printf("\nReport: %s\n", runDir)
	if rep.incomplete() {
		return fmt.Errorf("incomplete: %d recipe and %d item requests failed; rerun before trusting the vendor list checks",
			rep.RecipeFailures, rep.ItemFailures)
	}
	return nil
}

// buildReagentsReport does the API work for runReagents. Failed recipe and
// item requests are counted rather than fatal, so one bad item doesn't throw
// away a 2,500-request run; the "not a reagent in any recipe" check is
// skipped when any recipe failed, because it would be unreliable.
func buildReagentsReport(ctx context.Context, c *blizzard.Client, vendor *catalog.VendorItems, concurrency int) (*reagentsReport, error) {
	ns := c.StaticNamespace()
	recipes, err := allRecipes(ctx, c, ns, concurrency)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "found %d recipes, fetching them\n", len(recipes))
	rep := &reagentsReport{Namespace: ns, Recipes: len(recipes)}

	var (
		mu   sync.Mutex
		rows = map[int64]*reagentRow{}
	)
	forEach(len(recipes), concurrency, func(i int) {
		if ctx.Err() != nil {
			return
		}
		res, err := c.GetHref(ctx, recipes[i].href)
		var doc struct {
			Reagents []struct {
				Reagent struct {
					ID   int64 `json:"id"`
					Name any   `json:"name"`
				} `json:"reagent"`
			} `json:"reagents"`
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil || !res.OK() || json.Unmarshal(res.Body, &doc) != nil {
			rep.RecipeFailures++
			return
		}
		for _, r := range doc.Reagents {
			row := rows[r.Reagent.ID]
			if row == nil {
				row = &reagentRow{ID: r.Reagent.ID, Name: blizzard.Localized(r.Reagent.Name)}
				rows[r.Reagent.ID] = row
			}
			row.Recipes++
			if !slices.Contains(row.Professions, recipes[i].profession) {
				row.Professions = append(row.Professions, recipes[i].profession)
			}
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Fetch item data for every reagent and every vendor list entry.
	ids := map[int64]bool{}
	for id := range rows {
		ids[id] = true
	}
	for _, it := range vendor.Items {
		ids[it.ID] = true
	}
	idList := make([]int64, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	type itemInfo struct {
		status              int // HTTP status; 0 if the request or decoding failed
		name                string
		purchase, sell, qty int64
	}
	items := make([]itemInfo, len(idList))
	forEach(len(idList), concurrency, func(i int) {
		if ctx.Err() != nil {
			return
		}
		res, err := c.Get(ctx, fmt.Sprintf("/data/wow/item/%d", idList[i]), ns, time.Time{})
		if err != nil {
			return
		}
		items[i].status = res.Status
		if !res.OK() {
			return
		}
		var doc struct {
			Name          any   `json:"name"`
			PurchasePrice int64 `json:"purchase_price"`
			PurchaseQty   int64 `json:"purchase_quantity"`
			SellPrice     int64 `json:"sell_price"`
		}
		if json.Unmarshal(res.Body, &doc) != nil {
			items[i].status = 0
			return
		}
		items[i] = itemInfo{status: res.Status, name: blizzard.Localized(doc.Name), purchase: doc.PurchasePrice, sell: doc.SellPrice, qty: doc.PurchaseQty}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info := map[int64]itemInfo{}
	for i, id := range idList {
		info[id] = items[i]
		if s := items[i].status; s != http.StatusOK && s != http.StatusNotFound {
			rep.ItemFailures++
		}
	}

	for _, it := range vendor.Items {
		in := info[it.ID]
		var problem string
		switch {
		case in.status == http.StatusNotFound:
			problem = "item not found in " + ns
		case in.status != http.StatusOK:
			problem = "item request failed; rerun to check this entry"
		case in.name != it.Name:
			problem = fmt.Sprintf("API name is %q", in.name)
		case in.purchase <= 0:
			problem = "no purchase_price"
		case rows[it.ID] == nil && rep.RecipeFailures == 0:
			problem = "not a reagent in any recipe"
		}
		if problem != "" {
			rep.VendorProblems = append(rep.VendorProblems, vendorProblem{it.ID, it.Name, problem})
		}
	}

	for _, r := range rows {
		in := info[r.ID]
		r.PurchasePrice, r.PurchaseQty, r.SellPrice = in.purchase, in.qty, in.sell
		_, r.Vendor = vendor.Get(r.ID)
		sort.Strings(r.Professions)
		rep.Reagents = append(rep.Reagents, *r)
	}
	sort.Slice(rep.Reagents, func(i, j int) bool {
		a, b := rep.Reagents[i], rep.Reagents[j]
		if a.Vendor != b.Vendor {
			return a.Vendor
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	return rep, nil
}

type recipeRef struct {
	href, profession string
}

// allRecipes walks profession index -> professions -> skill tiers and returns
// every recipe link, skipping test professions. Any failed request is an
// error: a missing profession or tier would silently drop its recipes.
func allRecipes(ctx context.Context, c *blizzard.Client, ns string, concurrency int) ([]recipeRef, error) {
	res, err := c.Get(ctx, "/data/wow/profession/index", ns, time.Time{})
	if err != nil {
		return nil, err
	}
	if !res.OK() {
		return nil, fmt.Errorf("profession index: HTTP %d", res.Status)
	}
	profs, err := blizzard.Entries(res.Body)
	if err != nil {
		return nil, fmt.Errorf("profession index: %w", err)
	}

	type tierRef struct{ href, profession string }
	var tiers []tierRef
	for _, p := range profs {
		if strings.Contains(p.Name, "[DNT]") {
			continue
		}
		pres, err := c.GetHref(ctx, p.Href)
		if err != nil {
			return nil, err
		}
		if !pres.OK() {
			return nil, fmt.Errorf("profession %d (%s): HTTP %d", p.ID, p.Name, pres.Status)
		}
		ts, err := blizzard.EntriesUnder(pres.Body, "skill_tiers")
		if err != nil {
			return nil, fmt.Errorf("profession %d (%s): %w", p.ID, p.Name, err)
		}
		for _, t := range ts {
			tiers = append(tiers, tierRef{t.Href, p.Name})
		}
	}

	var (
		mu   sync.Mutex
		out  []recipeRef
		seen = map[string]bool{}
		errs []error
	)
	forEach(len(tiers), concurrency, func(i int) {
		var rs []blizzard.Entry
		tres, err := c.GetHref(ctx, tiers[i].href)
		if err == nil && !tres.OK() {
			err = fmt.Errorf("HTTP %d", tres.Status)
		}
		if err == nil {
			rs, err = blizzard.EntriesUnder(tres.Body, "categories")
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			errs = append(errs, fmt.Errorf("%s skill tier %s: %w", tiers[i].profession, tiers[i].href, err))
			return
		}
		for _, r := range rs {
			if !seen[r.Href] {
				seen[r.Href] = true
				out = append(out, recipeRef{r.Href, tiers[i].profession})
			}
		}
	})
	if len(errs) > 0 {
		return nil, errs[0]
	}
	sort.Slice(out, func(i, j int) bool { return out[i].href < out[j].href })
	return out, nil
}
