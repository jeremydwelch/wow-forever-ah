package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/auction"
	"github.com/jeremydwelch/wow-forever-ah/internal/narrow"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// Raw is access to the raw schema. The scraper writes it as ah_scraper; the
// analyzer reads it as ah_analyzer.
type Raw struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	region string
}

// NewRaw returns raw-schema access for one region ("us" or "eu").
func NewRaw(pool *pgxpool.Pool, region string) *Raw {
	return &Raw{pool: pool, q: db.New(pool), region: region}
}

// Lock takes the scraper-run lock for this region, or returns ErrLocked. Two
// runs at once would each store the same new listings.
func (r *Raw) Lock(ctx context.Context) (unlock func(), err error) {
	return takeLock(ctx, r.pool, scraperLock+int64(r.region[0]))
}

// SnapshotWrite is everything stored for one fetch of one house and kind.
type SnapshotWrite struct {
	HouseKey     int16
	Kind         auction.Kind
	ViaRuleset   int16
	FetchedAt    time.Time
	LastModified time.Time // zero = no Last-Modified header
	RowCount     int
	SHA256       []byte
	Status       string // auction.StatusOK, StatusSuspect or StatusEmpty
	Changes      auction.Changes
}

// UpsertRuleset records a ruleset's name and status. An empty one keeps the last
// one stored.
func (r *Raw) UpsertRuleset(ctx context.Context, rulesetID int64, name, status string, at time.Time) error {
	id, err := narrow.Int16(rulesetID, "ruleset id")
	if err != nil {
		return err
	}
	return r.q.UpsertRuleset(ctx, db.UpsertRulesetParams{
		Region: r.region, RulesetID: id, Name: nilIfEmpty(name), Status: nilIfEmpty(status), FetchedAt: at,
	})
}

// UpsertHouse records a house as seen at time at and returns its house_key.
func (r *Raw) UpsertHouse(ctx context.Context, h auction.House, at time.Time) (int16, error) {
	id, err := narrow.Int32(h.HouseID, "house id")
	if err != nil {
		return 0, err
	}
	return r.q.UpsertHouse(ctx, db.UpsertHouseParams{
		Region: r.region, HouseID: id, ApiName: nilIfEmpty(h.HouseName),
		Faction: nilIfEmpty(h.Faction()), SeenAt: at,
	})
}

// OpenListings returns a house's open listing versions, keyed by listing ID.
func (r *Raw) OpenListings(ctx context.Context, houseKey int16, kind auction.Kind) (map[int64]auction.Listing, error) {
	rows, err := r.q.OpenListings(ctx, db.OpenListingsParams{HouseKey: houseKey, Kind: kind})
	if err != nil {
		return nil, err
	}
	open := make(map[int64]auction.Listing, len(rows))
	for _, row := range rows {
		open[row.ListingID] = listingFromRow(row)
	}
	return open, nil
}

// maxVersionAge is how far before a snapshot its listing versions may have
// started. Of 2.8 million listings, none was seen for more than 24.8 hours
// (docs/discovery.md); the rest is margin.
const maxVersionAge = 30 * time.Hour

// agesBack is how far a window with Ages reads back: everything that was listed
// when its oldest listing was posted, to know the lowest price then.
const agesBack = 2 * 25 * time.Hour

// Snapshot identifies one stored snapshot.
type Snapshot struct {
	ID        int64
	HouseKey  int16
	Kind      auction.Kind
	FetchedAt time.Time
	// ObservedAt is when Blizzard published it: Last-Modified, or FetchedAt
	// without one.
	ObservedAt time.Time
	Listings   int32 // how many it has; only UsableSnapshots fills it in
}

// HouseKeys returns every house in the region.
func (r *Raw) HouseKeys(ctx context.Context) ([]int16, error) {
	return r.q.HouseKeys(ctx, r.region)
}

