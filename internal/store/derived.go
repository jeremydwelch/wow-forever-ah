package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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

// Settings that limit how many days derived data is kept.
const (
	HourlyRetention = "hourly_stats_retention_days"
	DailyRetention  = "daily_stats_retention_days"
)

// RetentionDays returns the value of a retention setting, or false for no
// limit.
func (d *Derived) RetentionDays(ctx context.Context, setting string) (int, bool, error) {
	days, err := d.q.RetentionDays(ctx, setting)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return int(days), true, nil
}

// PendingHour is a commodity snapshot to add to item_hours, and the ok one
// before it.
type PendingHour struct {
	Snapshot, Previous Snapshot
}

// PendingHours returns a house's missing hours, or with rebuild the ones marked
// for a rebuild, observed at or after since, oldest first.
func (d *Derived) PendingHours(ctx context.Context, houseKey int16, since time.Time, rebuild bool) ([]PendingHour, error) {
	rows, err := d.q.PendingHours(ctx, db.PendingHoursParams{HouseKey: houseKey, Since: since, Rebuild: rebuild})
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
	f := h.Sample(s.Kind)
	return db.InsertItemHoursParams{
		ObservedAt: s.ObservedAt, HouseKey: s.HouseKey, ItemID: k.ItemID,
		Low: f.Low, P10: f.P10, P25: f.P25, Median: f.Median,
		Cost10: f.Cost10, Cost100: f.Cost100, Cost1000: f.Cost1000,
		Units: f.Units, UnitsNearLow: f.UnitsNearLow, UnitsNew: f.UnitsNew, Listings: f.Listings,
	}
}

// HouseDay is one finished day of one house.
type HouseDay struct {
	HouseKey                     int16
	Day                          time.Time // local date, as midnight UTC
	RegularHours, CommodityHours int       // hours of data
	Items                        map[analysis.Key]analysis.DayFacts
}

// BuiltDays returns the days a house has, each true unless it's marked for a
// rebuild.
func (d *Derived) BuiltDays(ctx context.Context, houseKey int16) (map[time.Time]bool, error) {
	days, err := d.q.BuiltDays(ctx, houseKey)
	if err != nil {
		return nil, err
	}
	out := make(map[time.Time]bool, len(days))
	for _, day := range days {
		out[day.Day.Time] = day.AnalysisVersion != 0
	}
	return out, nil
}

// SaveDay stores one day and marks it done, in one transaction. It replaces
// the day if it was stored before.
func (d *Derived) SaveDay(ctx context.Context, h HouseDay) error {
	day := dateOf(h.Day)
	rows := make([]db.InsertItemDaysParams, 0, len(h.Items))
	for k, f := range h.Items {
		rows = append(rows, itemDayRow(h.HouseKey, day, k, f))
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := d.q.WithTx(tx)
		if err := q.DeleteItemDays(ctx, db.DeleteItemDaysParams{HouseKey: h.HouseKey, Day: day}); err != nil {
			return fmt.Errorf("deleting item_days: %w", err)
		}
		if _, err := q.InsertItemDays(ctx, rows); err != nil {
			return fmt.Errorf("copying item_days: %w", err)
		}
		return q.UpsertHouseDay(ctx, db.UpsertHouseDayParams{
			HouseKey: h.HouseKey, Day: day, AnalysisVersion: analysis.Version,
			RegularHours: dayHours(h.RegularHours), CommodityHours: dayHours(h.CommodityHours),
		})
	})
}

