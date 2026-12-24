package scraper

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

var path114 = blizzard.AuctionsPath(2, 114, auction.KindRegular)

func TestPollStoresNewSnapshot(t *testing.T) {
	api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(docTwo, t0)}}}
	st := newFakeStore()
	s := newTestScraper(t, api, st, t0.Add(2*time.Minute))

	r, err := s.poll(context.Background(), regular114, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.changed || !r.lastModified.Equal(t0) || r.rows != 2 || r.inserted != 2 || r.status != auction.StatusOK || r.snapshotID != 1 {
		t.Errorf("result = %+v", r)
	}
	w := st.snapshots[0]
	if w.ViaRuleset != 2 || !w.FetchedAt.Equal(t0.Add(2*time.Minute)) || len(w.SHA256) != 32 {
		t.Errorf("snapshot = %+v", w)
	}
	if _, err := os.Stat(s.cfg.Payloads.Path("us", 114, auction.KindRegular, w.FetchedAt)); err != nil {
		t.Errorf("payload file: %v", err)
	}
}

func TestPollDiffsAgainstStoredListings(t *testing.T) {
	api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(docTwo, t0), ok(docOne, t0.Add(time.Hour))}}}
	st := newFakeStore()
	s := newTestScraper(t, api, st, t0)
	ctx := context.Background()
	if _, err := s.poll(ctx, regular114, time.Time{}); err != nil {
		t.Fatal(err)
	}
	r, err := s.poll(ctx, regular114, t0)
	if err != nil {
		t.Fatal(err)
	}
	// Listing 1 changed (close + insert), listing 2 vanished (close).
	if r.inserted != 1 || r.closed != 2 {
		t.Errorf("inserted %d closed %d, want 1 and 2", r.inserted, r.closed)
	}
}

func TestPollKeepsLastDuplicate(t *testing.T) {
	doc := `{"auctions":[
		{"id":1,"item":{"id":2},"bid":4043,"quantity":1,"time_left":"LONG"},
		{"id":1,"item":{"id":2},"bid":5043,"quantity":1,"time_left":"LONG"}]}`
	api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(doc, t0)}}}
	st := newFakeStore()
	s := newTestScraper(t, api, st, t0)
	r, err := s.poll(context.Background(), regular114, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if r.rows != 1 || r.duplicates != 1 || r.inserted != 1 {
		t.Errorf("result = %+v", r)
	}
	if bid := st.snapshots[0].Changes.Insert[0].Bid; *bid != 5043 {
		t.Errorf("stored bid %d, want the later 5043", *bid)
	}
}

func TestPollNotModified(t *testing.T) {
	for name, res := range map[string]*blizzard.Response{
		"304":             notModified(),
		"200, same stamp": ok(docTwo, t0),
		"200, older copy": ok(docTwo, t0.Add(-time.Hour)),
	} {
		t.Run(name, func(t *testing.T) {
			api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {res}}}
			st := newFakeStore()
			s := newTestScraper(t, api, st, t0)
			r, err := s.poll(context.Background(), regular114, t0)
			if err != nil || r.changed || !r.lastModified.Equal(t0) {
				t.Errorf("got %+v, %v; want unchanged, last modified kept", r, err)
			}
			if st.snapshotCount() != 0 {
				t.Error("stored a snapshot")
			}
			if !api.gets[0].Equal(t0) {
				t.Errorf("If-Modified-Since = %v, want %v", api.gets[0], t0)
			}
		})
	}
}

func TestPollEmptyHouse(t *testing.T) {
	api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(docEmpty, t0)}}}
	s := newTestScraper(t, api, newFakeStore(), t0)
	r, err := s.poll(context.Background(), regular114, time.Time{})
	if err != nil || r.status != auction.StatusEmpty || r.rows != 0 {
		t.Errorf("got %+v, %v", r, err)
	}
}

