package auction

import "testing"

func ptr(v int64) *int64 { return &v }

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
