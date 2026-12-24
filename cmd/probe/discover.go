package main

import (
	"compress/gzip"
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
)

type fetchResult struct {
	house
	Kind           auction.Kind      `json:"kind"`
	Status         int               `json:"status"`
	Error          string            `json:"error,omitempty"`
	WireBytes      int               `json:"wire_bytes"`
	Bytes          int               `json:"bytes"`
	Millis         int64             `json:"millis"`
	LastModified   *time.Time        `json:"last_modified,omitempty"`
	HasAuctionsKey bool              `json:"has_auctions_key"`
	Listings       int               `json:"listings"`
	DistinctItems  int               `json:"distinct_items"`
	WithBonusLists int               `json:"with_bonus_lists"`
	TopLevelKeys   []string          `json:"top_level_keys,omitempty"`
	AuctionFields  map[string]int    `json:"auction_fields,omitempty"`
	TimeLeft       map[string]int    `json:"time_left,omitempty"`
	AuctionsSHA256 string            `json:"auctions_sha256,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
}

type discoverReport struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Region      string           `json:"region"`
	Namespace   string           `json:"namespace"`
	Rulesets    []blizzard.Entry `json:"rulesets"`
	Houses      []house          `json:"houses"`
	Fetches     []fetchResult    `json:"fetches"`
	// IdenticalContent groups fetches whose auctions arrays are byte-identical
	// (e.g. the same house served under two rulesets).
	IdenticalContent [][]string `json:"identical_content,omitempty"`
}

func runDiscover(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("discover", flag.ExitOnError)
	var cf common
	cf.register(fs)
	samples := fs.Int("samples", 25, "save the first N raw listings per house/kind as test fixtures (0 = none)")
	full := fs.Bool("full", false, "also save every full response, gzipped (a few MB each)")
	parallel := fs.Int("parallel", 4, "concurrent requests")
	_ = fs.Parse(args)

	c, err := cf.client()
	if err != nil {
		return err
	}
	only, err := cf.rulesetIDs()
	if err != nil {
		return err
	}
	rulesets, houses, err := discoverHouses(ctx, c, only)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "found %d house entries across %d rulesets; fetching listings...\n", len(houses), len(rulesets))

	stamp := time.Now().UTC().Format("20060102T150405Z")
	runDir := filepath.Join(cf.outDir, "discover-"+stamp)

	type job struct {
		h    house
		kind auction.Kind
	}
	var jobs []job
	for _, h := range houses {
		for _, k := range kinds {
			jobs = append(jobs, job{h, k})
		}
	}
	results := make([]fetchResult, len(jobs))
	forEach(len(jobs), *parallel, func(i int) {
		j := jobs[i]
		r := fetchResult{house: j.h, Kind: j.kind}
		defer func() { results[i] = r }()

		res, err := c.Get(ctx, auctionsPath(j.h, j.kind), c.DynamicNamespace(), time.Time{})
		if err != nil {
			r.Error = err.Error()
			return
		}
		r.Status, r.WireBytes, r.Bytes, r.Millis = res.Status, res.WireBytes, len(res.Body), res.Duration.Milliseconds()
		r.Headers = interestingHeaders(res.Header)
		if !res.LastModified.IsZero() {
			lm := res.LastModified
			r.LastModified = &lm
		}
		if !res.OK() {
			r.Error = res.Snippet()
			return
		}
		doc, err := blizzard.ParseAuctions(res.Body)
		if err != nil {
			r.Error = err.Error()
			return
		}
		r.HasAuctionsKey, r.Listings = doc.HasAuctionsKey, len(doc.Auctions)
		r.TopLevelKeys, r.AuctionFields, r.AuctionsSHA256 = doc.TopLevelKeys, doc.AuctionFields, doc.AuctionsSHA256
		items := map[int64]bool{}
		r.TimeLeft = map[string]int{}
		for _, a := range doc.Auctions {
			items[a.Item.ID] = true
			r.TimeLeft[a.TimeLeft]++
			if len(a.Item.BonusLists) > 0 {
				r.WithBonusLists++
			}
		}
		r.DistinctItems = len(items)

		name := fmt.Sprintf("r%d-h%d-%s", j.h.RulesetID, j.h.HouseID, j.kind)
		if *samples > 0 && len(doc.RawAuctions) > 0 {
			n := min(*samples, len(doc.RawAuctions))
			sample := map[string]any{"auctions": doc.RawAuctions[:n]}
			if err := writeJSON(filepath.Join(runDir, "samples", name+".json"), sample); err != nil {
				r.Error = "saving sample: " + err.Error()
			}
		}
		if *full {
			if err := writeGzip(filepath.Join(runDir, "payloads", name+".json.gz"), res.Body); err != nil {
				r.Error = "saving payload: " + err.Error()
			}
		}
	})
	if err := ctx.Err(); err != nil {
		return err
	}

	report := discoverReport{
		GeneratedAt:      time.Now().UTC(),
		Region:           c.Region(),
		Namespace:        c.DynamicNamespace(),
		Rulesets:         rulesets,
		Houses:           houses,
		Fetches:          results,
		IdenticalContent: identicalGroups(results),
	}
	reportPath := filepath.Join(runDir, "report.json")
	if err := writeJSON(reportPath, report); err != nil {
		return err
	}

	printDiscover(report)
	fmt.Printf("\nReport: %s\n", reportPath)
	return nil
}

func printDiscover(r discoverReport) {
	fmt.Printf("Region %s, namespace %s\n\nRulesets:\n", r.Region, r.Namespace)
	for _, rs := range r.Rulesets {
		fmt.Printf("  %d  %s\n", rs.ID, rs.Name)
	}
	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "RULESET\tHOUSE\tNAME\tKIND\tSTATUS\tLISTINGS\tITEMS\tGZIP KB\tRAW KB\tMS\tLAST-MODIFIED\tNOTE")
	for _, f := range r.Fetches {
		lm := "-"
		if f.LastModified != nil {
			lm = f.LastModified.UTC().Format("01-02 15:04:05")
		}
		note := ""
		switch {
		case f.Error != "":
			note = truncate(f.Error, 60)
		case f.Status == 200 && !f.HasAuctionsKey:
			note = "empty (no auctions key)"
		}
		fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%s\t%s\n",
			f.RulesetID, f.HouseID, f.HouseName, f.Kind, f.Status, f.Listings, f.DistinctItems,
			f.WireBytes/1024, f.Bytes/1024, f.Millis, lm, note)
	}
	_ = w.Flush()

	if len(r.IdenticalContent) > 0 {
		fmt.Println("\nByte-identical auctions under different keys (don't double count these):")
		for _, g := range r.IdenticalContent {
			fmt.Println("  " + strings.Join(g, ", "))
		}
	}

	fields := map[string]int{}
	for _, f := range r.Fetches {
		for k, n := range f.AuctionFields {
			fields[f.Kind.String()+"."+k] += n
		}
	}
	if len(fields) > 0 {
		fmt.Println("\nListing fields seen (kind.field: count):")
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  %-32s %d\n", k, fields[k])
		}
	}

	if hdr := firstHeaders(r.Fetches); len(hdr) > 0 {
		fmt.Println("\nRate-limit/cache-related headers (first successful response):")
		keys := make([]string, 0, len(hdr))
		for k := range hdr {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("  %s: %s\n", k, hdr[k])
		}
	}
}

func identicalGroups(results []fetchResult) [][]string {
	by := map[string][]string{}
	for _, f := range results {
		if f.AuctionsSHA256 != "" && f.Listings > 0 {
			by[f.AuctionsSHA256] = append(by[f.AuctionsSHA256], fmt.Sprintf("%s/%s", f.house, f.Kind))
		}
	}
	var out [][]string
	for _, g := range by {
		if len(g) > 1 {
			sort.Strings(g)
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

func firstHeaders(results []fetchResult) map[string]string {
	for _, f := range results {
		if f.Status == 200 && len(f.Headers) > 0 {
			return f.Headers
		}
	}
	return nil
}

// interestingHeaders keeps headers that tell us about rate limits, caching
// and the CDN. Response headers carry no credentials.
func interestingHeaders(h map[string][]string) map[string]string {
	out := map[string]string{}
	for k, v := range h {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "rate") || strings.Contains(lk, "limit") || strings.HasPrefix(lk, "x-") ||
			lk == "cache-control" || lk == "age" || lk == "etag" || lk == "expires" || lk == "retry-after" {
			out[k] = strings.Join(v, ", ")
		}
	}
	return out
}

func writeGzip(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(f)
	if _, err := zw.Write(body); err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// jsonString renders a value for table cells.
func jsonString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	}
	b, _ := json.Marshal(v)
	return string(b)
}
