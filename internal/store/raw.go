package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/ingest"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// Raw is the scraper's access to the raw schema. It connects as ah_scraper.
type Raw struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	region string
}

// NewRaw returns raw-schema access for one region ("us" or "eu").
func NewRaw(pool *pgxpool.Pool, region string) *Raw {
	return &Raw{pool: pool, q: db.New(pool), region: region}
}

// SnapshotWrite is everything stored for one fetch of one house and kind.
type SnapshotWrite struct {
	HouseKey     int16
	Kind         blizzard.Kind
	ViaRuleset   int16
	FetchedAt    time.Time
	LastModified time.Time // zero = no Last-Modified header
	RowCount     int
	SHA256       []byte
	Status       string // ingest.StatusOK, StatusSuspect or StatusEmpty
	Changes      ingest.Changes
}

// UpsertRuleset records a ruleset from the ruleset index.
func (r *Raw) UpsertRuleset(ctx context.Context, rs blizzard.Entry, at time.Time) error {
	id, err := toInt16(rs.ID, "ruleset id")
	if err != nil {
		return err
	}
	return r.q.UpsertRuleset(ctx, db.UpsertRulesetParams{
		Region: r.region, RulesetID: id, Name: nilIfEmpty(rs.Name), FetchedAt: at,
	})
}

// UpsertHouse records a house as seen at time at and returns its house_key.
func (r *Raw) UpsertHouse(ctx context.Context, h blizzard.House, at time.Time) (int16, error) {
	id, err := toInt32(h.HouseID, "house id")
	if err != nil {
		return 0, err
	}
	return r.q.UpsertHouse(ctx, db.UpsertHouseParams{
		Region: r.region, HouseID: id, ApiName: nilIfEmpty(h.HouseName),
		Faction: nilIfEmpty(h.Faction()), SeenAt: at,
	})
}

// OpenListings returns a house's open listing versions, keyed by listing ID.
func (r *Raw) OpenListings(ctx context.Context, houseKey int16, kind blizzard.Kind) (map[int64]ingest.Listing, error) {
	rows, err := r.q.OpenListings(ctx, db.OpenListingsParams{HouseKey: houseKey, Kind: kind})
	if err != nil {
		return nil, err
	}
	open := make(map[int64]ingest.Listing, len(rows))
	for _, row := range rows {
		open[row.ListingID] = listingFromRow(row)
	}
	return open, nil
}

// RecentRowCounts returns the row counts of the house's latest n ok
// snapshots, newest first.
func (r *Raw) RecentRowCounts(ctx context.Context, houseKey int16, kind blizzard.Kind, n int) ([]int, error) {
	counts, err := r.q.RecentRowCounts(ctx, db.RecentRowCountsParams{HouseKey: houseKey, Kind: kind, Limit: int32(min(n, math.MaxInt32))})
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
func (r *Raw) LatestLastModified(ctx context.Context, houseKey int16, kind blizzard.Kind) (time.Time, error) {
	t, err := r.q.LatestLastModified(ctx, db.LatestLastModifiedParams{HouseKey: houseKey, Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) || t == nil {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return *t, nil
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
	if err := q.NotifySnapshotIngested(ctx, strconv.FormatInt(id, 10)); err != nil {
		return 0, fmt.Errorf("notify: %w", err)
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
	rows, err := toInt32(int64(s.RowCount), "row count")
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

// listingFromRow converts a stored open version back to a Listing.
func listingFromRow(row db.OpenListingsRow) ingest.Listing {
	return ingest.Listing{
		ID: row.ListingID, ItemID: row.ItemID, BonusLists: row.BonusLists,
		Quantity: row.Quantity, UnitPrice: row.UnitPrice, Buyout: row.Buyout,
		Bid: row.Bid, TimeLeft: row.TimeLeft, Extra: row.Extra,
	}
}

func toInt16(v int64, field string) (int16, error) {
	if v < math.MinInt16 || v > math.MaxInt16 {
		return 0, fmt.Errorf("%s %d out of range", field, v)
	}
	return int16(v), nil
}

func toInt32(v int64, field string) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%s %d out of range", field, v)
	}
	return int32(v), nil
}

// nilIfEmpty maps "" to SQL NULL.
func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nilIfZero maps the zero time to SQL NULL.
func nilIfZero(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