func itemDayRow(houseKey int16, day pgtype.Date, k analysis.Key, f analysis.DayFacts) db.InsertItemDaysParams {
	row := db.InsertItemDaysParams{
		HouseKey: houseKey, Day: day, ItemID: k.ItemID, VariantKey: k.Variant,
		Low: f.Low, LowMin: f.LowMin, LowMax: f.LowMax, P10: f.P10, P25: f.P25, Median: f.Median,
		Cost10: f.Cost10, Cost100: f.Cost100, Cost1000: f.Cost1000,
		Units: f.Units, UnitsNearLow: f.UnitsNearLow, UnitsNew: f.UnitsNew, Listings: f.Listings,
		HoursListed: dayHours(f.HoursListed),
	}
	row.LowP25, row.LowP75 = f.LowP25, f.LowP75
	addDepth(&row, f)
	undercutHours := dayHours(f.HoursUndercut)
	row.UnitsUndercut, row.HoursUndercut = &f.UnitsUndercut, &undercutHours
	addBlocks(&row, f.Blocks)
	addSales(&row, f.Sales)
	return row
}

// addDepth leaves the units out for an item with one price, as most have: they
// would only repeat units_near_low.
func addDepth(row *db.InsertItemDaysParams, f analysis.DayFacts) {
	d := f.Depth
	row.PriceSteps = &d.Steps
	if !f.SeveralPrices {
		return
	}
	row.Units2pct, row.Units5pct, row.Units25pct = &d.Within2, &d.Within5, &d.Within25
	row.Units50pct, row.Units100pct, row.UnitsLargest = &d.Within50, &d.Within100, &d.Largest
}

func addBlocks(row *db.InsertItemDaysParams, b [analysis.Blocks]analysis.BlockFacts) {
	row.Low00, row.Low06, row.Low12, row.Low18 = b[0].Low, b[1].Low, b[2].Low, b[3].Low
	row.Sold00, row.Sold06, row.Sold12, row.Sold18 = nonZero(b[0].Sold), nonZero(b[1].Sold), nonZero(b[2].Sold), nonZero(b[3].Sold)
}

// nonZero returns nil (SQL NULL, which takes no room) for 0.
func nonZero(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

func addSales(row *db.InsertItemDaysParams, s analysis.Sales) {
	sold := s.SoldUnits()
	row.SoldUnits, row.SoldSureUnits = &sold, &s.SureUnits
	row.UnsoldUnits, row.UnsoldValue, row.UnknownUnits = &s.UnsoldUnits, &s.UnsoldValue, &s.UnknownUnits
	for _, step := range s.Sold {
		row.SoldPrices = append(row.SoldPrices, step.Price)
		row.SoldAtPrice = append(row.SoldAtPrice, step.Units)
	}
	row.RelistedUnits = &s.Relisted
	for _, e := range s.Endings {
		row.EndingCodes = append(row.EndingCodes, e.Code)
		row.EndingUnits = append(row.EndingUnits, e.Units)
	}
	if s.SellTime > 0 {
		hours := float32(s.SellTime.Hours())
		row.SellHoursMedian = &hours
	}
}

// dayHours caps a count of snapshots at the 25 hours the longest day has. The
// update minute drifts, so a day can get one more.
func dayHours(n int) int16 { return int16(min(n, 25)) } //nolint:gosec // at most 25

// MarkForRebuild marks the hours and days of some houses from start up to end,
// both midnight in the zone days are cut in. It returns how many it marked. The
// old rows stay until the analyzer replaces them.
func (d *Derived) MarkForRebuild(ctx context.Context, houseKeys []int16, start, end time.Time) (hours, days int64, err error) {
	err = pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := d.q.WithTx(tx)
		if hours, err = q.MarkHours(ctx, db.MarkHoursParams{HouseKeys: houseKeys, FromTime: start, ToTime: end}); err != nil {
			return fmt.Errorf("marking hours: %w", err)
		}
		if days, err = q.MarkDays(ctx, db.MarkDaysParams{HouseKeys: houseKeys, FromDay: dateOf(start), ToDay: dateOf(end)}); err != nil {
			return fmt.Errorf("marking days: %w", err)
		}
		return nil
	})
	return hours, days, err
}

func dateOf(t time.Time) pgtype.Date {
	y, m, d := t.Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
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
