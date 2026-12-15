package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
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
	ns := c.StaticNamespace()

	recipes, err := allRecipes(ctx, c, ns, *concurrency)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "found %d recipes, fetching them\n", len(recipes))

	var (
		mu     sync.Mutex
		rows   = map[int64]*reagentRow{}
		failed int
	)
	forEach(len(recipes), *concurrency, func(i int) {
		res, err := c.GetHref(ctx, recipes[i].href)
		var doc struct {
			Reagents []struct {
				Reagent struct {
					ID   int64           `json:"id"`
					Name json.RawMessage `json:"name"`
				} `json:"reagent"`
			} `json:"reagents"`
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil || !res.OK() || json.Unmarshal(res.Body, &doc) != nil {
			failed++
			return
		}
		for _, r := range doc.Reagents {
			row := rows[r.Reagent.ID]
			if row == nil {
				row = &reagentRow{ID: r.Reagent.ID, Name: localized(r.Reagent.Name)}
				rows[r.Reagent.ID] = row
			}
			row.Recipes++
			if !slices.Contains(row.Professions, recipes[i].profession) {
				row.Professions = append(row.Professions, recipes[i].profession)
			}
		}
	})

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
		found               bool
		name                string
		purchase, sell, qty int64
	}
	items := make([]itemInfo, len(idList))
	forEach(len(idList), *concurrency, func(i int) {
		res, err := c.Get(ctx, fmt.Sprintf("/data/wow/item/%d", idList[i]), ns, time.Time{})
		if err != nil || !res.OK() {
			return
		}
		var doc struct {
			Name          json.RawMessage `json:"name"`
			PurchasePrice int64           `json:"purchase_price"`
			PurchaseQty   int64           `json:"purchase_quantity"`
			SellPrice     int64           `json:"sell_price"`
		}
		if json.Unmarshal(res.Body, &doc) == nil {
			items[i] = itemInfo{found: true, name: localized(doc.Name), purchase: doc.PurchasePrice, sell: doc.SellPrice, qty: doc.PurchaseQty}
		}
	})
	info := map[int64]itemInfo{}
	for i, id := range idList {
		info[id] = items[i]
	}

	var problems []vendorProblem
	for _, it := range vendor.Items {
		in := info[it.ID]
		switch {
		case !in.found:
			problems = append(problems, vendorProblem{it.ID, it.Name, "item not found in " + ns})
		case in.name != it.Name:
			problems = append(problems, vendorProblem{it.ID, it.Name, fmt.Sprintf("API name is %q", in.name)})
		case in.purchase <= 0:
			problems = append(problems, vendorProblem{it.ID, it.Name, "no purchase_price"})
		case rows[it.ID] == nil:
			problems = append(problems, vendorProblem{it.ID, it.Name, "not a reagent in any recipe"})
		}
	}

	out := make([]reagentRow, 0, len(rows))
	for _, r := range rows {
		in := info[r.ID]
		r.PurchasePrice, r.PurchaseQty, r.SellPrice = in.purchase, in.qty, in.sell
		_, r.Vendor = vendor.Get(r.ID)
		sort.Strings(r.Professions)
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Vendor != out[j].Vendor {
			return out[i].Vendor
		}
		return out[i].Name < out[j].Name
	})

	runDir := filepath.Join(cf.outDir, "reagents-"+time.Now().UTC().Format("20060102T150405Z"))
	report := map[string]any{"namespace": ns, "recipes": len(recipes), "recipe_fetch_failures": failed, "reagents": out, "vendor_list_problems": problems}
	if err := writeJSON(filepath.Join(runDir, "report.json"), report); err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "VENDOR\tID\tNAME\tRECIPES\tPURCHASE\tPER\tSELL\tPROFESSIONS")
	for _, r := range out {
		mark := ""
		if r.Vendor {
			mark = "yes"
		}
		fmt.Fprintf(w, "%s\t%d\t%s\t%d\t%s\t%d\t%s\t%s\n", mark, r.ID, r.Name, r.Recipes,
			money.Format(r.PurchasePrice), r.PurchaseQty, money.Format(r.SellPrice), strings.Join(r.Professions, ", "))
	}
	_ = w.Flush()
	fmt.Printf("\n%d recipes (%d failed to fetch), %d distinct reagents, %d in the vendor list.\n", len(recipes), failed, len(out), len(vendor.Items))
	if len(problems) > 0 {
		fmt.Println("\nVendor list problems:")
		for _, p := range problems {
			fmt.Printf("  %d %q: %s\n", p.ID, p.Listed, p.Problem)
		}
	}
	fmt.Printf("\nReport: %s\n", runDir)
	return nil
}

type recipeRef struct {
	href, profession string
}

// allRecipes walks profession index -> professions -> skill tiers and returns
// every recipe link, skipping test professions.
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
		return nil, err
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
		ts, _ := blizzard.EntriesUnder(pres.Body, "skill_tiers")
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
		tres, err := c.GetHref(ctx, tiers[i].href)
		var rs []blizzard.Entry
		if err == nil {
			rs, _ = blizzard.EntriesUnder(tres.Body, "categories")
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			errs = append(errs, err)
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

// localized returns a name that is either a plain string or a locale map
// (preferring en_US).
func localized(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil {
		if v, ok := m["en_US"]; ok {
			return v
		}
		for _, v := range m {
			return v
		}
	}
	return ""
}
