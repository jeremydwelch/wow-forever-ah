package main

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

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
