package ingest

import (
	"reflect"
	"testing"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
)

func TestKeepLast(t *testing.T) {
	tests := []struct {
		name     string
		in, want []auction.Listing
	}{
		{"none", nil, []auction.Listing{}},
		{"no duplicates", []auction.Listing{listing(2, 5), listing(1, 5)}, []auction.Listing{listing(2, 5), listing(1, 5)}},
		{"last wins, order kept", []auction.Listing{listing(1, 5), listing(2, 5), listing(1, 4)}, []auction.Listing{listing(1, 4), listing(2, 5)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := KeepLast(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
