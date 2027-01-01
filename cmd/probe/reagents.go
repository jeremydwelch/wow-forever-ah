package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	printReagents(os.Stdout, rep, len(vendor.Items))
	fmt.Printf("\nReport: %s\n", runDir)
	if rep.incomplete() {
		return fmt.Errorf("incomplete: %d recipe and %d item requests failed; rerun before trusting the vendor list checks",
			rep.RecipeFailures, rep.ItemFailures)
	}
	return nil
}

func printReagents(out io.Writer, rep *reagentsReport, listed int) {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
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
	fmt.Fprintf(out, "\n%d recipes, %d distinct reagents, %d in the vendor list.\n", rep.Recipes, len(rep.Reagents), listed)
	if len(rep.VendorProblems) > 0 {
		fmt.Fprintln(out, "\nVendor list problems:")
		for _, p := range rep.VendorProblems {
			fmt.Fprintf(out, "  %d %q: %s\n", p.ID, p.Listed, p.Problem)
		}
	}
}

// buildReagentsReport does the API work for runReagents. Failed recipe and
// item requests are counted rather than fatal, so one bad item doesn't throw
// away a 2,500-request run.
func buildReagentsReport(ctx context.Context, c *blizzard.Client, vendor *catalog.VendorItems, concurrency int) (*reagentsReport, error) {
	recipes, err := allRecipes(ctx, c, c.StaticNamespace(), concurrency)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "found %d recipes, fetching them\n", len(recipes))
	docs := fetchRecipes(ctx, c, recipes, concurrency)
	rows, failures := countReagents(recipes, docs)
	items := fetchItems(ctx, c, itemIDs(rows, vendor), concurrency)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &reagentsReport{
		Namespace: c.StaticNamespace(), Recipes: len(recipes), RecipeFailures: failures, ItemFailures: countFailed(items),
		Reagents:       pricedReagents(rows, items, vendor),
		VendorProblems: checkVendorList(vendor, items, rows, failures == 0),
	}, nil
}

type recipeDoc struct {
	Reagents []struct {
		Reagent struct {
			ID   int64 `json:"id"`
			Name any   `json:"name"`
		} `json:"reagent"`
	} `json:"reagents"`
}

// fetchRecipes gets each recipe's document, nil where the request failed.
func fetchRecipes(ctx context.Context, c *blizzard.Client, recipes []recipeRef, concurrency int) []*recipeDoc {
	docs := make([]*recipeDoc, len(recipes))
	forEach(len(recipes), concurrency, func(i int) {
		res, err := c.GetHref(ctx, recipes[i].href)
		var doc recipeDoc
		if err == nil && res.OK() && json.Unmarshal(res.Body, &doc) == nil {
			docs[i] = &doc
		}
	})
	return docs
}