func TestPollErrors(t *testing.T) {
	tests := map[string]struct {
		api  *fakeAPI
		save error
	}{
		"server error":  {api: &fakeAPI{responses: map[string][]*blizzard.Response{path114: {{Status: http.StatusServiceUnavailable}}}}},
		"network error": {api: &fakeAPI{err: errors.New("connection reset")}},
		"bad document":  {api: &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(`{"auctions":[{`, t0)}}}},
		"bad listing":   {api: &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(`{"auctions":[{"id":1,"item":{"id":2},"quantity":1,"time_left":"SOON"}]}`, t0)}}}},
		"store fails":   {api: &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(docTwo, t0)}}}, save: errors.New("db down")},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			st := newFakeStore()
			st.saveErr = tt.save
			s := newTestScraper(t, tt.api, st, t0)
			if _, err := s.poll(context.Background(), regular114, time.Time{}); err == nil {
				t.Error("want error")
			}
			if st.snapshotCount() != 0 {
				t.Error("stored a snapshot")
			}
		})
	}
}

func TestPollKeepsPayloadOfBadDocument(t *testing.T) {
	api := &fakeAPI{responses: map[string][]*blizzard.Response{path114: {ok(`{"auctions":[{`, t0)}}}
	s := newTestScraper(t, api, newFakeStore(), t0)
	_, _ = s.poll(context.Background(), regular114, time.Time{})
	if _, err := os.Stat(s.cfg.Payloads.Path("us", 114, auction.KindRegular, t0)); err != nil {
		t.Errorf("payload of an unparseable document not kept: %v", err)
	}
}

func TestIsNewer(t *testing.T) {
	tests := []struct {
		got, have time.Time
		want      bool
	}{
		{t0.Add(time.Hour), t0, true},
		{t0, t0, false},
		{t0.Add(-time.Hour), t0, false},
		{time.Time{}, t0, true}, // no stamp: can't tell, so take it
		{t0, time.Time{}, true}, // first fetch
	}
	for _, tt := range tests {
		if got := isNewer(tt.got, tt.have); got != tt.want {
			t.Errorf("isNewer(%v, %v) = %v", tt.got, tt.have, got)
		}
	}
}

func TestDecodeListings(t *testing.T) {
	found, ls, err := decodeListings([]byte(docTwo))
	if err != nil || !found || len(ls) != 2 || ls[1].TimeLeft != 1 {
		t.Errorf("got %v %+v %v", found, ls, err)
	}
	if found, ls, err := decodeListings([]byte(docEmpty)); err != nil || found || len(ls) != 0 {
		t.Errorf("empty: got %v %+v %v", found, ls, err)
	}
}

func TestLastingDropBecomesNormal(t *testing.T) {
	const ok, suspect = auction.StatusOK, auction.StatusSuspect
	tests := []struct {
		name string
		rows []int // after 7 snapshots of 200 rows
		want []string
	}{
		{"one-hour glitch", []int{10, 200, 200}, []string{suspect, ok, ok}},
		{"repeated glitch", []int{10, 200, 10, 200}, []string{suspect, ok, suspect, ok}},
		{"lasting drop", []int{80, 80, 80, 80, 80, 80}, []string{suspect, suspect, suspect, suspect, ok, ok}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := newFakeStore()
			s := &Scraper{store: fs}
			tg := target{key: 1, kind: auction.KindRegular}
			rows := append(slices.Repeat([]int{200}, 7), tt.rows...)
			var got []string
			for _, n := range rows {
				w, err := s.snapshotWrite(t.Context(), tg, time.Time{}, &blizzard.Response{}, true, listingsN(n))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := fs.SaveSnapshot(t.Context(), w); err != nil {
					t.Fatal(err)
				}
				got = append(got, w.Status)
			}
			if got = got[7:]; !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// listingsN returns n distinct listings.
func listingsN(n int) []auction.Listing {
	out := make([]auction.Listing, n)
	for i := range out {
		out[i].ID = int64(i + 1)
	}
	return out
}
