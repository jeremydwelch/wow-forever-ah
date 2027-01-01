package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// fakeForever serves a tiny Forever-shaped API: rulesets 1 and 2, where house
// 116 appears under both (the launch-day quirk).
func fakeForever(t *testing.T) *blizzard.Client {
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
			http.NotFound(w, r)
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
	c := fakeForever(t)
	houses, err := discoverHouses(context.Background(), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range houses {
		got = append(got, h.String()+" "+h.HouseName)
	}
	want := "r1/h116 Blackwater Auction House|r2/h113 Horde Auction House|r2/h116 Blackwater Auction House"
	if strings.Join(got, "|") != want {
		t.Errorf("houses = %v, want %s", got, want)
	}

	houses, err = discoverHouses(context.Background(), c, []int64{2})
	if err != nil || len(houses) != 2 {
		t.Errorf("filtered to ruleset 2: %v, %v", houses, err)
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
