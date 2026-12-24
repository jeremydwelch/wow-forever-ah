package ingest

import "github.com/jeremydwelch/wow-forever-ah/internal/auction"

// KeepLast returns one listing per ID, using the last one given. Blizzard
// sometimes sends a listing twice, and when the bids differ the later one is
// higher, so newer. Each listing stays where its ID first appeared.
func KeepLast(ls []auction.Listing) []auction.Listing {
	at := make(map[int64]int, len(ls))
	out := make([]auction.Listing, 0, len(ls))
	for _, l := range ls {
		if i, ok := at[l.ID]; ok {
			out[i] = l
			continue
		}
		at[l.ID] = len(out)
		out = append(out, l)
	}
	return out
}
