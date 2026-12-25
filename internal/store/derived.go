package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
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
