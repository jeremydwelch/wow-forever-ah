package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

// names runs a query that returns one text column, sorted.
func names(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

const (
	ensureDerived = `SELECT derived.ensure_partitions($1::date, $2)`
	insertHour    = `INSERT INTO derived.item_hours (observed_at, units, units_near_low, units_new, item_id, listings, house_key)
		VALUES ($1, 0, 0, 0, 1, 0, 1) RETURNING tableoid::regclass::text`
	insertDay = `INSERT INTO derived.item_days (day, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key)
		VALUES ($1::date, 0, 0, 0, 1, 0, 1, 0, '') RETURNING tableoid::regclass::text`
)

func TestDerivedPrivileges(t *testing.T) {
	pool := storetest.New(t)
	names(t, pool, ensureDerived, "2027-01-31", 1)

	ok, denied := "", insufficientPrivilege
	for _, tt := range []struct{ role, sql, want string }{
		{store.RoleAnalyzer, `INSERT INTO derived.house_days VALUES (1, '2027-01-31', 24, 24, 1, now())`, ok},
		{store.RoleAnalyzer, `DELETE FROM derived.item_days`, ok},
		{store.RoleAnalyzer, `TRUNCATE derived.item_now`, ok},
		{store.RoleAnalyzer, `TRUNCATE derived.item_days`, denied},
		{store.RoleAnalyzer, `TRUNCATE derived.item_days_202701`, denied},
		{store.RoleAnalyzer, `TRUNCATE derived.house_days`, denied},
		{store.RoleAnalyzer, `TRUNCATE derived.worth_days`, denied},
		{store.RoleAnalyzer, `DROP TABLE derived.item_days`, denied},
		{store.RoleAnalyzer, `SELECT derived.ensure_partitions('2027-02-01', 2)`, ok},
		{store.RoleAnalyzer, `SELECT derived.apply_retention()`, ok},

		{store.RoleAPI, `SELECT count(*) FROM derived.item_now, derived.item_hours, derived.item_days, derived.house_hours, derived.house_days, derived.market_values, derived.worth_days, derived.craft_profits`, ok},
		{store.RoleAPI, `DELETE FROM derived.item_now`, denied},
		{store.RoleAPI, `SELECT derived.apply_retention()`, denied},
		{store.RoleScraper, `SELECT derived.ensure_partitions('2027-02-01', 1)`, denied},
	} {
		if got := asRole(t, pool, tt.role, tt.sql); got != tt.want {
			t.Errorf("%s: %s: SQLSTATE %q, want %q", tt.role, tt.sql, got, tt.want)
		}
	}
}

func TestEnsureDerivedPartitions(t *testing.T) {
	analyzer := storetest.AsRole(t, storetest.New(t), store.RoleAnalyzer)
	want := []string{"item_days_202701", "item_days_202702", "item_hours_20270131", "item_hours_20270201"}
	if got := names(t, analyzer, ensureDerived, "2027-01-31", 2); !slices.Equal(got, want) {
		t.Errorf("created %v, want %v", got, want)
	}
	want = []string{"item_hours_20270202"}
	if got := names(t, analyzer, ensureDerived, "2027-01-31", 3); !slices.Equal(got, want) {
		t.Errorf("second call created %v, want only the new day", got)
	}

	for _, tt := range []struct{ sql, at, want string }{
		{insertHour, "2027-01-31 23:59:59+00", "derived.item_hours_20270131"},
		{insertHour, "2027-02-01 00:00:00+00", "derived.item_hours_20270201"},
		{insertDay, "2027-01-31", "derived.item_days_202701"},
		{insertDay, "2027-02-28", "derived.item_days_202702"},
	} {
		var arg any = tt.at
		if tt.sql == insertHour {
			at, err := time.Parse("2006-01-02 15:04:05-07", tt.at)
			if err != nil {
				t.Fatal(err)
			}
			arg = at
		}
		if got := names(t, analyzer, tt.sql, arg); !slices.Equal(got, []string{tt.want}) {
			t.Errorf("row for %s went to %v, want %s", tt.at, got, tt.want)
		}
	}
	if _, err := analyzer.Exec(context.Background(), ensureDerived, "2027-01-31", 32); err == nil {
		t.Error("32 days: want error")
	}
}

func TestDerivedRetention(t *testing.T) {
	pool := storetest.New(t)
	analyzer := storetest.AsRole(t, pool, store.RoleAnalyzer)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	ago := func(days int) time.Time { return today.AddDate(0, 0, -days) }
	date := func(days int) string { return ago(days).Format(time.DateOnly) }
	for _, from := range []int{100, 60, 31} {
		names(t, pool, ensureDerived, date(from), 31)
	}
	for _, days := range []int{100, 41, 40, 30, 29} {
		names(t, analyzer, insertDay, date(days))
		mustExec(t, analyzer, `INSERT INTO derived.house_days VALUES (1, $1::date, 24, 24, 1, now())`, date(days))
		mustExec(t, analyzer, `INSERT INTO derived.house_hours VALUES (1, $1, 1, 1)`, ago(days))
		mustExec(t, analyzer, `INSERT INTO derived.worth_days VALUES (55, 5, $1::date, 1, 1, '')`, date(days))
	}

	// By default hours are kept 29 days and days have no limit.
	dropped := names(t, analyzer, `SELECT derived.apply_retention()`)
	if want := "item_hours_" + ago(30).Format("20060102"); !slices.Contains(dropped, want) {
		t.Errorf("dropped %v, want %s among them", dropped, want)
	}
	for _, name := range dropped {
		if name >= "item_hours_"+ago(29).Format("20060102") || name < "item_hours_" {
			t.Errorf("dropped %s, want only hours older than 29 days", name)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM derived.house_hours`); n != 1 {
		t.Errorf("%d house_hours left, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM derived.item_days`); n != 5 {
		t.Errorf("%d item_days left, want all 5", n)
	}

	// With a limit, whole months are dropped and the oldest is trimmed.
	mustExec(t, pool, `UPDATE app.settings SET value = '40' WHERE key = 'daily_stats_retention_days'`)
	if got, want := names(t, analyzer, `SELECT derived.apply_retention()`), "item_days_"+ago(100).Format("200601"); !slices.Contains(got, want) {
		t.Errorf("dropped %v, want %s among them", got, want)
	}
	for _, table := range []string{"item_days", "house_days", "worth_days"} {
		if n := count(t, pool, `SELECT count(*) FROM derived.`+table); n != 3 {
			t.Errorf("%d %s left, want 3", n, table)
		}
	}
}

// Sales are either not computed, none, or listed by price.
func TestItemDaysSales(t *testing.T) {
	pool := storetest.New(t)
	names(t, pool, ensureDerived, "2027-01-31", 1)
	const insert = `INSERT INTO derived.item_days (day, units, units_near_low, units_new, item_id, listings, house_key, hours_listed, variant_key,
		sold_units, sold_sure_units, unsold_units, unsold_value, unknown_units, sold_prices, sold_at_price)
		VALUES ('2027-01-31', 0, 0, 0, 1, 0, 1, 0, '', `
	ok, bad := "", "23514"
	for _, tt := range []struct{ name, values, want string }{
		{"not computed", `NULL, NULL, NULL, NULL, NULL, NULL, NULL`, ok},
		{"none sold", `0, 0, 0, 0, 0, NULL, NULL`, ok},
		{"sold", `10, 0, 0, 0, 0, '{5000,5500}', '{8,2}'`, ok},
		{"sold without prices", `10, 0, 0, 0, 0, NULL, NULL`, bad},
		{"prices without units", `10, 0, 0, 0, 0, '{5000}', NULL`, bad},
		{"uneven arrays", `10, 0, 0, 0, 0, '{5000,5500}', '{10}'`, bad},
		{"prices but none sold", `0, 0, 0, 0, 0, '{5000}', '{1}'`, bad},
		{"partly computed", `0, 0, NULL, 0, 0, NULL, NULL`, bad},
	} {
		if got := asRole(t, pool, store.RoleAnalyzer, insert+tt.values+`)`); got != tt.want {
			t.Errorf("%s: SQLSTATE %q, want %q", tt.name, got, tt.want)
		}
		mustExec(t, pool, `DELETE FROM derived.item_days`)
	}
}
