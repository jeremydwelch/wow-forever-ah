package store_test

import (
	"context"
	"fmt"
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

const ensureDerived = `SELECT derived.ensure_partitions($1::date, $2)`

func TestAnalyzerPrivileges(t *testing.T) {
	pool := storetest.New(t)
	_, snapID := seed(t, pool)
	names(t, pool, ensureDerived, time.Now().UTC().Format(time.DateOnly), 1)
	if _, err := pool.Exec(context.Background(), `INSERT INTO app.analysis_runs (analysis_version, started_at) VALUES (1, now())`); err != nil {
		t.Fatal(err)
	}

	progress := fmt.Sprintf(`INSERT INTO app.snapshot_progress SELECT %d, 1, run_id, now() FROM app.analysis_runs`, snapID)
	outcome := `INSERT INTO derived.listing_outcomes (snapshot_id, listing_id, observed_at, est_sold_qty, house_key, analysis_version, confidence, kind, outcome)
		VALUES (1, 1, now(), %d, 1, 1, 1, 'c', '%s')`
	ok, denied, badValue := "", insufficientPrivilege, "23514"
	for _, tt := range []struct{ role, sql, want string }{
		{store.RoleAnalyzer, `INSERT INTO app.analysis_runs (analysis_version, started_at) VALUES (1, now())`, ok},
		{store.RoleAnalyzer, `UPDATE app.analysis_runs SET status = 'ok', finished_at = now()`, ok},
		{store.RoleAnalyzer, `UPDATE app.analysis_runs SET status = 'ok'`, badValue},
		{store.RoleAnalyzer, `UPDATE app.analysis_runs SET started_at = now()`, denied},
		{store.RoleAnalyzer, `DELETE FROM app.analysis_runs`, denied},
		{store.RoleAnalyzer, progress, ok},
		{store.RoleAnalyzer, `DELETE FROM app.snapshot_progress`, ok},
		{store.RoleAnalyzer, fmt.Sprintf(outcome, 5, "s"), ok},
		{store.RoleAnalyzer, fmt.Sprintf(outcome, 0, "s"), badValue},
		{store.RoleAnalyzer, fmt.Sprintf(outcome, 5, "e"), badValue},
		{store.RoleAnalyzer, `SELECT derived.ensure_partitions(current_date, 2)`, ok},
		{store.RoleAnalyzer, `SELECT derived.apply_retention()`, ok},
		{store.RoleAnalyzer, `DROP TABLE derived.listing_outcomes`, denied},

		{store.RoleAPI, `SELECT count(*) FROM app.analysis_runs, app.snapshot_progress, derived.item_stats_snapshot`, ok},
		{store.RoleAPI, progress, denied},
		{store.RoleAPI, `SELECT derived.apply_retention()`, denied},
		{store.RoleScraper, `SELECT count(*) FROM app.snapshot_progress`, denied},
		{store.RoleScraper, `SELECT derived.ensure_partitions(current_date, 1)`, denied},
	} {
		if got := asRole(t, pool, tt.role, tt.sql); got != tt.want {
			t.Errorf("%s: %s: SQLSTATE %q, want %q", tt.role, tt.sql, got, tt.want)
		}
	}
}

func TestEnsureDerivedPartitions(t *testing.T) {
	analyzer := storetest.AsRole(t, storetest.New(t), store.RoleAnalyzer)
	want := []string{"item_stats_snapshot_20270131", "item_stats_snapshot_20270201", "listing_outcomes_20270131", "listing_outcomes_20270201"}
	if got := names(t, analyzer, ensureDerived, "2027-01-31", 2); !slices.Equal(got, want) {
		t.Errorf("created %v, want %v", got, want)
	}
	want = []string{"item_stats_snapshot_20270202", "listing_outcomes_20270202"}
	if got := names(t, analyzer, ensureDerived, "2027-01-31", 3); !slices.Equal(got, want) {
		t.Errorf("second call created %v, want only the new day", got)
	}

	// Bounds are UTC midnights, whatever the session's time zone.
	got := names(t, analyzer, `
		INSERT INTO derived.item_stats_snapshot (snapshot_id, observed_at, total_qty, est_sold_qty, item_id, listing_count, house_key, analysis_version, variant_key)
		VALUES (1, '2027-01-31 23:59:59+00', 0, 0, 1, 0, 1, 1, ''), (2, '2027-02-01 00:00:00+00', 0, 0, 1, 0, 1, 1, '')
		RETURNING tableoid::regclass::text`)
	want = []string{"derived.item_stats_snapshot_20270131", "derived.item_stats_snapshot_20270201"}
	if !slices.Equal(got, want) {
		t.Errorf("rows went to %v, want %v", got, want)
	}
	if _, err := analyzer.Exec(context.Background(), ensureDerived, "2027-01-31", 32); err == nil {
		t.Error("32 days: want error")
	}
}

func TestDerivedRetention(t *testing.T) {
	pool := storetest.New(t)
	analyzer := storetest.AsRole(t, pool, store.RoleAnalyzer)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	names(t, pool, ensureDerived, today.AddDate(0, 0, -31).Format(time.DateOnly), 31)

	// Midnight 29 days ago is the cutoff, so days 30 and 31 go.
	var want []string
	for _, table := range []string{"item_stats_snapshot_", "listing_outcomes_"} {
		for _, ago := range []int{31, 30} {
			want = append(want, table+today.AddDate(0, 0, -ago).Format("20060102"))
		}
	}
	if got := names(t, analyzer, `SELECT derived.apply_retention()`); !slices.Equal(got, want) {
		t.Errorf("dropped %v, want %v", got, want)
	}
	if got := names(t, analyzer, `SELECT derived.apply_retention()`); len(got) != 0 {
		t.Errorf("second run dropped %v, want nothing", got)
	}
}

// Raw retention runs as the scraper's job and must not be blocked by progress
// rows.
func TestRawRetentionClearsProgress(t *testing.T) {
	pool := storetest.New(t)
	_, snapID := seed(t, pool)
	if _, err := pool.Exec(context.Background(), `
		WITH run AS (INSERT INTO app.analysis_runs (analysis_version, started_at) VALUES (1, now()) RETURNING run_id)
		INSERT INTO app.snapshot_progress SELECT $1, 1, run_id, now() FROM run`, snapID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE raw.snapshots SET fetched_at = now() - interval '40 days'`); err != nil {
		t.Fatal(err)
	}
	scraper := storetest.AsRole(t, pool, store.RoleScraper)
	if _, err := store.ApplyRetention(context.Background(), scraper); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM app.snapshot_progress`); n != 0 {
		t.Errorf("%d progress rows left, want 0", n)
	}
}
