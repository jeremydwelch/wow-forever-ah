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
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// maxLadder is how many price steps item_now keeps per item. The table's check
// has the same limit.
const maxLadder = 50

// Derived is the analyzer's access to the derived schema. It connects as
// ah_analyzer.
type Derived struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	region string
}

// NewDerived returns derived-schema access for one region ("us" or "eu").
func NewDerived(pool *pgxpool.Pool, region string) *Derived {
	return &Derived{pool: pool, q: db.New(pool), region: region}
}

// Lock takes the analyzer-run lock for this region, or returns ErrLocked.
func (d *Derived) Lock(ctx context.Context) (unlock func(), err error) {
	return takeLock(ctx, d.pool, analyzeLock+int64(d.region[0]))
}

// EnsurePartitions creates any missing partitions for the UTC days
// [from, from+days). It returns the ones it created.
func (d *Derived) EnsurePartitions(ctx context.Context, from time.Time, days int) ([]string, error) {
	return queryStrings(ctx, d.pool, `SELECT derived.ensure_partitions($1::date, $2)`, from.UTC().Format(time.DateOnly), days)
}

// ApplyRetention deletes rows older than the retention settings. It returns the
// partitions it dropped.
func (d *Derived) ApplyRetention(ctx context.Context) ([]string, error) {
	return queryStrings(ctx, d.pool, `SELECT derived.apply_retention()`)
}

// HourlyRetentionDays returns how many days item_hours is kept, or false for no
// limit.
func (d *Derived) HourlyRetentionDays(ctx context.Context) (int, bool, error) {
	days, err := d.q.HourlyRetentionDays(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return int(days), true, nil
}

// PendingHour is a commodity snapshot not in item_hours yet, and the ok one
// before it.
type PendingHour struct {
	Snapshot, Previous Snapshot
}

// PendingHours returns a house's pending hours observed at or after since,
// oldest first.
func (d *Derived) PendingHours(ctx context.Context, houseKey int16, since time.Time) ([]PendingHour, error) {
	rows, err := d.q.PendingHours(ctx, db.PendingHoursParams{HouseKey: houseKey, Since: since})
	if err != nil {
		return nil, err
	}
	out := make([]PendingHour, len(rows))
	for i, r := range rows {
		out[i] = PendingHour{
			Snapshot: Snapshot{ID: r.ID, HouseKey: houseKey, Kind: auction.KindCommodity, FetchedAt: r.FetchedAt, ObservedAt: r.ObservedAt},
			Previous: Snapshot{ID: r.PreviousID, HouseKey: houseKey, Kind: auction.KindCommodity, FetchedAt: r.PreviousFetchedAt},
		}
	}
	return out, nil
}

// SaveHour stores one hour of commodities and marks it done, in one
// transaction. It replaces the hour if it was stored before.
func (d *Derived) SaveHour(ctx context.Context, s Snapshot, items map[analysis.Key]analysis.HourFacts) error {
	rows := make([]db.InsertItemHoursParams, 0, len(items))
	for k, h := range items {
		rows = append(rows, itemHourRow(s, k, h))
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := d.q.WithTx(tx)
		if err := q.DeleteItemHours(ctx, db.DeleteItemHoursParams{HouseKey: s.HouseKey, ObservedAt: s.ObservedAt}); err != nil {
			return fmt.Errorf("deleting item_hours: %w", err)
		}
		if _, err := q.InsertItemHours(ctx, rows); err != nil {
			return fmt.Errorf("copying item_hours: %w", err)
		}
		return q.UpsertHouseHour(ctx, db.UpsertHouseHourParams{
			HouseKey: s.HouseKey, ObservedAt: s.ObservedAt, SnapshotID: s.ID, AnalysisVersion: analysis.Version,
		})
	})
}

func itemHourRow(s Snapshot, k analysis.Key, h analysis.HourFacts) db.InsertItemHoursParams {
	return db.InsertItemHoursParams{
		ObservedAt: s.ObservedAt, HouseKey: s.HouseKey, ItemID: k.ItemID,
		Low: percentile(h.Facts, 0), P10: percentile(h.Facts, 10), P25: percentile(h.Facts, 25), Median: percentile(h.Facts, 50),
		Cost10: cost(h.Facts, 10), Cost100: cost(h.Facts, 100), Cost1000: cost(h.Facts, 1000),
		Units: h.Units, UnitsNearLow: h.UnitsNearLow(), UnitsNew: h.UnitsNew, Listings: h.Listings,
	}
}

// ReplaceItemNow makes items the house's current prices, in one transaction.
func (d *Derived) ReplaceItemNow(ctx context.Context, houseKey int16, observedAt time.Time, items map[analysis.Key]analysis.Facts) error {
	rows := make([]db.InsertItemNowParams, 0, len(items))
	for k, f := range items {
		rows = append(rows, itemNowRow(houseKey, observedAt, k, f))
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := d.q.WithTx(tx)
		if err := q.DeleteItemNow(ctx, houseKey); err != nil {
			return fmt.Errorf("deleting item_now: %w", err)
		}
		if _, err := q.InsertItemNow(ctx, rows); err != nil {
			return fmt.Errorf("copying item_now: %w", err)
		}
		return nil
	})
}

func itemNowRow(houseKey int16, observedAt time.Time, k analysis.Key, f analysis.Facts) db.InsertItemNowParams {
	steps := f.Ladder[:min(len(f.Ladder), maxLadder)]
	row := db.InsertItemNowParams{
		ObservedAt: observedAt, HouseKey: houseKey, ItemID: k.ItemID, VariantKey: k.Variant,
		Low: percentile(f, 0), P10: percentile(f, 10), P25: percentile(f, 25), Median: percentile(f, 50),
		Units: f.Units, UnitsNearLow: f.UnitsNearLow(), Listings: f.Listings,
		LadderPrice: make([]int64, len(steps)), LadderUnits: make([]int64, len(steps)),
	}
	for i, s := range steps {
		row.LadderPrice[i], row.LadderUnits[i] = s.Price, s.Units
	}
	return row
}

// percentile is f's price at percentile p, or nil (SQL NULL) without a price.
func percentile(f analysis.Facts, p int64) *int64 {
	if price, ok := f.Percentile(p); ok {
		return &price
	}
	return nil
}

// cost is f's average price for n units, or nil (SQL NULL) if fewer are listed.
func cost(f analysis.Facts, n int64) *int64 {
	if price, ok := f.Cost(n); ok {
		return &price
	}
	return nil
}
