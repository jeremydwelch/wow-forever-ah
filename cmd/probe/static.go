package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/money"
)

type staticCheck struct {
	Namespace string `json:"namespace"`
	Check     string `json:"check"`
	Status    int    `json:"status"`
	Summary   string `json:"summary,omitempty"`
	File      string `json:"file,omitempty"`
}

func runStatic(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("static", flag.ExitOnError)
	var cf common
	cf.register(fs)
	itemsFlag := fs.String("items", "", "comma-separated item IDs to look up (default: the most-listed items in a live house)")
	nsFlag := fs.String("namespaces", "", "comma-separated namespaces to try (default: static-forever-REGION plus classic/retail candidates)")
	sampleRuleset := fs.Int64("sample-ruleset", 2, "ruleset to sample item IDs from when -items is empty")
	_ = fs.Parse(args)

	c, err := cf.client()
	if err != nil {
		return err
	}
	items, err := parseIDs(*itemsFlag)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		if items, err = sampleItems(ctx, c, *sampleRuleset, 5); err != nil {
			return fmt.Errorf("sampling item IDs (or pass -items): %w", err)
		}
		fmt.Fprintf(os.Stderr, "sampled item IDs from live listings: %v\n", items)
	}
	namespaces := strings.Split(*nsFlag, ",")
	if *nsFlag == "" {
		r := c.Region()
		// Forever's static namespace name is unconfirmed; the others show whether
		// shared item IDs resolve elsewhere.
		namespaces = []string{"static-forever-" + r, "static-classic1x-" + r, "static-classic-" + r, "static-" + r}
	}

	runDir := filepath.Join(cf.outDir, "static-"+time.Now().UTC().Format("20060102T150405Z"))
	var checks []staticCheck
	record := func(ns, label string, res *blizzard.Response, summary string) {
		chk := staticCheck{Namespace: ns, Check: label, Status: res.Status, Summary: summary}
		if res.OK() {
			chk.File = filepath.Join(runDir, ns, strings.NewReplacer("/", "_", " ", "_").Replace(label)+".json")
			if err := writeRaw(chk.File, res.Body); err != nil {
				chk.Summary += " (save failed: " + err.Error() + ")"
			}
		} else {
			chk.Summary = res.Snippet()
		}
		checks = append(checks, chk)
	}

	for _, ns := range namespaces {
		ns = strings.TrimSpace(ns)
		for _, id := range items {
			res, err := c.Get(ctx, fmt.Sprintf("/data/wow/item/%d", id), ns, time.Time{})
			if err != nil {
				return err
			}
			record(ns, fmt.Sprintf("item/%d", id), res, itemSummary(res))
		}

		res, err := c.Get(ctx, fmt.Sprintf("/data/wow/media/item/%d", items[0]), ns, time.Time{})
		if err != nil {
			return err
		}
		record(ns, fmt.Sprintf("media/item/%d", items[0]), res, mediaSummary(res))

		res, err = c.Get(ctx, "/data/wow/item-class/index", ns, time.Time{})
		if err != nil {
			return err
		}
		record(ns, "item-class/index", res, entriesSummary(res))

		if err := checkProfessions(ctx, c, ns, record); err != nil {
			return err
		}
	}

	if err := writeJSON(filepath.Join(runDir, "report.json"), checks); err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAMESPACE\tCHECK\tSTATUS\tSUMMARY")
	for _, chk := range checks {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", chk.Namespace, chk.Check, chk.Status, truncate(chk.Summary, 90))
	}
	_ = w.Flush()
	fmt.Printf("\nResponses and report: %s\n", runDir)
	return nil
}

