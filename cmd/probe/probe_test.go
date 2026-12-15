package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// fakeForever serves a tiny Forever-shaped API: rulesets 1 and 2, where house
// 116 appears under both (the launch-day quirk).
func fakeForever(t *testing.T, lastModified *time.Time) *blizzard.Client {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		href := func(p string) string { return srv.URL + p + "?namespace=dynamic-forever-us" }
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":86399}`))
		case "/data/wow/ruleset/index":
			_, _ = w.Write([]byte(`{"rulesets":[
				{"key":{"href":"` + href("/data/wow/ruleset/1") + `"},"id":1,"name":"PvP"},
				{"key":{"href":"` + href("/data/wow/ruleset/2") + `"},"id":2,"name":"Normal"}]}`))
		case "/data/wow/ruleset/1/auctions/index":
			_, _ = w.Write([]byte(`{"auctions":[{"key":{"href":"` + href("/data/wow/ruleset/1/auctions/116") + `"},"name":"Blackwater Auction House"}]}`))
		case "/data/wow/ruleset/2/auctions/index":
			_, _ = w.Write([]byte(`{"auctions":[
				{"key":{"href":"` + href("/data/wow/ruleset/2/auctions/113") + `"},"id":113,"name":"Horde Auction House"},
				{"key":{"href":"` + href("/data/wow/ruleset/2/auctions/116") + `"},"id":116,"name":"Blackwater Auction House"}]}`))
		default:
			if lastModified != nil {
				if ims, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !lastModified.After(ims) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				w.Header().Set("Last-Modified", lastModified.UTC().Format(http.TimeFormat))
			}
			_, _ = w.Write([]byte(`{"auctions":[{"id":1,"item":{"id":2589},"quantity":5,"buyout":500,"time_left":"LONG"}]}`))
		}
	}))
	t.Cleanup(srv.Close)
	c, err := blizzard.New("us", "id", "secret", blizzard.WithAPIBase(srv.URL), blizzard.WithTokenURL(srv.URL+"/token"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDiscoverHouses(t *testing.T) {
	c := fakeForever(t, nil)
	rulesets, houses, err := discoverHouses(context.Background(), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rulesets) != 2 {
		t.Errorf("rulesets = %+v", rulesets)
	}
	var got []string
	for _, h := range houses {
		got = append(got, h.String()+" "+h.HouseName)
	}
	want := "r1/h116 Blackwater Auction House|r2/h113 Horde Auction House|r2/h116 Blackwater Auction House"
	if strings.Join(got, "|") != want {
		t.Errorf("houses = %v, want %s", got, want)
	}

	_, houses, err = discoverHouses(context.Background(), c, []int64{2})
	if err != nil || len(houses) != 2 {
		t.Errorf("filtered to ruleset 2: %v, %v", houses, err)
	}
}

func TestPollOnceTracksChanges(t *testing.T) {
	lm := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	c := fakeForever(t, &lm)
	h := house{RulesetID: 2, HouseID: 113}
	var st watchState
	ctx := context.Background()

	if ev := pollOnce(ctx, c, h, "regular", &st); ev.Changed || ev.Listings != 1 {
		t.Errorf("baseline poll: %+v", ev)
	}
	if ev := pollOnce(ctx, c, h, "regular", &st); ev.Status != http.StatusNotModified || ev.Changed {
		t.Errorf("unchanged poll should be 304: %+v", ev)
	}
	lm = lm.Add(time.Hour)
	ev := pollOnce(ctx, c, h, "regular", &st)
	if !ev.Changed || ev.SincePrevChangeSec != 3600 {
		t.Errorf("changed poll: %+v", ev)
	}
	if st.changes != 1 || st.notModified != 1 || len(st.deltas) != 1 {
		t.Errorf("state: %+v", st)
	}
}

func TestPollOnceWithoutLastModifiedUsesHash(t *testing.T) {
	c := fakeForever(t, nil)
	var st watchState
	h := house{RulesetID: 2, HouseID: 113}
	pollOnce(context.Background(), c, h, "regular", &st)
	if ev := pollOnce(context.Background(), c, h, "regular", &st); ev.Changed {
		t.Errorf("same content reported as changed: %+v", ev)
	}
	if st.unchanged200 != 1 {
		t.Errorf("unchanged200 = %d, want 1", st.unchanged200)
	}
}

func TestIdenticalGroups(t *testing.T) {
	r := func(rs, h int64, sha string) fetchResult {
		return fetchResult{house: house{RulesetID: rs, HouseID: h}, Kind: "regular", AuctionsSHA256: sha, Listings: 1}
	}
	got := identicalGroups([]fetchResult{r(1, 116, "a"), r(2, 116, "a"), r(2, 113, "b")})
	if len(got) != 1 || strings.Join(got[0], ",") != "r1/h116/regular,r2/h116/regular" {
		t.Errorf("groups = %v", got)
	}
}

func TestParseIDs(t *testing.T) {
	ids, err := parseIDs(" 1, 2,,15 ")
	if err != nil || len(ids) != 3 || ids[2] != 15 {
		t.Errorf("parseIDs = %v, %v", ids, err)
	}
	if _, err := parseIDs("1,x"); err == nil {
		t.Error("expected error")
	}
}

func TestLocalized(t *testing.T) {
	cases := map[string]string{
		`"Coarse Thread"`: "Coarse Thread",
		`{"de_DE":"Grober Faden","en_US":"Coarse Thread"}`: "Coarse Thread",
		`{"de_DE":"Grober Faden"}`:                         "Grober Faden",
		`null`:                                             "",
	}
	for in, want := range cases {
		if got := localized(json.RawMessage(in)); got != want {
			t.Errorf("localized(%s) = %q, want %q", in, got, want)
		}
	}
}
