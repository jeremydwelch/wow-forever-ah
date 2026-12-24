package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
)

// maxStep is the longest time between two files that still counts as
// consecutive hours. Across a longer one, nobody knows when a listing appeared
// or vanished.
const maxStep = 90 * time.Minute

// bandNames are the time_left bands by stored code; 0 is unused.
var bandNames = [5]string{1: "SHORT", 2: "MEDIUM", 3: "LONG", 4: "VERY_LONG"}

// runLifetimes measures how long listings last, and when their time_left band
// drops, from one house's saved payload files. It never calls the API.
func runLifetimes(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("lifetimes", flag.ExitOnError)
	dir := fs.String("dir", "", "directory with one house's regular or commodities payload files (*.json.gz)")
	_ = fs.Parse(args)
	if *dir == "" {
		return errors.New("lifetimes: -dir is required")
	}
	lt, err := measureDir(ctx, *dir)
	if err != nil {
		return err
	}
	return lt.report(os.Stdout)
}

// measureDir reads every payload file in dir, oldest first.
func measureDir(ctx context.Context, dir string) (*lifetimes, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json.gz")) // sorted, and the names sort by time
	if err != nil {
		return nil, err
	}
	if len(paths) < 2 {
		return nil, fmt.Errorf("%s: found %d payload files, need at least 2", dir, len(paths))
	}
	lt := newLifetimes()
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "\r%d/%d files", i+1, len(paths))
		at, bands, err := readPayload(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		lt.add(at, bands)
	}
	fmt.Fprintln(os.Stderr)
	return lt, nil
}

// readPayload returns when a payload was fetched, from its file name, and each
// listing's time_left band by listing ID.
func readPayload(path string) (time.Time, map[int64]int16, error) {
	at, err := time.Parse("20060102T150405Z", strings.TrimSuffix(filepath.Base(path), ".json.gz"))
	if err != nil {
		return time.Time{}, nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return time.Time{}, nil, err
	}
	bands := map[int64]int16{}
	_, err = blizzard.DecodeAuctions(zr, func(a blizzard.Auction) error {
		band, err := ingest.TimeLeftCode(a.TimeLeft)
		bands[a.ID] = band
		return err
	})
	return at, bands, err
}

// tracked is a listing whose first hour was seen.
type tracked struct {
	first     time.Time
	firstBand int16
}

// ageRow counts new listings at one age, in hours since first seen.
type ageRow struct {
	inBand [5]int // still listed, by current band
	gone   int    // listed an hour earlier, gone now
}

// lifetimes follows listings from the snapshot they first appear in.
type lifetimes struct {
	files, skipped, gaps int
	returned             int // IDs that came back after vanishing
	prevAt               time.Time
	prev                 map[int64]int16
	seen                 map[int64]bool // every ID so far
	live                 map[int64]tracked
	byAge                [5]map[int]*ageRow // by first band, then age
}

func newLifetimes() *lifetimes {
	lt := &lifetimes{seen: map[int64]bool{}, live: map[int64]tracked{}}
	for i := range lt.byAge {
		lt.byAge[i] = map[int]*ageRow{}
	}
	return lt
}

func (lt *lifetimes) row(t tracked, at time.Time) *ageRow {
	age := int(math.Round(at.Sub(t.first).Hours()))
	rows := lt.byAge[t.firstBand]
	if rows[age] == nil {
		rows[age] = &ageRow{}
	}
	return rows[age]
}

// add takes the next snapshot. One with under half the previous listings is
// likely a glitch, so it's skipped as if that hour were missing.
func (lt *lifetimes) add(at time.Time, bands map[int64]int16) {
	if len(bands)*2 < len(lt.prev) {
		lt.skipped++
		return
	}
	consecutive := lt.files > 0 && at.Sub(lt.prevAt) <= maxStep
	if lt.files > 0 && !consecutive {
		lt.gaps++
	}
	lt.dropVanished(at, bands, consecutive)
	lt.addListed(at, bands, consecutive)
	lt.files++
	lt.prevAt, lt.prev = at, bands
}

// dropVanished stops following listings that are gone. After a gap their age is
// unknown, so they aren't counted.
func (lt *lifetimes) dropVanished(at time.Time, bands map[int64]int16, consecutive bool) {
	for id, t := range lt.live {
		if _, ok := bands[id]; ok {
			continue
		}
		if consecutive {
			lt.row(t, at).gone++
		}
		delete(lt.live, id)
	}
}

// addListed counts every followed listing at its current age, and starts
// following new ones. After a gap a new listing's age is unknown.
func (lt *lifetimes) addListed(at time.Time, bands map[int64]int16, consecutive bool) {
	for id, band := range bands {
		if _, listed := lt.prev[id]; !listed && lt.seen[id] {
			lt.returned++
		}
		if consecutive && !lt.seen[id] {
			lt.live[id] = tracked{first: at, firstBand: band}
		}
		lt.seen[id] = true
		if t, ok := lt.live[id]; ok {
			lt.row(t, at).inBand[band]++
		}
	}
}

// report prints one table per first band. Expiry shows as a jump in "gone %";
// a band's limit shows as the age where listings move to the next band.
func (lt *lifetimes) report(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(tw, "%d snapshots used, %d skipped (sudden drop), %d gaps, %d listings came back after vanishing\n",
		lt.files, lt.skipped, lt.gaps, lt.returned)
	for band := 4; band >= 1; band-- {
		lt.reportBand(tw, band)
	}
	return tw.Flush()
}

func (lt *lifetimes) reportBand(w io.Writer, band int) {
	rows := lt.byAge[band]
	started := 0
	if rows[0] != nil {
		started = rows[0].inBand[band]
	}
	fmt.Fprintf(w, "\nFirst seen %s: %d new listings\n", bandNames[band], started)
	if started == 0 {
		return
	}
	last := 0
	for age := range rows {
		last = max(last, age)
	}
	fmt.Fprintln(w, "hours\tVERY_LONG\tLONG\tMEDIUM\tSHORT\tgone\tgone %\t")
	for age := 0; age <= last; age++ {
		r := rows[age]
		if r == nil {
			continue
		}
		listed := r.inBand[1] + r.inBand[2] + r.inBand[3] + r.inBand[4]
		fmt.Fprintf(w, "%d\t%d\t%d\t%d\t%d\t%d\t%.1f\t\n", age, r.inBand[4], r.inBand[3], r.inBand[2], r.inBand[1],
			r.gone, 100*float64(r.gone)/float64(listed+r.gone))
	}
}