// checkProfessions walks profession index -> profession -> skill tier -> recipe,
// trying a few professions because some have no skill tiers.
func checkProfessions(ctx context.Context, c *blizzard.Client, ns string, record func(ns, label string, res *blizzard.Response, summary string)) error {
	res, err := c.Get(ctx, "/data/wow/profession/index", ns, time.Time{})
	if err != nil {
		return err
	}
	record(ns, "profession/index", res, entriesSummary(res))
	if !res.OK() {
		return nil
	}
	profs, _ := blizzard.Entries(res.Body)
	for i, p := range profs {
		if i == 5 {
			break
		}
		pres, err := c.GetHref(ctx, p.Href)
		if err != nil {
			return err
		}
		tiers, _ := blizzard.EntriesUnder(pres.Body, "skill_tiers")
		record(ns, fmt.Sprintf("profession/%d", p.ID), pres, fmt.Sprintf("%s: %d skill tiers", p.Name, len(tiers)))
		if len(tiers) == 0 {
			continue
		}
		tres, err := c.GetHref(ctx, tiers[0].Href)
		if err != nil {
			return err
		}
		recipes, _ := blizzard.EntriesUnder(tres.Body, "categories")
		record(ns, fmt.Sprintf("profession/%d/skill-tier/%d", p.ID, tiers[0].ID), tres,
			fmt.Sprintf("%s: %d recipes", tiers[0].Name, len(recipes)))
		if len(recipes) == 0 {
			continue
		}
		rres, err := c.GetHref(ctx, recipes[0].Href)
		if err != nil {
			return err
		}
		record(ns, fmt.Sprintf("recipe/%d", recipes[0].ID), rres, recipeSummary(rres))
		return nil
	}
	return nil
}

// sampleItems returns the n most-listed item IDs from the first house in
// ruleset that has any listings.
func sampleItems(ctx context.Context, c *blizzard.Client, ruleset int64, n int) ([]int64, error) {
	_, houses, err := discoverHouses(ctx, c, []int64{ruleset})
	if err != nil {
		return nil, err
	}
	for _, h := range houses {
		for _, kind := range []auction.Kind{auction.KindCommodity, auction.KindRegular} {
			res, err := c.Get(ctx, auctionsPath(h, kind), c.DynamicNamespace(), time.Time{})
			if err != nil {
				return nil, err
			}
			if !res.OK() {
				continue
			}
			doc, err := blizzard.ParseAuctions(res.Body)
			if err != nil || len(doc.Auctions) == 0 {
				continue
			}
			count := map[int64]int{}
			for _, a := range doc.Auctions {
				count[a.Item.ID]++
			}
			ids := make([]int64, 0, len(count))
			for id := range count {
				ids = append(ids, id)
			}
			sort.Slice(ids, func(i, j int) bool { return count[ids[i]] > count[ids[j]] })
			return ids[:min(n, len(ids))], nil
		}
	}
	return nil, fmt.Errorf("no listings found in ruleset %d", ruleset)
}

func asMap(res *blizzard.Response) map[string]any {
	var m map[string]any
	if !res.OK() || json.Unmarshal(res.Body, &m) != nil {
		return nil
	}
	return m
}

// field follows a path of object keys, e.g. field(m, "quality", "name").
func field(m map[string]any, path ...string) any {
	var v any = m
	for _, p := range path {
		mm, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = mm[p]
	}
	return v
}

func itemSummary(res *blizzard.Response) string {
	m := asMap(res)
	if m == nil {
		return ""
	}
	parts := []string{jsonString(field(m, "name"))}
	if q := jsonString(field(m, "quality", "name")); q != "" {
		parts = append(parts, q)
	}
	if cl := jsonString(field(m, "item_class", "name")); cl != "" {
		parts = append(parts, cl)
	}
	for _, k := range []string{"sell_price", "purchase_price"} {
		if v, ok := m[k].(float64); ok {
			parts = append(parts, fmt.Sprintf("%s=%s", k, money.Format(int64(v))))
		} else {
			parts = append(parts, k+"=absent")
		}
	}
	return strings.Join(parts, ", ")
}

func mediaSummary(res *blizzard.Response) string {
	assets, _ := field(asMap(res), "assets").([]any)
	if len(assets) == 0 {
		return ""
	}
	first, _ := assets[0].(map[string]any)
	return jsonString(first["value"])
}

func entriesSummary(res *blizzard.Response) string {
	if !res.OK() {
		return ""
	}
	entries, _ := blizzard.Entries(res.Body)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return fmt.Sprintf("%d entries: %s", len(entries), strings.Join(names, ", "))
}

func recipeSummary(res *blizzard.Response) string {
	m := asMap(res)
	if m == nil {
		return ""
	}
	reagents, _ := m["reagents"].([]any)
	crafted := jsonString(field(m, "crafted_item", "name"))
	if crafted == "" {
		crafted = jsonString(field(m, "alliance_crafted_item", "name"))
	}
	return fmt.Sprintf("%s: %d reagents, crafts %q", jsonString(m["name"]), len(reagents), crafted)
}
