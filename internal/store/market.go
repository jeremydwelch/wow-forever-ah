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

// Market is some days of one house.
type Market struct {
	Days      map[analysis.Key][]analysis.MarketDay // days an item has no row for are left out
	Stackable map[int32]bool                        // by item
	SalesDays int                                   // days with sales worked out
}

// MarketDays returns what every item did in a house on a number of days, up to last.
func (d *Derived) MarketDays(ctx context.Context, houseKey int16, last time.Time, days int) (*Market, error) {
	rows, err := d.q.MarketDays(ctx, db.MarketDaysParams{HouseKey: houseKey, FirstDay: dateOf(last.AddDate(0, 0, 1-days)), LastDay: dateOf(last)})
	if err != nil {
		return nil, err
	}
	out := &Market{Days: map[analysis.Key][]analysis.MarketDay{}, Stackable: map[int32]bool{}}
	salesDays := map[time.Time]bool{}
	for _, r := range rows {
		k := analysis.Key{ItemID: r.ItemID, Variant: r.VariantKey}
		day := analysis.MarketDay{Low: r.Low, Listed: r.HoursListed > 0, SalesDone: r.SoldUnits != nil}
		if r.SoldSureUnits != nil {
			day.Sure = *r.SoldSureUnits
		}
		if r.RelistedUnits != nil {
			day.Relisted = *r.RelistedUnits
		}
		for i, price := range r.SoldPrices { // the table checks that both arrays are as long
			day.Sold = append(day.Sold, analysis.Step{Price: price, Units: r.SoldAtPrice[i]})
		}
		out.Days[k] = append(out.Days[k], day)
		out.Stackable[r.ItemID] = r.Stackable
		if day.SalesDone {
			salesDays[r.Day.Time] = true
		}
	}
	out.SalesDays = len(salesDays)
	return out, nil
}

// ReplaceMarketValues makes values the house's market values, in one transaction. It
// also keeps the first ones to include a new day, for good. salesDays is as in Market.
func (d *Derived) ReplaceMarketValues(ctx context.Context, houseKey int16, salesDays int, values map[analysis.Key]analysis.MarketValue) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		var now time.Time // the database's clock, like house_days.built_at
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
			return err
		}
		days := int16(salesDays) //nolint:gosec // at most MarketDays
		rows := make([]db.InsertMarketValuesParams, 0, len(values))
		for k, v := range values {
			row := db.InsertMarketValuesParams{
				SaleMedian: v.SaleMedian, UnitsSold: v.UnitsSold, LowMedian: v.LowMedian, ComputedAt: now,
				ItemID: k.ItemID, HouseKey: houseKey, DaysListed: int16(v.DaysListed), VariantKey: k.Variant, //nolint:gosec // at most MarketDays
				SalesDays: &days,
			}
			for _, b := range v.Buyers {
				row.BuyerPrices = append(row.BuyerPrices, b.Price)
				row.BuyerUnits = append(row.BuyerUnits, b.Units)
				row.BuyerDays = append(row.BuyerDays, int16(b.Days)) //nolint:gosec // at most MarketDays
			}
			rows = append(rows, row)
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
