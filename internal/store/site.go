package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/catalog"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

const (
	siteHistoryDays = 30 // how far back the site's graphs go
	salesDays       = 7  // how far back to count what sells in a day
	maxSearchItems  = 25
)

// ErrNotFound means there's no such house or item.
var ErrNotFound = errors.New("not found")

// Site reads what the website shows. It connects as ah_api.
type Site struct {
	q      *db.Queries
	region string
}

// NewSite returns the website's data for one region ("us" or "eu").
func NewSite(pool *pgxpool.Pool, region string) *Site {
	return &Site{q: db.New(pool), region: region}
}

// The types below are the API's JSON. web/src/api/types.ts has to match them.
// Prices are copper per unit, null when nothing listed has a buyout.

// SiteHouse is an auction house. The site picks its display name.
type SiteHouse struct {
	ID        int32   `json:"id"`
	Faction   *string `json:"faction"`
	RulesetID *int16  `json:"rulesetId"` // null until confirmed in game
}

// HouseUpdate is when a house's current prices were seen.
type HouseUpdate struct {
	ID        int32     `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ItemBase is what every view of an item shows.
type ItemBase struct {
	ID      int32   `json:"id"`
	Name    string  `json:"name"`
	Quality string  `json:"quality"`
	IconURL *string `json:"iconUrl"`
}

// ItemSummary is one search result, all variants together.
type ItemSummary struct {
	ItemBase
	Low   *int64   `json:"low"`
	Units int64    `json:"units"`
	Trend []*int64 `json:"trend"` // lowest price each finished day, oldest first
}

// ItemDetail is everything on an item's page.
type ItemDetail struct {
	ItemBase
	ItemClass     string     `json:"itemClass"`
	ItemLevel     int16      `json:"itemLevel"`
	RequiredLevel int16      `json:"requiredLevel"`
	VendorPays    int64      `json:"vendorPays"` // for one; 0 if vendors don't buy it
	UsedIn        []ItemBase `json:"usedIn"`     // what recipes make from it; only for weapons and armor
	UpdatedAt     time.Time  `json:"updatedAt"`
	HistoryStep   string     `json:"historyStep"` // "hour" for commodities, "day" for gear
	Variants      []Variant  `json:"variants"`    // cheapest first
}

// Variant is an item with one set of bonus stats.
type Variant struct {
	Key      string         `json:"key"` // "" for no bonus stats
	Low      *int64         `json:"low"`
	Median   *int64         `json:"median"`
	Worth    *Worth         `json:"worth"` // null if not worked out yet
	Sales    *Sales         `json:"sales"` // null if it wasn't listed on those days
	Units    int64          `json:"units"`
	Listings int32          `json:"listings"`
	Ladder   []LadderStep   `json:"ladder"`  // cheapest first
	History  []HistoryPoint `json:"history"` // oldest first; hours or days without data are left out
}

// Worth is what an item sold for over the last 14 finished days. Sales are a
// guess (docs/sales-inference.md).
type Worth struct {
	Price *int64 `json:"price"` // median per unit sold; null if nothing sold
	Sold  int64  `json:"sold"`  // units
}

// Sales counts an item's units over the finished days with data, of the last 7.
type Sales struct {
	Days    int64 `json:"days"`
	Sold    int64 `json:"sold"`
	Unknown int64 `json:"unknown"` // left, and may have sold
	Added   int64 `json:"added"`   // newly listed
}

// LadderStep is how many units are for sale at one price.
type LadderStep struct {
	Price int64 `json:"price"`
	Units int64 `json:"units"`
}

// HistoryPoint is one hour or day. 0 units means none were listed.
type HistoryPoint struct {
	At    string `json:"at"` // RFC 3339, or YYYY-MM-DD for a day
	Low   *int64 `json:"low"`
	Units int64  `json:"units"`
}

// Tooltip is what the game shows for an item, whatever the house.
type Tooltip struct {
	Lines      []catalog.TooltipLine `json:"lines"`      // empty if we have no details
	BonusStats bool                  `json:"bonusStats"` // some listed now have bonus stats, which the lines leave out
}

// Houses lists the houses that have had listings.
func (s *Site) Houses(ctx context.Context) ([]SiteHouse, error) {
	rows, err := s.q.SiteHouses(ctx, s.region)
	out := make([]SiteHouse, len(rows))
	for i, r := range rows {
		out[i] = SiteHouse{ID: r.HouseID, Faction: r.Faction, RulesetID: r.RulesetID}
	}
	return out, err
}

// Status tells how old each house's prices are. It leaves out houses with nothing listed.
func (s *Site) Status(ctx context.Context) ([]HouseUpdate, error) {
	rows, err := s.q.HouseUpdates(ctx, s.region)
	out := make([]HouseUpdate, len(rows))
	for i, r := range rows {
		out[i] = HouseUpdate{ID: r.HouseID, UpdatedAt: r.UpdatedAt}
	}
	return out, err
}

func (s *Site) houseKey(ctx context.Context, houseID int32) (int16, error) {
	key, err := s.q.SiteHouseKey(ctx, db.SiteHouseKeyParams{Region: s.region, HouseID: houseID})
	return key, notFound(err)
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// historyStart is the first day the site's graphs show.
func historyStart() pgtype.Date {
	return dateOf(time.Now().AddDate(0, 0, -siteHistoryDays))
}

// Search finds a house's items by part of their name.
func (s *Site) Search(ctx context.Context, houseID int32, text string) ([]ItemSummary, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.SearchItems(ctx, db.SearchItemsParams{HouseKey: house, Text: text, MaxItems: maxSearchItems})
	if err != nil {
		return nil, err
	}
	ids := make([]int32, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	days, err := s.q.SiteDays(ctx, db.SiteDaysParams{HouseKey: house, Since: historyStart()})
	if err != nil {
		return nil, err
	}
	lows, err := s.q.DailyLows(ctx, db.DailyLowsParams{HouseKey: house, ItemIds: ids, Since: historyStart()})
	if err != nil {
		return nil, err
	}

	trends := itemTrends(days, lows)
	out := make([]ItemSummary, len(rows))
	for i, r := range rows {
		out[i] = ItemSummary{
			ItemBase: ItemBase{ID: r.ID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl},
			Low:      nilIfNegative(r.Low), Units: r.Units, Trend: trends(r.ID),
		}
	}
	return out, nil
}

func nilIfNegative(n int64) *int64 {
	if n < 0 {
		return nil
	}
	return &n
}

// itemTrends returns a function that gives an item's price on every calendar
// day from the first to the last in days, nil where it has none.
func itemTrends(days []db.SiteDaysRow, lows []db.DailyLowsRow) func(itemID int32) []*int64 {
	type itemDay struct {
		item int32
		day  time.Time
	}
	byDay := make(map[itemDay]int64, len(lows))
	for _, l := range lows {
		byDay[itemDay{l.ItemID, l.Day.Time}] = l.Low
	}
	return func(itemID int32) []*int64 {
		trend := []*int64{}
		if len(days) == 0 {
			return trend
		}
		last := days[len(days)-1].Day.Time
		for day := days[0].Day.Time; !day.After(last); day = day.AddDate(0, 0, 1) {
			var price *int64
			if low, ok := byDay[itemDay{itemID, day}]; ok {
				price = &low
			}
			trend = append(trend, price)
		}
		return trend
	}
}

// Item returns an item's current prices and history in one house.
func (s *Site) Item(ctx context.Context, houseID, itemID int32) (*ItemDetail, error) {
	house, err := s.houseKey(ctx, houseID)
	if err != nil {
		return nil, err
	}
	item, err := s.q.SiteItem(ctx, itemID)
	if err != nil {
		return nil, notFound(err)
	}
	usedIn, err := s.usedIn(ctx, itemID)
	if err != nil {
		return nil, err
	}
	now, err := s.q.ItemVariantsNow(ctx, db.ItemVariantsNowParams{ItemID: itemID, HouseKey: house})
	if err != nil {
		return nil, err
	}
	updated, err := s.updatedAt(ctx, house, now)
	if err != nil {
		return nil, err
	}
	step, history, err := s.history(ctx, house, itemID)
	if err != nil {
		return nil, err
	}
	worth, err := s.worth(ctx, house, itemID)
	if err != nil {
		return nil, err
	}
	sales, err := s.sales(ctx, house, itemID, step == "hour")
	if err != nil {
		return nil, err
	}
	return &ItemDetail{
		ItemBase:  ItemBase{ID: item.ID, Name: item.Name, Quality: item.Quality, IconURL: item.IconUrl},
		ItemClass: item.ItemClass, ItemLevel: item.ItemLevel, RequiredLevel: item.RequiredLevel,
		VendorPays: item.VendorPays, UsedIn: usedIn,
		UpdatedAt: updated, HistoryStep: step, Variants: variants(now, history, worth, sales),
	}, nil
}

// usedIn returns what recipes make from an item, if it's a weapon or armor.
func (s *Site) usedIn(ctx context.Context, itemID int32) ([]ItemBase, error) {
	rows, err := s.q.GearUsedIn(ctx, itemID)
	out := make([]ItemBase, len(rows))
	for i, r := range rows {
		out[i] = ItemBase{ID: r.ID, Name: r.Name, Quality: r.Quality, IconURL: r.IconUrl}
	}
	return out, err
}

// Tooltip returns an item's tooltip.
func (s *Site) Tooltip(ctx context.Context, itemID int32) (*Tooltip, error) {
	row, err := s.q.ItemPreview(ctx, itemID)
	if err != nil {
		return nil, notFound(err)
	}
	lines, err := catalog.TooltipLines(row.Preview)
	if err != nil {
		return nil, fmt.Errorf("item %d: %w", itemID, err)
	}
	return &Tooltip{Lines: lines, BonusStats: row.BonusStats}, nil
}

// worth returns what an item is worth, by variant.
func (s *Site) worth(ctx context.Context, house int16, itemID int32) (map[string]*Worth, error) {
	rows, err := s.q.ItemWorth(ctx, db.ItemWorthParams{ItemID: itemID, HouseKey: house})
	out := make(map[string]*Worth, len(rows))
	for _, r := range rows {
		if r.UnitsSold != nil {
			out[r.VariantKey] = &Worth{Price: r.SaleMedian, Sold: *r.UnitsSold}
		}
	}
	return out, err
}

// sales returns what an item sold lately, by variant.
func (s *Site) sales(ctx context.Context, house int16, itemID int32, commodity bool) (map[string]*Sales, error) {
	rows, err := s.q.ItemSales(ctx, db.ItemSalesParams{
		HouseKey: house, ItemID: itemID, Commodity: commodity, Since: dateOf(time.Now().AddDate(0, 0, -salesDays)),
	})
	out := make(map[string]*Sales, len(rows))
	for _, r := range rows {
		out[r.VariantKey] = &Sales{Days: r.Days, Sold: r.Sold, Unknown: r.Unknown, Added: r.Added}
	}
	return out, err
}

// updatedAt is when the current prices were seen, or for an item that isn't
// listed, when the house was last looked at. A house without data isn't found.
func (s *Site) updatedAt(ctx context.Context, house int16, now []db.ItemVariantsNowRow) (time.Time, error) {
	if len(now) > 0 {
		return now[0].ObservedAt, nil
	}
	at, err := s.q.LastHour(ctx, house)
	return at, notFound(err)
}

// history returns an item's history by variant: hourly for commodities, which
// have no variants, and daily for everything else.
func (s *Site) history(ctx context.Context, house int16, itemID int32) (step string, byVariant map[string][]HistoryPoint, err error) {
	hourly, err := s.q.IsHourly(ctx, db.IsHourlyParams{HouseKey: house, ItemID: itemID})
	if err != nil {
		return "", nil, err
	}
	if hourly {
		rows, err := s.q.ItemHours(ctx, db.ItemHoursParams{HouseKey: house, ItemID: itemID})
		return "hour", map[string][]HistoryPoint{"": hourPoints(rows)}, err
	}
	days, err := s.q.SiteDays(ctx, db.SiteDaysParams{HouseKey: house, Since: historyStart()})
	if err != nil {
		return "", nil, err
	}
	rows, err := s.q.ItemDays(ctx, db.ItemDaysParams{HouseKey: house, ItemID: itemID, Since: historyStart()})
	return "day", dayPoints(days, rows), err
}

func hourPoints(rows []db.ItemHoursRow) []HistoryPoint {
	out := make([]HistoryPoint, len(rows))
	for i, r := range rows {
		out[i] = HistoryPoint{At: r.ObservedAt.UTC().Format(time.RFC3339), Low: r.Low, Units: r.Units}
	}
	return out
}

// dayPoints gives each variant a point for every day the house has gear data.
func dayPoints(days []db.SiteDaysRow, rows []db.ItemDaysRow) map[string][]HistoryPoint {
	byDay := map[string]map[time.Time]db.ItemDaysRow{}
	for _, r := range rows {
		if byDay[r.VariantKey] == nil {
			byDay[r.VariantKey] = map[time.Time]db.ItemDaysRow{}
		}
		byDay[r.VariantKey][r.Day.Time] = r
	}
	out := map[string][]HistoryPoint{}
	for key, listed := range byDay {
		for _, d := range days {
			if d.RegularHours == 0 {
				continue
			}
			r := listed[d.Day.Time] // zero if it wasn't listed that day
			out[key] = append(out[key], HistoryPoint{At: d.Day.Time.Format(time.DateOnly), Low: r.Low, Units: r.Units})
		}
	}
	return out
}

// variants joins what's listed now with the history and what it's worth. A
// variant may be only listed or only have history.
func variants(now []db.ItemVariantsNowRow, history map[string][]HistoryPoint, worth map[string]*Worth, sales map[string]*Sales) []Variant {
	out := []Variant{}
	listed := map[string]bool{}
	for _, n := range now {
		listed[n.VariantKey] = true
		out = append(out, Variant{
			Key: n.VariantKey, Low: n.Low, Median: n.Median, Worth: worth[n.VariantKey], Sales: sales[n.VariantKey], Units: n.Units, Listings: n.Listings,
			Ladder: ladderSteps(n.LadderPrice, n.LadderUnits), History: orEmpty(history[n.VariantKey]),
		})
	}
	for key, points := range history {
		if !listed[key] {
			out = append(out, Variant{Key: key, Worth: worth[key], Sales: sales[key], Ladder: []LadderStep{}, History: orEmpty(points)})
		}
	}
	slices.SortFunc(out, func(a, b Variant) int {
		return cmp.Or(cmp.Compare(priceOrMax(a.Low), priceOrMax(b.Low)), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func ladderSteps(prices, units []int64) []LadderStep {
	out := make([]LadderStep, min(len(prices), len(units)))
	for i := range out {
		out[i] = LadderStep{Price: prices[i], Units: units[i]}
	}
	return out
}

// orEmpty makes nil encode as [] instead of null.
func orEmpty(points []HistoryPoint) []HistoryPoint {
	if points == nil {
		return []HistoryPoint{}
	}
	return points
}

func priceOrMax(p *int64) int64 {
	if p == nil {
		return math.MaxInt64
	}
	return *p
}