// countReagents finds each reagent's recipes and professions, and how many
// recipes have no document.
func countReagents(recipes []recipeRef, docs []*recipeDoc) (rows map[int64]*reagentRow, failures int) {
	rows = map[int64]*reagentRow{}
	for i, doc := range docs {
		if doc == nil {
			failures++
			continue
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
	}
	return rows, failures
}

// itemIDs lists every reagent and every vendor list entry once.
func itemIDs(rows map[int64]*reagentRow, vendor *catalog.VendorItems) []int64 {
	ids := slices.Collect(maps.Keys(rows))
	for _, it := range vendor.Items {
		ids = append(ids, it.ID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

type itemInfo struct {
	status              int // HTTP status; 0 if the request or decoding failed
	name                string
	purchase, sell, qty int64
}

func fetchItems(ctx context.Context, c *blizzard.Client, ids []int64, concurrency int) map[int64]itemInfo {
	items := make([]itemInfo, len(ids))
	forEach(len(ids), concurrency, func(i int) { items[i] = fetchItem(ctx, c, ids[i]) })
	out := make(map[int64]itemInfo, len(ids))
	for i, id := range ids {
		out[id] = items[i]
	}
	return out
}

func fetchItem(ctx context.Context, c *blizzard.Client, id int64) itemInfo {
	res, err := c.Get(ctx, fmt.Sprintf("/data/wow/item/%d", id), c.StaticNamespace(), time.Time{})
	if err != nil {
		return itemInfo{}
	}
	if !res.OK() {
		return itemInfo{status: res.Status}
	}
	var doc struct {
		Name          any   `json:"name"`
		PurchasePrice int64 `json:"purchase_price"`
		PurchaseQty   int64 `json:"purchase_quantity"`
		SellPrice     int64 `json:"sell_price"`
	}
	if json.Unmarshal(res.Body, &doc) != nil {
		return itemInfo{}
	}
	return itemInfo{status: res.Status, name: blizzard.Localized(doc.Name), purchase: doc.PurchasePrice, sell: doc.SellPrice, qty: doc.PurchaseQty}
}

// countFailed counts requests that failed. "Not found" is an answer.
func countFailed(items map[int64]itemInfo) int {
	n := 0
	for _, in := range items {
		if in.status != http.StatusOK && in.status != http.StatusNotFound {
			n++
		}
	}
	return n
}

// checkVendorList says what's wrong with each vendor list entry. allRead means
// every recipe was read: without that, "not a reagent" would be unreliable.
func checkVendorList(vendor *catalog.VendorItems, items map[int64]itemInfo, rows map[int64]*reagentRow, allRead bool) []vendorProblem {
	var out []vendorProblem
	for _, it := range vendor.Items {
		in := items[it.ID]
		var problem string
		switch {
		case in.status == http.StatusNotFound:
			problem = "item not found"
		case in.status != http.StatusOK:
			problem = "item request failed; rerun to check this entry"
		case in.name != it.Name:
			problem = fmt.Sprintf("API name is %q", in.name)
		case in.purchase <= 0:
			problem = "no purchase_price"
		case rows[it.ID] == nil && allRead:
			problem = "not a reagent in any recipe"
		default:
			continue
		}
		out = append(out, vendorProblem{it.ID, it.Name, problem})
	}
	return out
}

// pricedReagents adds prices to the reagents, and sorts them: those in the
// vendor list first, then by name.
func pricedReagents(rows map[int64]*reagentRow, items map[int64]itemInfo, vendor *catalog.VendorItems) []reagentRow {
	var out []reagentRow
	for _, r := range rows {
		in := items[r.ID]
		r.PurchasePrice, r.PurchaseQty, r.SellPrice = in.purchase, in.qty, in.sell
		_, r.Vendor = vendor.Get(r.ID)
		slices.Sort(r.Professions)
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b reagentRow) int {
		if a.Vendor != b.Vendor {
			if a.Vendor {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// recipeRef links to a recipe, or to a skill tier that lists some.
type recipeRef struct {
	href, profession string
}

// allRecipes walks profession index -> professions -> skill tiers and returns
// every recipe link, skipping test professions. Any failed request is an
// error: a missing profession or tier would silently drop its recipes.
func allRecipes(ctx context.Context, c *blizzard.Client, ns string, concurrency int) ([]recipeRef, error) {
	tiers, err := allTiers(ctx, c, ns)
	if err != nil {
		return nil, err
	}
	lists := make([][]blizzard.Entry, len(tiers))
	errs := make([]error, len(tiers))
	forEach(len(tiers), concurrency, func(i int) {
		lists[i], errs[i] = entriesAt(ctx, c, tiers[i].href, "categories")
	})
	var out []recipeRef
	for i, t := range tiers {
		if errs[i] != nil {
			return nil, fmt.Errorf("%s skill tier %s: %w", t.profession, t.href, errs[i])
		}
		for _, r := range lists[i] {
			out = append(out, recipeRef{r.Href, t.profession})
		}
	}
	// A recipe can be in several categories.
	slices.SortStableFunc(out, func(a, b recipeRef) int { return cmp.Compare(a.href, b.href) })
	return slices.CompactFunc(out, func(a, b recipeRef) bool { return a.href == b.href }), nil
}

// allTiers lists every profession's skill tiers.
func allTiers(ctx context.Context, c *blizzard.Client, ns string) ([]recipeRef, error) {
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
	var tiers []recipeRef
	for _, p := range profs {
		if strings.Contains(p.Name, "[DNT]") {
			continue
		}
		ts, err := entriesAt(ctx, c, p.Href, "skill_tiers")
		if err != nil {
			return nil, fmt.Errorf("profession %d (%s): %w", p.ID, p.Name, err)
		}
		for _, t := range ts {
			tiers = append(tiers, recipeRef{t.Href, p.Name})
		}
	}
	return tiers, nil
}

// entriesAt gets a document and lists the links under one of its fields.
func entriesAt(ctx context.Context, c *blizzard.Client, href, field string) ([]blizzard.Entry, error) {
	res, err := c.GetHref(ctx, href)
	if err != nil {
		return nil, err
	}
	if !res.OK() {
		return nil, fmt.Errorf("HTTP %d", res.Status)
	}
	return blizzard.EntriesUnder(res.Body, field)
}
