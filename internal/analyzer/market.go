package analyzer

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jeremydwelch/wow-forever-ah/internal/analysis"
)

// marketValues redoes the market values of every house that got a new day, in
// this run or in one that stopped before it got here.
func (r *run) marketValues(ctx context.Context, houses []int16) error {
	stale, err := r.derived.StaleMarketValues(ctx, houses)
	if err != nil {
		return fmt.Errorf("finding old market values: %w", err)
	}
	return r.eachHouse(ctx, stale, func(ctx context.Context, key int16) error {
		built, err := r.derived.BuiltDays(ctx, key)
		if err != nil {
			return fmt.Errorf("finding built days: %w", err)
		}
		last := slices.MaxFunc(slices.Collect(maps.Keys(built)), time.Time.Compare) // a stale house has one
		market, err := r.derived.MarketDays(ctx, key, last, analysis.MarketDays)
		if err != nil {
			return fmt.Errorf("reading days for market values: %w", err)
		}
		values := make(map[analysis.Key]analysis.MarketValue, len(market.Days))
		for k, d := range market.Days {
			values[k] = analysis.MarketValueOf(d, market.SalesDays, market.Stackable[k.ItemID])
		}
		r.sum.Values += len(values)
		return r.derived.ReplaceMarketValues(ctx, key, market.SalesDays, values)
	})
}