// HouseFactions returns the faction of every house in the region, by house_key:
// Alliance, Horde, Blackwater, or "" if it isn't known.
func (r *Raw) HouseFactions(ctx context.Context) (map[int16]string, error) {
	rows, err := r.q.HouseFactions(ctx, r.region)
	if err != nil {
		return nil, err
	}
	out := make(map[int16]string, len(rows))
	for _, h := range rows {
		out[h.HouseKey] = h.Faction
	}
	return out, nil
}

// HouseKey returns the house_key of Blizzard's house ID, such as 114.
func (r *Raw) HouseKey(ctx context.Context, houseID int64) (int16, error) {
	id, err := narrow.Int32(houseID, "house id")
	if err != nil {
		return 0, err
	}
	key, err := r.q.HouseKey(ctx, db.HouseKeyParams{Region: r.region, HouseID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("no house %d in region %s", houseID, r.region)
	}
	return key, err
}

// LatestSnapshots returns a house's newest snapshot of each kind, skipping
// suspect ones. Kinds without one are left out.
func (r *Raw) LatestSnapshots(ctx context.Context, houseKey int16) ([]Snapshot, error) {
	rows, err := r.q.LatestSnapshots(ctx, houseKey)
	if err != nil {
		return nil, err
	}
	out := make([]Snapshot, len(rows))
	for i, row := range rows {
		out[i] = Snapshot{ID: row.ID, HouseKey: houseKey, Kind: row.Kind, FetchedAt: row.FetchedAt, ObservedAt: row.ObservedAt}
	}
	return out, nil
}

// SnapshotListings returns the listings that were in a snapshot, keyed by
// listing ID. TimeLeft is the band from when the version started, not from this
// snapshot.
func (r *Raw) SnapshotListings(ctx context.Context, s Snapshot) (map[int64]auction.Listing, error) {
	var rows []db.OpenListingsRow
	// Repeatable read: a scrape in between must not change which listings are open.
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, r.pool, opts, func(tx pgx.Tx) error {
		var err error
		rows, err = snapshotRows(ctx, r.q.WithTx(tx), s)
		return err
	})
	if err != nil {
		return nil, err
	}
	listings := make(map[int64]auction.Listing, len(rows))
	for _, row := range rows {
		listings[row.ListingID] = listingFromRow(row)
	}
	return listings, nil
}

// snapshotRows reads a snapshot's listings. In the newest one those are the open
// versions, which are much cheaper to read than days of history.
func snapshotRows(ctx context.Context, q *db.Queries, s Snapshot) ([]db.OpenListingsRow, error) {
	newest, err := q.NewestSnapshotID(ctx, db.NewestSnapshotIDParams{HouseKey: s.HouseKey, Kind: s.Kind})
	if err != nil {
		return nil, fmt.Errorf("finding the newest snapshot: %w", err)
	}
	if s.ID == newest {
		return q.OpenListings(ctx, db.OpenListingsParams{HouseKey: s.HouseKey, Kind: s.Kind})
	}
	found, err := q.SnapshotListings(ctx, db.SnapshotListingsParams{
		HouseKey: s.HouseKey, Kind: s.Kind, SnapshotID: s.ID,
		Since: s.FetchedAt.Add(-maxVersionAge), FetchedAt: s.FetchedAt,
	})
	rows := make([]db.OpenListingsRow, len(found))
	for i, row := range found {
		rows[i] = db.OpenListingsRow(row)
	}
	return rows, err
}

// UsableSnapshots returns a house's ok snapshots of both kinds observed at or
// after since, oldest first.
func (r *Raw) UsableSnapshots(ctx context.Context, houseKey int16, since time.Time) ([]Snapshot, error) {
	rows, err := r.q.UsableSnapshots(ctx, db.UsableSnapshotsParams{HouseKey: houseKey, Since: since})
	if err != nil {
		return nil, err
	}
	out := make([]Snapshot, len(rows))
	for i, row := range rows {
		out[i] = Snapshot{ID: row.ID, HouseKey: houseKey, Kind: row.Kind, FetchedAt: row.FetchedAt, ObservedAt: row.ObservedAt, Listings: row.RowCount}
	}
	return out, nil
}

// Series is one of a house's two listing endpoints.
type Series struct {
	HouseKey int16
	Kind     auction.Kind
}

