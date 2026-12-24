package main

import (
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var hour0 = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

// simulate feeds hourly snapshots 0..hours of listings that expire after
// duration hours, posted half an hour before snapshot 1, with the assumed bands.
func simulate(duration float64, hours int, skip func(h int) bool) *lifetimes {
	lt := newLifetimes()
	for h := range hours + 1 {
		if skip != nil && skip(h) {
			continue
		}
		bands := map[int64]int16{99: 4} // always listed, age unknown
		if left := duration - (float64(h) - 0.5); h >= 1 && left > 0 {
			bands[1] = bandFor(left)
		}
		lt.add(hour0.Add(time.Duration(h)*time.Hour), bands)
	}
	return lt
}

func bandFor(left float64) int16 {
	switch {
	case left < 0.5:
		return 1
	case left < 2:
		return 2
	case left < 12:
		return 3
	}
	return 4
}

func TestLifetimesFindsExpiryAndBands(t *testing.T) {
	tests := []struct {
		duration  float64
		firstBand int
		mediumAge int // first age with under 2 h left
	}{{12, 3, 10}, {24, 4, 22}, {48, 4, 46}}
	for _, tt := range tests {
		rows := simulate(tt.duration, 50, nil).byAge[tt.firstBand]
		if r := rows[int(tt.duration)]; r == nil || r.gone != 1 {
			t.Errorf("%v h: not gone at age %v: %+v", tt.duration, tt.duration, r)
		}
		if r := rows[tt.mediumAge-1]; r == nil || r.inBand[3] != 1 {
			t.Errorf("%v h: not LONG at age %d: %+v", tt.duration, tt.mediumAge-1, r)
		}
		if r := rows[tt.mediumAge]; r == nil || r.inBand[2] != 1 {
			t.Errorf("%v h: not MEDIUM at age %d: %+v", tt.duration, tt.mediumAge, r)
		}
	}
}

func TestLifetimesIgnoresUnknownAges(t *testing.T) {
	first := simulate(12, 50, func(h int) bool { return h == 0 })
	if n := len(first.byAge[3]) + len(first.byAge[4]); n != 0 {
		t.Errorf("listings in the first file were followed: %d rows", n)
	}
	gapAtStart := simulate(12, 50, func(h int) bool { return h == 1 })
	if len(gapAtStart.byAge[3]) != 0 || gapAtStart.gaps != 1 {
		t.Errorf("a listing that appeared across a gap was followed (gaps %d)", gapAtStart.gaps)
	}
	gapAtEnd := simulate(12, 50, func(h int) bool { return h == 13 })
	for age, r := range gapAtEnd.byAge[3] {
		if r.gone != 0 {
			t.Errorf("vanished across a gap, but counted as gone at age %d", age)
		}
	}
}

func TestLifetimesSkipsGlitchesAndCountsReturns(t *testing.T) {
	at := func(h int) time.Time { return hour0.Add(time.Duration(h) * time.Hour) }
	lt := newLifetimes()
	full := map[int64]int16{1: 4, 2: 4, 3: 4}
	lt.add(at(0), full)
	lt.add(at(1), map[int64]int16{1: 4}) // under half: skipped
	lt.add(at(2), map[int64]int16{1: 4, 2: 4})
	lt.add(at(3), full) // 3 returns
	if lt.skipped != 1 || lt.gaps != 1 || lt.returned != 1 || len(lt.live) != 0 {
		t.Errorf("skipped %d, gaps %d, returned %d, live %d; want 1, 1, 1, 0", lt.skipped, lt.gaps, lt.returned, len(lt.live))
	}
}

func TestMeasureDir(t *testing.T) {
	dir := t.TempDir()
	write := func(name, auctions string) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		zw := gzip.NewWriter(f)
		if _, err := fmt.Fprintf(zw, `{"auctions":[%s]}`, auctions); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	const a, b = `{"id":1,"item":{"id":5},"quantity":1,"time_left":"LONG"}`, `{"id":2,"item":{"id":5},"quantity":1,"time_left":"LONG"}`
	write("20261220T000003Z.json.gz", a)
	if _, err := measureDir(t.Context(), dir); err == nil {
		t.Error("one file: want error")
	}
	write("20261220T010004Z.json.gz", a+","+b)
	write("20261220T020002Z.json.gz", a)
	lt, err := measureDir(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := lt.report(&out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 snapshots used", "First seen LONG: 1 new listings", "100.0"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}
}
