package ingest

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
)

func ptr(v int64) *int64 { return &v }

func TestFromAuctionRegular(t *testing.T) {
	a := blizzard.Auction{
		ID: 1002, Item: blizzard.AuctionItem{ID: 15234, BonusLists: []int64{1201, 6646}},
		Quantity: 1, Buyout: ptr(1250000), Bid: ptr(1000000), TimeLeft: "SHORT",
	}
	got, err := FromAuction(a)
	if err != nil {
		t.Fatal(err)
	}
	want := Listing{ID: 1002, ItemID: 15234, BonusLists: []int32{1201, 6646}, Quantity: 1,
		Buyout: ptr(1250000), Bid: ptr(1000000), TimeLeft: 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestFromAuctionCommodityKeepsAbsentFieldsNil(t *testing.T) {
	got, err := FromAuction(blizzard.Auction{ID: 1, Item: blizzard.AuctionItem{ID: 2770}, Quantity: 200, UnitPrice: ptr(35), TimeLeft: "VERY_LONG"})
	if err != nil {
		t.Fatal(err)
	}
	if got.BonusLists != nil || got.Buyout != nil || got.Bid != nil || got.Extra != nil {
		t.Errorf("absent fields not nil: %+v", got)
	}
	if *got.UnitPrice != 35 || got.TimeLeft != 4 {
		t.Errorf("got %+v", got)
	}
}

func TestFromAuctionKeepsExtra(t *testing.T) {
	a := blizzard.Auction{ID: 1, Item: blizzard.AuctionItem{ID: 2}, Quantity: 1, TimeLeft: "LONG",
		Extra: map[string]json.RawMessage{"item": json.RawMessage(`{"id":2,"context":1}`)}}
	got, err := FromAuction(a)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Extra) != `{"item":{"id":2,"context":1}}` {
		t.Errorf("Extra = %s", got.Extra)
	}
}

func TestFromAuctionErrors(t *testing.T) {
	ok := blizzard.Auction{ID: 1, Item: blizzard.AuctionItem{ID: 2}, Quantity: 1, TimeLeft: "LONG"}
	tests := map[string]func(a *blizzard.Auction){
		"item id too big":  func(a *blizzard.Auction) { a.Item.ID = math.MaxInt32 + 1 },
		"quantity too big": func(a *blizzard.Auction) { a.Quantity = math.MaxInt32 + 1 },
		"bonus too big":    func(a *blizzard.Auction) { a.Item.BonusLists = []int64{math.MaxInt32 + 1} },
		"bad time_left":    func(a *blizzard.Auction) { a.TimeLeft = "FOREVER" },
		"bad extra":        func(a *blizzard.Auction) { a.Extra = map[string]json.RawMessage{"x": json.RawMessage(`{`)} },
	}
	for name, breakIt := range tests {
		t.Run(name, func(t *testing.T) {
			a := ok
			breakIt(&a)
			if _, err := FromAuction(a); err == nil {
				t.Error("want error")
			}
		})
	}
}

func TestTimeLeftCode(t *testing.T) {
	for s, want := range map[string]int16{"SHORT": 1, "MEDIUM": 2, "LONG": 3, "VERY_LONG": 4} {
		if got, err := TimeLeftCode(s); err != nil || got != want {
			t.Errorf("TimeLeftCode(%q) = %d, %v; want %d", s, got, err, want)
		}
	}
	for _, s := range []string{"", "long", "UNKNOWN"} {
		if _, err := TimeLeftCode(s); err == nil {
			t.Errorf("TimeLeftCode(%q): want error", s)
		}
	}
}

func TestToInt32(t *testing.T) {
	for _, v := range []int64{0, -5, math.MaxInt32, math.MinInt32} {
		if got, err := toInt32(v, "x"); err != nil || int64(got) != v {
			t.Errorf("toInt32(%d) = %d, %v", v, got, err)
		}
	}
	for _, v := range []int64{math.MaxInt32 + 1, math.MinInt32 - 1} {
		if _, err := toInt32(v, "x"); err == nil {
			t.Errorf("toInt32(%d): want error", v)
		}
	}
}

func TestToInt32sKeepsNilAndEmptyApart(t *testing.T) {
	if got, _ := toInt32s(nil, "x"); got != nil {
		t.Errorf("nil -> %v", got)
	}
	if got, _ := toInt32s([]int64{}, "x"); got == nil || len(got) != 0 {
		t.Errorf("empty -> %v", got)
	}
}

func TestExtraJSON(t *testing.T) {
	if got, err := extraJSON(nil); got != nil || err != nil {
		t.Errorf("nil -> %s, %v", got, err)
	}
	got, err := extraJSON(map[string]json.RawMessage{"b": json.RawMessage(`2`), "a": json.RawMessage(`1`)})
	if err != nil || string(got) != `{"a":1,"b":2}` {
		t.Errorf("got %s, %v; want sorted keys", got, err)
	}
}

func TestSame(t *testing.T) {
	base := Listing{ID: 1, ItemID: 2, BonusLists: []int32{3}, Quantity: 4, Buyout: ptr(5), TimeLeft: 3, Extra: []byte(`{"a":1}`)}
	if !base.Same(base) {
		t.Fatal("listing not Same as itself")
	}
	shorter := base
	shorter.TimeLeft = 2
	if !base.Same(shorter) {
		t.Error("a time_left change alone made a new version")
	}
	changes := map[string]func(l *Listing){
		"item":         func(l *Listing) { l.ItemID = 9 },
		"bonus value":  func(l *Listing) { l.BonusLists = []int32{4} },
		"bonus absent": func(l *Listing) { l.BonusLists = nil },
		"bonus empty":  func(l *Listing) { l.BonusLists = []int32{} },
		"quantity":     func(l *Listing) { l.Quantity = 1 },
		"unit price":   func(l *Listing) { l.UnitPrice = ptr(1) },
		"buyout":       func(l *Listing) { l.Buyout = ptr(6) },
		"buyout gone":  func(l *Listing) { l.Buyout = nil },
		"bid":          func(l *Listing) { l.Bid = ptr(1) },
		"extra":        func(l *Listing) { l.Extra = []byte(`{"a":2}`) },
		"extra gone":   func(l *Listing) { l.Extra = nil },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			l := base
			change(&l)
			if base.Same(l) || l.Same(base) {
				t.Error("changed listing reported Same")
			}
		})
	}
}

