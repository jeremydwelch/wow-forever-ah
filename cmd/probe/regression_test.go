package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

// fakeClient serves a token endpoint and hands every other request to data.
// The returned base URL is the server's, for building hrefs.
func fakeClient(t *testing.T, data http.HandlerFunc) (*blizzard.Client, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":86399}`))
			return
		}
		data(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := blizzard.New("us", "id", "secret", blizzard.WithAPIBase(srv.URL), blizzard.WithTokenURL(srv.URL+"/token"))
	if err != nil {
		t.Fatal(err)
	}
	return c, srv.URL
}

const oneListing = `{"auctions":[{"id":1,"item":{"id":2589},"quantity":5,"buyout":500,"time_left":"LONG"}]}`

func TestPollOnceIgnoresStaleLastModified(t *testing.T) {
	t1 := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	var lm atomic.Value
	// The server ignores If-Modified-Since, like a CDN edge might.
	c, _ := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Last-Modified", lm.Load().(time.Time).Format(http.TimeFormat))
		_, _ = w.Write([]byte(oneListing))
	})
	var st watchState
	h := house{RulesetID: 2, HouseID: 113}
	poll := func(at time.Time) watchEvent {
		lm.Store(at)
		return pollOnce(context.Background(), c, h, auction.KindRegular, &st)
	}

	poll(t1)                                        // baseline
	if ev := poll(t1.Add(-time.Hour)); ev.Changed { // stale copy
		t.Errorf("stale response counted as a change: %+v", ev)
	}
	if !st.lastModified.Equal(t1) {
		t.Errorf("stale response rewound lastModified to %v", st.lastModified)
	}
	ev := poll(t1.Add(time.Hour))
	if !ev.Changed || ev.SincePrevChangeSec != 3600 {
		t.Errorf("fresh response: changed=%v gap=%vs, want a 3600s gap", ev.Changed, ev.SincePrevChangeSec)
	}
	if st.stale != 1 || st.changes != 1 {
		t.Errorf("stale=%d changes=%d, want 1 and 1", st.stale, st.changes)
	}
}

func TestPollOnceEmptyHouseThenListings(t *testing.T) {
	var body atomic.Value
	body.Store(`{"_links":{}}`) // empty house: no auctions key, no Last-Modified
	c, _ := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body.Load().(string)))
	})
	var st watchState
	h := house{RulesetID: 2, HouseID: 115}
	ctx := context.Background()

	pollOnce(ctx, c, h, auction.KindRegular, &st) // baseline
	if ev := pollOnce(ctx, c, h, auction.KindRegular, &st); ev.Changed {
		t.Errorf("still-empty house reported as changed: %+v", ev)
	}
	if st.unchanged200 != 1 {
		t.Errorf("unchanged200 = %d, want 1", st.unchanged200)
	}
	body.Store(oneListing)
	if ev := pollOnce(ctx, c, h, auction.KindRegular, &st); !ev.Changed || ev.Listings != 1 {
		t.Errorf("listings appearing not reported as a change: %+v", ev)
	}
}

func TestForEachLimitBelowOne(t *testing.T) {
	for _, limit := range []int{0, -3} {
		done := make(chan int32)
		go func() {
			var n atomic.Int32
			forEach(3, limit, func(int) { n.Add(1) })
			done <- n.Load()
		}()
		select {
		case n := <-done:
			if n != 3 {
				t.Errorf("limit %d: ran %d of 3", limit, n)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("limit %d: forEach hung", limit)
		}
	}
}

func TestSortByUnitPriceAndLabels(t *testing.T) {
	p := func(v int64) *int64 { return &v }
	listings := []blizzard.Auction{
		{ID: 1, Quantity: 1, Bid: p(50)},         // bid only
		{ID: 2, Quantity: 2, Buyout: p(1000)},    // 500 each
		{ID: 3, Quantity: 10, UnitPrice: p(120)}, // 120 each
		{ID: 4, Quantity: 1},                     // nothing at all
	}
	sortByUnitPrice(listings)
	var order []int64
	for _, a := range listings {
		order = append(order, a.ID)
	}
	if got := fmt.Sprint(order); got != "[3 2 1 4]" {
		t.Errorf("order = %s, want [3 2 1 4] (priced cheapest first, bid-only last)", got)
	}
	if got := priceLabel(listings[0]); got != "1s 20c" {
		t.Errorf("label = %q", got)
	}
	if got := priceLabel(listings[2]); got != "bid only (50c)" {
		t.Errorf("bid label = %q", got)
	}
	if got := priceLabel(listings[3]); got != "bid only" {
		t.Errorf("no-price label = %q", got)
	}
}

func TestCheckProfessionsTriesNextProfession(t *testing.T) {
	var base string
	c, base := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		href := func(p string) string { return base + p + "?namespace=static-forever-us" }
		switch r.URL.Path {
		case "/data/wow/profession/index":
			_, _ = w.Write([]byte(`{"professions":[
				{"key":{"href":"` + href("/data/wow/profession/1") + `"},"id":1,"name":"Empty"},
				{"key":{"href":"` + href("/data/wow/profession/2") + `"},"id":2,"name":"Tailoring"}]}`))
		case "/data/wow/profession/1":
			_, _ = w.Write([]byte(`{"skill_tiers":[{"key":{"href":"` + href("/data/wow/profession/1/skill-tier/10") + `"},"id":10}]}`))
		case "/data/wow/profession/1/skill-tier/10":
			_, _ = w.Write([]byte(`{"categories":[]}`))
		case "/data/wow/profession/2":
			_, _ = w.Write([]byte(`{"skill_tiers":[{"key":{"href":"` + href("/data/wow/profession/2/skill-tier/20") + `"},"id":20}]}`))
		case "/data/wow/profession/2/skill-tier/20":
			_, _ = w.Write([]byte(`{"categories":[{"name":"Cloth","recipes":[{"key":{"href":"` + href("/data/wow/recipe/99") + `"},"id":99}]}]}`))
		case "/data/wow/recipe/99":
			_, _ = w.Write([]byte(`{"name":"Bolt of Linen Cloth","reagents":[{}],"crafted_item":{"name":"Bolt of Linen Cloth"}}`))
		default:
			http.NotFound(w, r)
		}
	})
	var labels []string
	record := func(ns, label string, res *blizzard.Response, summary string) { labels = append(labels, label) }
	if err := checkProfessions(context.Background(), c, "static-forever-us", record); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(labels, ","); !strings.HasSuffix(got, "recipe/99") {
		t.Errorf("checks = %s; want the walk to reach recipe/99 via the second profession", got)
	}
}
