package scraper

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
	"github.com/jeremydwelch/wow-forever-ah/internal/store"
)

// recentSnapshots is how many past snapshots the suspect check compares with.
// It uses their median, so a drop is suspect for 4 snapshots (about 4 hours),
// then normal.
const recentSnapshots = 7

// target is one endpoint the scraper watches: a house's regular or
// commodity listings.
type target struct {
	house auction.House
	key   int16 // raw.houses.house_key
	kind  auction.Kind
}

func (t target) String() string { return t.house.String() + "/" + t.kind.String() }

// LogValue makes slog print the target as {"house":114,"kind":"regular"};
// its fields are unexported, so without it JSON logs show {}.
func (t target) LogValue() slog.Value {
	return slog.GroupValue(slog.Int64("house", t.house.HouseID), slog.String("kind", t.kind.String()))
}

// pollResult is what one poll found. changed is false for "not modified".
type pollResult struct {
	changed      bool
	lastModified time.Time // newest known update; unchanged when not modified
	snapshotID   int64
	rows         int
	duplicates   int // listings sent more than once
	status       string
	inserted     int
	closed       int
}

// poll fetches one endpoint, conditional on lastModified, and stores a new
// snapshot if it changed.
func (s *Scraper) poll(ctx context.Context, t target, lastModified time.Time) (pollResult, error) {
	fetchedAt := s.now()
	path := blizzard.AuctionsPath(t.house.RulesetID, t.house.HouseID, t.kind)
	res, err := s.api.Get(ctx, path, s.api.DynamicNamespace(), lastModified)
	if err != nil {
		return pollResult{}, err
	}
	if res.Status == http.StatusNotModified || (res.OK() && !isNewer(res.LastModified, lastModified)) {
		return pollResult{lastModified: lastModified}, nil
	}
	if !res.OK() {
		return pollResult{}, &blizzard.StatusError{URL: res.URL, Status: res.Status, Snippet: res.Snippet()}
	}
	return s.ingest(ctx, t, fetchedAt, res)
}

// isNewer reports whether a response stamped got is newer than the update
// we have (have). Without a stamp on either side it counts as newer, since
// there's nothing to compare.
func isNewer(got, have time.Time) bool {
	return got.IsZero() || have.IsZero() || got.After(have)
}

// ingest saves the payload file, then stores the document as a snapshot.
func (s *Scraper) ingest(ctx context.Context, t target, fetchedAt time.Time, res *blizzard.Response) (pollResult, error) {
	path := s.cfg.Payloads.Path(s.api.Region(), t.house.HouseID, t.kind, fetchedAt)
	if err := s.cfg.Payloads.Save(path, res.Body); err != nil {
		return pollResult{}, fmt.Errorf("saving payload: %w", err)
	}
	found, listings, err := decodeListings(res.Body)
	if err != nil {
		return pollResult{}, err
	}
	unique := ingest.KeepLast(listings)
	w, err := s.snapshotWrite(ctx, t, fetchedAt, res, found, unique)
	if err != nil {
		return pollResult{}, err
	}
	id, err := s.store.SaveSnapshot(ctx, w)
	if err != nil {
		return pollResult{}, err
	}
	return pollResult{changed: true, lastModified: res.LastModified, snapshotID: id, rows: w.RowCount,
		duplicates: len(listings) - len(unique), status: w.Status, inserted: len(w.Changes.Insert), closed: len(w.Changes.Close)}, nil
}

// snapshotWrite builds what to store: the snapshot's status from recent
// history, and its changes against the open listing versions.
func (s *Scraper) snapshotWrite(ctx context.Context, t target, fetchedAt time.Time, res *blizzard.Response,
	found bool, listings []auction.Listing) (store.SnapshotWrite, error) {
	recent, err := s.store.RecentRowCounts(ctx, t.key, t.kind, recentSnapshots)
	if err != nil {
		return store.SnapshotWrite{}, err
	}
	open, err := s.store.OpenListings(ctx, t.key, t.kind)
	if err != nil {
		return store.SnapshotWrite{}, err
	}
	changes, err := ingest.Diff(open, listings)
	if err != nil {
		return store.SnapshotWrite{}, err
	}
	sum := sha256.Sum256(res.Body)
	return store.SnapshotWrite{
		HouseKey: t.key, Kind: t.kind, ViaRuleset: int16(t.house.RulesetID),
		FetchedAt: fetchedAt, LastModified: res.LastModified, RowCount: len(listings), SHA256: sum[:],
		Status: ingest.Status(found, len(listings), recent), Changes: changes,
	}, nil
}

// decodeListings converts every listing in an auctions document. found is
// false when the document has no auctions array.
func decodeListings(body []byte) (found bool, listings []auction.Listing, err error) {
	found, err = blizzard.DecodeAuctions(bytes.NewReader(body), func(a blizzard.Auction) error {
		l, err := ingest.FromAuction(a)
		if err != nil {
			return fmt.Errorf("listing %d: %w", a.ID, err)
		}
		listings = append(listings, l)
		return nil
	})
	return found, listings, err
}
