package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

type watchEvent struct {
	At time.Time `json:"at"`
	house
	Kind         auction.Kind `json:"kind"`
	Status       int          `json:"status"`
	Error        string       `json:"error,omitempty"`
	LastModified *time.Time   `json:"last_modified,omitempty"`
	// Changed is true when the data differs from the previous poll (by
	// Last-Modified, or by content hash if there's no Last-Modified).
	Changed bool `json:"changed"`
	// SincePrevChangeSec is the Last-Modified gap to the previous change: the
	// update cadence we're trying to learn.
	SincePrevChangeSec float64 `json:"since_prev_change_sec,omitempty"`
	Listings           int     `json:"listings,omitempty"`
	WireBytes          int     `json:"wire_bytes,omitempty"`
}

type watchState struct {
	seen         bool // a baseline 200 has been recorded
	lastModified time.Time
	lastHash     string
	deltas       []time.Duration
	changes      int
	notModified  int // 304s: conditional requests work
	unchanged200 int // full 200 with no change: If-Modified-Since was ignored
	stale        int // 200 with an older Last-Modified than already seen (e.g. a stale CDN copy)
	errors       int
}

func runWatch(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	var cf common
	cf.register(fs)
	interval := fs.Duration("interval", 5*time.Minute, "time between polls of each house")
	duration := fs.Duration("duration", 24*time.Hour, "how long to watch (Ctrl-C stops early and still prints the summary)")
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
	_, houses, err := discoverHouses(ctx, c, only)
	if err != nil {
		return err
	}

	type target struct {
		h    house
		kind auction.Kind
	}
	var targets []target
	for _, h := range houses {
		for _, k := range kinds {
			targets = append(targets, target{h, k})
		}
	}
	states := make([]watchState, len(targets))

	path := filepath.Join(cf.outDir, "watch-"+time.Now().UTC().Format("20060102T150405Z")+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	var mu sync.Mutex

	fmt.Fprintf(os.Stderr, "watching %d endpoints every %v for %v; events -> %s\n", len(targets), *interval, *duration, path)
	deadline := time.Now().Add(*duration)
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

poll:
	for round := 1; ; round++ {
		changed := 0
		forEach(len(targets), *parallel, func(i int) {
			t, st := targets[i], &states[i]
			ev := pollOnce(ctx, c, t.h, t.kind, st)
			mu.Lock()
			defer mu.Unlock()
			if ev.Changed {
				changed++
				lm := "none"
				if ev.LastModified != nil {
					lm = ev.LastModified.UTC().Format("15:04:05")
				}
				fmt.Printf("%s  %s/%s changed: last-modified %s (+%s), %d listings\n",
					ev.At.Format("15:04:05"), t.h, t.kind, lm,
					time.Duration(ev.SincePrevChangeSec)*time.Second, ev.Listings)
			}
			if err := enc.Encode(ev); err != nil {
				fmt.Fprintln(os.Stderr, "warning: writing event:", err)
			}
		})
		fmt.Fprintf(os.Stderr, "%s  round %d: %d/%d changed\n", time.Now().Format("15:04:05"), round, changed, len(targets))
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			break poll
		case <-ticker.C:
		}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "\nENDPOINT\tCHANGES\tMEDIAN GAP\tMIN GAP\tMAX GAP\t304s\t200 UNCHANGED\tSTALE\tERRORS")
	for i, t := range targets {
		st := states[i]
		med, lo, hi := "-", "-", "-"
		if len(st.deltas) > 0 {
			d := slices.Clone(st.deltas)
			slices.Sort(d)
			med, lo, hi = d[len(d)/2].String(), d[0].String(), d[len(d)-1].String()
		}
		fmt.Fprintf(w, "%s/%s\t%d\t%s\t%s\t%s\t%d\t%d\t%d\t%d\n", t.h, t.kind, st.changes, med, lo, hi, st.notModified, st.unchanged200, st.stale, st.errors)
	}
	_ = w.Flush()
	fmt.Printf("\nEvents: %s\n", path)
	return nil
}

func pollOnce(ctx context.Context, c *blizzard.Client, h house, kind auction.Kind, st *watchState) watchEvent {
	ev := watchEvent{At: time.Now().UTC(), house: h, Kind: kind}
	res, err := c.Get(ctx, auctionsPath(h, kind), c.DynamicNamespace(), st.lastModified)
	if err != nil {
		st.errors++
		ev.Error = err.Error()
		return ev
	}
	ev.Status, ev.WireBytes = res.Status, res.WireBytes
	if !res.LastModified.IsZero() {
		lm := res.LastModified
		ev.LastModified = &lm
	}
	switch {
	case res.Status == 304:
		st.notModified++
		return ev
	case !res.OK():
		st.errors++
		ev.Error = res.Snippet()
		return ev
	}

	doc, err := blizzard.ParseAuctions(res.Body)
	if err != nil {
		st.errors++
		ev.Error = err.Error()
		return ev
	}
	ev.Listings = len(doc.Auctions)

	switch {
	case !st.seen:
		// Baseline; nothing to compare against yet.
	case !res.LastModified.IsZero() && res.LastModified.Before(st.lastModified):
		// Older than what we've already seen: ignore it entirely so it can't
		// rewind the baseline and fake a change on the next fresh response.
		st.stale++
		return ev
	case res.LastModified.After(st.lastModified):
		ev.Changed = true
		if !st.lastModified.IsZero() {
			gap := res.LastModified.Sub(st.lastModified)
			ev.SincePrevChangeSec = gap.Seconds()
			st.deltas = append(st.deltas, gap)
		}
	case res.LastModified.IsZero() && doc.AuctionsSHA256 != st.lastHash:
		ev.Changed = true
	default:
		st.unchanged200++
	}
	if ev.Changed {
		st.changes++
	}
	st.seen = true
	if res.LastModified.After(st.lastModified) {
		st.lastModified = res.LastModified
	}
	st.lastHash = doc.AuctionsSHA256
	return ev
}
