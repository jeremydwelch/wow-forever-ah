package ingest

import (
	"reflect"
	"testing"
)

func listing(id int64, qty int32) Listing {
	return Listing{ID: id, ItemID: 2589, Quantity: qty, Buyout: ptr(100), TimeLeft: 3}
}

func openOf(ls ...Listing) map[int64]Listing {
	m := map[int64]Listing{}
	for _, l := range ls {
		m[l.ID] = l
	}
	return m
}

func ids(ls []Listing) []int64 {
	var out []int64
	for _, l := range ls {
		out = append(out, l.ID)
	}
	return out
}

func TestDiff(t *testing.T) {
	tests := []struct {
		name       string
		open       map[int64]Listing
		current    []Listing
		wantInsert []int64
		wantClose  []int64
	}{
		{"first snapshot", nil, []Listing{listing(1, 5), listing(2, 5)}, []int64{1, 2}, nil},
		{"unchanged", openOf(listing(1, 5)), []Listing{listing(1, 5)}, nil, nil},
		{"new listing", openOf(listing(1, 5)), []Listing{listing(1, 5), listing(2, 5)}, []int64{2}, nil},
		{"vanished", openOf(listing(1, 5), listing(2, 5)), []Listing{listing(1, 5)}, nil, []int64{2}},
		{"changed: close and insert", openOf(listing(1, 5)), []Listing{listing(1, 3)}, []int64{1}, []int64{1}},
		{"house emptied", openOf(listing(3, 5), listing(1, 5)), nil, nil, []int64{1, 3}},
		{"nothing at all", nil, nil, nil, nil},
		{
			"mixed, insert keeps API order, close sorted",
			openOf(listing(9, 5), listing(4, 5), listing(7, 5)),
			[]Listing{listing(8, 1), listing(7, 2), listing(4, 5), listing(5, 1)},
			[]int64{8, 7, 5}, []int64{7, 9},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch, err := Diff(tt.open, tt.current)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(ch.Insert); !reflect.DeepEqual(got, tt.wantInsert) {
				t.Errorf("Insert = %v, want %v", got, tt.wantInsert)
			}
			if !reflect.DeepEqual(ch.Close, tt.wantClose) {
				t.Errorf("Close = %v, want %v", ch.Close, tt.wantClose)
			}
		})
	}
}

func TestDiffInsertsTheNewVersion(t *testing.T) {
	ch, err := Diff(openOf(listing(1, 5)), []Listing{listing(1, 3)})
	if err != nil {
		t.Fatal(err)
	}
	if ch.Insert[0].Quantity != 3 {
		t.Errorf("inserted quantity %d, want the new value 3", ch.Insert[0].Quantity)
	}
}

func TestDiffRejectsDuplicateIDs(t *testing.T) {
	if _, err := Diff(nil, []Listing{listing(1, 5), listing(1, 4)}); err == nil {
		t.Error("want error")
	}
}

func TestChangesEmpty(t *testing.T) {
	if !(Changes{}).Empty() {
		t.Error("zero Changes not empty")
	}
	if (Changes{Close: []int64{1}}).Empty() || (Changes{Insert: []Listing{listing(1, 1)}}).Empty() {
		t.Error("non-zero Changes reported empty")
	}
}