// Window is a stretch of snapshots of one house and kind.
type Window struct {
	First, Last Snapshot
	Ages        bool // also read versions that ended before First, back to agesBack, to tell when listings were first seen and at what price
}

// ListingVersions returns, for each window, the versions needed to rebuild all
// its snapshots. Extra isn't filled in.
// Windows must be of different series, and should be close in time: one read
// covers them all.
func (r *Raw) ListingVersions(ctx context.Context, windows []Window) (map[Series][]analysis.ListingVersion, error) {
	if len(windows) == 0 {
		return nil, nil
	}
	var rows []db.ListingVersionsRow
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		// Read the days' partitions from start to end. Vacuum spreads each house's
		// rows over most of a partition, so an index visits nearly every page
		// anyway, one small read at a time, and again for the next house.
		if _, err := tx.Exec(ctx, `SET LOCAL enable_indexscan = off; SET LOCAL enable_bitmapscan = off; SET LOCAL enable_nestloop = off`); err != nil {
			return err
		}
		var err error
		rows, err = r.q.WithTx(tx).ListingVersions(ctx, versionParams(windows))
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make(map[Series][]analysis.ListingVersion, len(windows))
	for _, row := range rows {
		k := Series{HouseKey: row.HouseKey, Kind: row.Kind}
		out[k] = append(out[k], versionFromRow(row))
	}
	return out, nil
}

func versionParams(windows []Window) db.ListingVersionsParams {
	var p db.ListingVersionsParams
	for i, w := range windows {
		p.HouseKeys = append(p.HouseKeys, w.First.HouseKey)
		p.Kinds = append(p.Kinds, string(rune(w.First.Kind)))
		first, since := w.First.ID, w.First.FetchedAt.Add(-maxVersionAge)
		if w.Ages {
			first, since = 0, w.First.FetchedAt.Add(-agesBack)
		}
		p.FirstIds = append(p.FirstIds, first)
		p.LastIds = append(p.LastIds, w.Last.ID)
		if i == 0 || since.Before(p.Since) {
			p.Since = since
		}
		if w.Last.FetchedAt.After(p.Until) {
			p.Until = w.Last.FetchedAt
		}
	}
	return p
}

func versionFromRow(row db.ListingVersionsRow) analysis.ListingVersion {
	v := analysis.ListingVersion{
		Listing: auction.Listing{
			ID: row.ListingID, ItemID: row.ItemID, BonusLists: row.BonusLists,
			Quantity: row.Quantity, UnitPrice: row.UnitPrice, Buyout: row.Buyout,
			Bid: row.Bid, TimeLeft: row.TimeLeft,
		},
		From: row.ValidFromSnapshot,
	}
	if row.ValidToSnapshot != nil {
		v.To = *row.ValidToSnapshot
	}
	return v
}

// RecentRowCounts returns the row counts of the house's latest n
// snapshots of any status, newest first.
func (r *Raw) RecentRowCounts(ctx context.Context, houseKey int16, kind auction.Kind, n int) ([]int, error) {
	counts, err := r.q.RecentRowCounts(ctx, db.RecentRowCountsParams{HouseKey: houseKey, Kind: kind, Limit: clampInt32(n)})
	if err != nil {
		return nil, err
	}
	out := make([]int, len(counts))
	for i, c := range counts {
		out[i] = int(c)
	}
	return out, nil
}

// LatestLastModified returns the newest Last-Modified stored for a house and
// kind, or the zero time if there is none.
func (r *Raw) LatestLastModified(ctx context.Context, houseKey int16, kind auction.Kind) (time.Time, error) {
	t, err := r.q.LatestLastModified(ctx, db.LatestLastModifiedParams{HouseKey: houseKey, Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return *t, nil // never nil: the query skips null last_modified
}

// EnsurePartitions creates the daily listing partitions for today and the
// next days, so inserts never fail for lack of one.
func (r *Raw) EnsurePartitions(ctx context.Context, now time.Time, days int) ([]string, error) {
	return EnsureListingPartitions(ctx, r.pool, now, days)
}

// ApplyRetention drops raw data older than the raw_retention_days setting.
func (r *Raw) ApplyRetention(ctx context.Context) ([]string, error) {
	return ApplyRetention(ctx, r.pool)
}

// SaveSnapshot stores one snapshot and its listing changes in a single
// transaction, then notifies the analyzer (delivered on commit).
func (r *Raw) SaveSnapshot(ctx context.Context, s SnapshotWrite) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		id, err = saveSnapshot(ctx, r.q.WithTx(tx), s)
		return err
	})
	return id, err
}