func TestSameJSON(t *testing.T) {
	tests := []struct {
		a, b string
		nilA bool
		want bool
	}{
		{a: `{"a":1,"b":[1,2]}`, b: `{"b": [1, 2], "a": 1}`, want: true}, // jsonb's reformatting
		{a: `{"a":1}`, b: `{"a":2}`, want: false},
		{a: `{"a":[1,2]}`, b: `{"a":[2,1]}`, want: false}, // array order matters
		{a: `{`, b: `{`, want: true},                      // identical bytes
		{a: `{`, b: `{ `, want: false},                    // invalid JSON
		{nilA: true, b: `{}`, want: false},
	}
	for _, tt := range tests {
		var a []byte
		if !tt.nilA {
			a = []byte(tt.a)
		}
		if got := sameJSON(a, []byte(tt.b)); got != tt.want {
			t.Errorf("sameJSON(%q, %q) = %v, want %v", a, tt.b, got, tt.want)
		}
	}
	if !sameJSON(nil, nil) {
		t.Error("nil, nil: want true")
	}
}

func TestSameInt64(t *testing.T) {
	tests := []struct {
		a, b *int64
		want bool
	}{
		{nil, nil, true},
		{ptr(1), ptr(1), true},
		{ptr(1), ptr(2), false},
		{ptr(0), nil, false},
		{nil, ptr(0), false},
	}
	for _, tt := range tests {
		if got := sameInt64(tt.a, tt.b); got != tt.want {
			t.Errorf("sameInt64(%v, %v) = %v", tt.a, tt.b, got)
		}
	}
}
