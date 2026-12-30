package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// StaleMarketValues returns which of the houses have a day that their market
// values don't include yet.
func (d *Derived) StaleMarketValues(ctx context.Context, houseKeys []int16) ([]int16, error) {
	return d.q.StaleMarketValues(ctx, houseKeys)
}

// MarketDays returns every item's last analysis.MarketDays finished days in one
// house. Days an item has no row for are left out.
func (d *Derived) MarketDays(ctx context.Context, houseKey int16) (map[analysis.Key][]analysis.MarketDay, error) {
	rows, err := d.q.MarketDays(ctx, db.MarketDaysParams{HouseKey: houseKey, Days: analysis.MarketDays})
	if err != nil {
		return nil, err
	}
	out := map[analysis.Key][]analysis.MarketDay{}
	for _, r := range rows {
		k := analysis.Key{ItemID: r.ItemID, Variant: r.VariantKey}
		day := analysis.MarketDay{Low: r.Low, Listed: r.HoursListed > 0, SalesDone: r.SoldUnits != nil}
		for i, price := range r.SoldPrices { // the table checks that both arrays are as long
			day.Sold = append(day.Sold, analysis.Step{Price: price, Units: r.SoldAtPrice[i]})
		}
		out[k] = append(out[k], day)
	}
	return out, nil
}

// ReplaceMarketValues makes values the house's market values, in one transaction. It
// also keeps the first ones to include a new day, for good.
func (d *Derived) ReplaceMarketValues(ctx context.Context, houseKey int16, values map[analysis.Key]analysis.MarketValue) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		var now time.Time // the database's clock, like house_days.built_at
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
			return err
		}
		rows := make([]db.InsertMarketValuesParams, 0, len(values))
		for k, v := range values {
			rows = append(rows, db.InsertMarketValuesParams{
				SaleMedian: v.SaleMedian, UnitsSold: v.UnitsSold, LowMedian: v.LowMedian, ComputedAt: now,
				ItemID: k.ItemID, HouseKey: houseKey, DaysListed: int16(v.DaysListed), VariantKey: k.Variant, //nolint:gosec // at most MarketDays
			})
		}
		q := d.q.WithTx(tx)
		if err := q.DeleteMarketValues(ctx, houseKey); err != nil {
			return fmt.Errorf("deleting market_values: %w", err)
		}
		if _, err := q.InsertMarketValues(ctx, rows); err != nil {
			return fmt.Errorf("copying market_values: %w", err)
		}
		if err := q.KeepWorth(ctx, houseKey); err != nil {
			return fmt.Errorf("keeping the day's worth: %w", err)
		}
		return nil
	})
}