// saveSnapshot does SaveSnapshot's work with q bound to a transaction.
// Closes run before inserts: a changed listing gets both, and the close must
// not hit the version just inserted.
func saveSnapshot(ctx context.Context, q *db.Queries, s SnapshotWrite) (int64, error) {
	params, err := snapshotParams(s)
	if err != nil {
		return 0, err
	}
	id, err := q.InsertSnapshot(ctx, params)
	if err != nil {
		return 0, fmt.Errorf("inserting snapshot: %w", err)
	}
	if err := closeVersions(ctx, q, s, id); err != nil {
		return 0, err
	}
	if _, err := q.InsertListingVersions(ctx, versionRows(s, id)); err != nil {
		return 0, fmt.Errorf("copying listing versions: %w", err)
	}
	return id, nil
}

// closeVersions ends the open versions of s.Changes.Close at snapshot id. Each
// ID must close exactly one open version, or raw is out of step with the diff.
func closeVersions(ctx context.Context, q *db.Queries, s SnapshotWrite, id int64) error {
	if len(s.Changes.Close) == 0 {
		return nil
	}
	n, err := q.CloseListingVersions(ctx, db.CloseListingVersionsParams{
		SnapshotID: id, ObservedAt: s.FetchedAt, HouseKey: s.HouseKey, Kind: s.Kind, ListingIds: s.Changes.Close,
	})
	if err != nil {
		return fmt.Errorf("closing listing versions: %w", err)
	}
	if n != int64(len(s.Changes.Close)) {
		return fmt.Errorf("closed %d listing versions, want %d", n, len(s.Changes.Close))
	}
	return nil
}

// snapshotParams converts a SnapshotWrite to the snapshot row.
func snapshotParams(s SnapshotWrite) (db.InsertSnapshotParams, error) {
	rows, err := narrow.Int32(int64(s.RowCount), "row count")
	if err != nil {
		return db.InsertSnapshotParams{}, err
	}
	return db.InsertSnapshotParams{
		HouseKey: s.HouseKey, Kind: s.Kind, FetchedViaRuleset: s.ViaRuleset,
		FetchedAt: s.FetchedAt, LastModified: nilIfZero(s.LastModified),
		RowCount: rows, PayloadSha256: s.SHA256, Status: s.Status,
	}, nil
}

// versionRows turns the inserted listings into rows opened at snapshot id.
func versionRows(s SnapshotWrite, id int64) []db.InsertListingVersionsParams {
	out := make([]db.InsertListingVersionsParams, len(s.Changes.Insert))
	for i, l := range s.Changes.Insert {
		out[i] = db.InsertListingVersionsParams{
			HouseKey: s.HouseKey, Kind: s.Kind, ListingID: l.ID, ItemID: l.ItemID,
			BonusLists: l.BonusLists, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Buyout: l.Buyout, Bid: l.Bid, TimeLeft: l.TimeLeft, Extra: l.Extra,
			ValidFromSnapshot: id, ObservedFrom: s.FetchedAt,
		}
	}
	return out
}

// listingFromRow converts a stored version back to a Listing.
func listingFromRow(row db.OpenListingsRow) auction.Listing {
	return auction.Listing{
		ID: row.ListingID, ItemID: row.ItemID, BonusLists: row.BonusLists,
		Quantity: row.Quantity, UnitPrice: row.UnitPrice, Buyout: row.Buyout,
		Bid: row.Bid, TimeLeft: row.TimeLeft, Extra: row.Extra,
	}
}
