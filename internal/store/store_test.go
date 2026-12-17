package store_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

const insufficientPrivilege = "42501"

func TestMigrateIsIdempotent(t *testing.T) {
	pool := storetest.New(t)
	ctx := context.Background()

	res, err := store.Migrate(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Errorf("second migrate applied %d migrations, want 0", len(res))
	}
	status, err := store.MigrationStatus(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range status {
		if s.State != "applied" {
			t.Errorf("migration %d is %s", s.Source.Version, s.State)
		}
	}
}

// seed creates a partition for today plus one house, snapshot and listing
// version, as the owner. It returns the house key and snapshot ID.
func seed(t *testing.T, pool *pgxpool.Pool) (houseKey int16, snapshotID int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := store.EnsureListingPartitions(ctx, pool, time.Now(), 2); err != nil {
		t.Fatal(err)
	}
	err := pool.QueryRow(ctx, `
		INSERT INTO raw.houses (region, house_id, api_name, faction, first_seen, last_seen)
		VALUES ('us', 114, 'Horde Auction House', 'Horde', now(), now()) RETURNING house_key`).Scan(&houseKey)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO raw.snapshots (house_key, kind, fetched_via_ruleset, fetched_at, row_count, payload_sha256, status)
		VALUES ($1, 'c', 2, now(), 1, '\x00', 'ok') RETURNING id`, houseKey).Scan(&snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO raw.listing_versions (house_key, kind, listing_id, item_id, quantity, unit_price, time_left,
		                                  valid_from_snapshot, observed_from)
		VALUES ($1, 'c', 1001, 2589, 20, 55, 3, $2, now())`, houseKey, snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	return houseKey, snapshotID
}

// asRole runs sql as role inside a transaction that is always rolled back,
// and returns the SQLSTATE of the error ("" on success).
func asRole(t *testing.T, pool *pgxpool.Pool, role, sql string) string {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, sql)
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &pgErr):
		return pgErr.Code
	default:
		t.Fatalf("%s: %v", sql, err)
		return ""
	}
}

func TestRolePrivileges(t *testing.T) {
	pool := storetest.New(t)
	houseKey, snapID := seed(t, pool)
	var partition string
	if err := pool.QueryRow(context.Background(), `
		SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'raw.listing_versions'::regclass ORDER BY 1 LIMIT 1`).Scan(&partition); err != nil {
		t.Fatal(err)
	}

	ok, denied := "", insufficientPrivilege
	tests := []struct {
		role, sql, want string
	}{
		// The analyzer must not be able to change raw data in any way.
		{store.RoleAnalyzer, `SELECT count(*) FROM raw.listing_versions`, ok},
		{store.RoleAnalyzer, `SELECT count(*) FROM raw.snapshots`, ok},
		{store.RoleAnalyzer, fmt.Sprintf(`INSERT INTO raw.snapshots (house_key, kind, fetched_via_ruleset, fetched_at, row_count, payload_sha256, status) VALUES (%d, 'r', 2, now(), 0, '\x00', 'empty')`, houseKey), denied},
		{store.RoleAnalyzer, `UPDATE raw.listing_versions SET quantity = 1`, denied},
		{store.RoleAnalyzer, `UPDATE raw.listing_versions SET valid_to_snapshot = 1`, denied},
		{store.RoleAnalyzer, `DELETE FROM raw.houses`, denied},
		{store.RoleAnalyzer, `TRUNCATE raw.listing_versions`, denied},
		{store.RoleAnalyzer, `DROP TABLE raw.` + partition, denied},
		{store.RoleAnalyzer, `SELECT raw.apply_retention()`, denied},
		{store.RoleAnalyzer, `SELECT raw.ensure_listing_partitions(current_date, 1)`, denied},
		{store.RoleAnalyzer, `UPDATE app.settings SET value = '1'`, denied},
		{store.RoleAnalyzer, `CREATE TABLE raw.sneaky (x int)`, denied},

		// The scraper inserts and closes versions but can't rewrite or delete.
		{store.RoleScraper, `INSERT INTO raw.houses (region, house_id, first_seen, last_seen) VALUES ('us', 999, now(), now())`, ok},
		{store.RoleScraper, `UPDATE raw.houses SET last_seen = now()`, ok},
		{store.RoleScraper, `UPDATE raw.houses SET house_id = 1`, denied},
		{store.RoleScraper, fmt.Sprintf(`UPDATE raw.listing_versions SET valid_to_snapshot = %d, observed_to = now()`, snapID), ok},
		{store.RoleScraper, `UPDATE raw.listing_versions SET quantity = 1`, denied},
		{store.RoleScraper, `UPDATE raw.snapshots SET status = 'ok'`, denied},
		{store.RoleScraper, `DELETE FROM raw.listing_versions`, denied},
		{store.RoleScraper, `DELETE FROM raw.snapshots`, denied},
		{store.RoleScraper, `TRUNCATE raw.snapshots`, denied},
		{store.RoleScraper, `DROP TABLE raw.` + partition, denied},
		{store.RoleScraper, `SELECT raw.ensure_listing_partitions(current_date, 1)`, ok},
		{store.RoleScraper, `SELECT raw.apply_retention()`, ok},
		{store.RoleScraper, `SELECT count(*) FROM app.settings`, ok},
		{store.RoleScraper, `UPDATE app.settings SET value = '2'`, denied},

		// The catalog service only reads listings (to find unknown item IDs).
		{store.RoleCatalog, `SELECT DISTINCT item_id FROM raw.listing_versions`, ok},
		{store.RoleCatalog, `SELECT count(*) FROM raw.snapshots`, denied},
		{store.RoleCatalog, `INSERT INTO raw.houses (region, house_id, first_seen, last_seen) VALUES ('us', 997, now(), now())`, denied},
		{store.RoleCatalog, `UPDATE raw.listing_versions SET valid_to_snapshot = 1`, denied},
		{store.RoleCatalog, `SELECT raw.apply_retention()`, denied},
		{store.RoleCatalog, `SELECT count(*) FROM app.settings`, ok},
		{store.RoleCatalog, `UPDATE app.settings SET value = '2'`, denied},

		// The API reads house freshness, not listings, and edits app state.
		{store.RoleAPI, `SELECT count(*) FROM raw.houses`, ok},
		{store.RoleAPI, `SELECT count(*) FROM raw.snapshots`, ok},
		{store.RoleAPI, `SELECT count(*) FROM raw.listing_versions`, denied},
		{store.RoleAPI, `INSERT INTO raw.houses (region, house_id, first_seen, last_seen) VALUES ('us', 998, now(), now())`, denied},
		{store.RoleAPI, `UPDATE app.settings SET value = '30' WHERE key = 'raw_retention_days'`, ok},
		{store.RoleAPI, `INSERT INTO app.house_rulesets (region, house_id, ruleset_id, confirmed_by, confirmed_at) VALUES ('us', 113, 1, 'test', now())`, ok},
		{store.RoleAPI, `SELECT raw.apply_retention()`, denied},
	}
	for _, tt := range tests {
		t.Run(tt.role+": "+tt.sql, func(t *testing.T) {
			if got := asRole(t, pool, tt.role, tt.sql); got != tt.want {
				t.Errorf("SQLSTATE %q, want %q", got, tt.want)
			}
		})
	}
}

// Future tables in catalog and derived get their grants from default
// privileges set in the first migration.
func TestDefaultPrivilegesForNewTables(t *testing.T) {
	pool := storetest.New(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `CREATE TABLE derived.t (x int); CREATE TABLE catalog.t (x int)`); err != nil {
		t.Fatal(err)
	}
	ok, denied := "", insufficientPrivilege
	for _, tt := range []struct{ role, sql, want string }{
		{store.RoleAnalyzer, `INSERT INTO derived.t VALUES (1)`, ok},
		{store.RoleAnalyzer, `TRUNCATE derived.t`, ok},
		{store.RoleAnalyzer, `INSERT INTO catalog.t VALUES (1)`, denied},
		{store.RoleCatalog, `INSERT INTO catalog.t VALUES (1)`, ok},
		{store.RoleCatalog, `DELETE FROM catalog.t`, ok},
		{store.RoleCatalog, `SELECT count(*) FROM derived.t`, denied},
		{store.RoleScraper, `SELECT count(*) FROM catalog.t`, denied},
		{store.RoleScraper, `INSERT INTO catalog.t VALUES (1)`, denied},
		{store.RoleScraper, `SELECT count(*) FROM derived.t`, denied},
		{store.RoleAPI, `SELECT count(*) FROM derived.t`, ok},
		{store.RoleAPI, `INSERT INTO derived.t VALUES (1)`, denied},
		{store.RoleAPI, `SELECT count(*) FROM catalog.t`, ok},
	} {
		if got := asRole(t, pool, tt.role, tt.sql); got != tt.want {
			t.Errorf("%s: %s: SQLSTATE %q, want %q", tt.role, tt.sql, got, tt.want)
		}
	}
}

func partitions(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'raw.listing_versions'::regclass ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestEnsureListingPartitions(t *testing.T) {
	pool := storetest.New(t)
	ctx := context.Background()
	day := time.Date(2027, 1, 30, 23, 0, 0, 0, time.FixedZone("PST", -8*3600)) // 2027-01-31 UTC

	created, err := store.EnsureListingPartitions(ctx, pool, day, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"listing_versions_20270131", "listing_versions_20270201"}
	if !slices.Equal(created, want) {
		t.Errorf("created %v, want %v", created, want)
	}
	again, err := store.EnsureListingPartitions(ctx, pool, day, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again, []string{"listing_versions_20270202"}) {
		t.Errorf("second call created %v, want only the new day", again)
	}

	// Bounds are UTC midnights: 23:59:59Z on Jan 31 lands in the Jan 31
	// partition, 00:00Z Feb 1 in the next.
	for ts, wantPart := range map[string]string{
		"2027-01-31 23:59:59+00": "listing_versions_20270131",
		"2027-02-01 00:00:00+00": "listing_versions_20270201",
	} {
		var got string
		err := pool.QueryRow(ctx, `
			WITH ins AS (
				INSERT INTO raw.listing_versions (house_key, kind, listing_id, item_id, quantity, time_left, valid_from_snapshot, observed_from)
				VALUES (1, 'r', 1, 1, 1, 1, 1, $1::timestamptz) RETURNING tableoid)
			SELECT tableoid::regclass::text FROM ins`, ts).Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		if got != "raw."+wantPart {
			t.Errorf("%s went to %s, want raw.%s", ts, got, wantPart)
		}
	}

	if _, err := store.EnsureListingPartitions(ctx, pool, day, 32); err == nil {
		t.Error("32 days: want error")
	}
}

func TestApplyRetention(t *testing.T) {
	pool := storetest.New(t)
	ctx := context.Background()
	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)

	// Partitions for the 40 days up to and including today.
	if _, err := store.EnsureListingPartitions(ctx, pool, today.AddDate(0, 0, -39), 20); err != nil {
		t.Fatal(err)
	}
	if _, err := store.EnsureListingPartitions(ctx, pool, today.AddDate(0, 0, -19), 20); err != nil {
		t.Fatal(err)
	}
	var houseKey int16
	if err := pool.QueryRow(ctx, `
		INSERT INTO raw.houses (region, house_id, first_seen, last_seen)
		VALUES ('us', 114, now(), now()) RETURNING house_key`).Scan(&houseKey); err != nil {
		t.Fatal(err)
	}
	// One snapshot per day, at noon UTC.
	for d := 0; d < 40; d++ {
		if _, err := pool.Exec(ctx, `
			INSERT INTO raw.snapshots (house_key, kind, fetched_via_ruleset, fetched_at, row_count, payload_sha256, status)
			VALUES ($1, 'r', 2, $2, 0, '\x00', 'empty')`, houseKey, today.AddDate(0, 0, -d).Add(12*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	// The scraper calls it, through the SECURITY DEFINER function.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+store.RoleScraper); err != nil {
		t.Fatal(err)
	}
	dropped, err := store.ApplyRetention(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	// Cutoff = midnight UTC 30 days ago; partitions ending at or before it go.
	cutoff := today.AddDate(0, 0, -30)
	var wantDropped []string
	for d := today.AddDate(0, 0, -39); d.Before(cutoff); d = d.AddDate(0, 0, 1) {
		wantDropped = append(wantDropped, "listing_versions_"+d.Format("20060102"))
	}
	slices.Sort(dropped)
	if !slices.Equal(dropped, wantDropped) {
		t.Errorf("dropped %v\nwant %v", dropped, wantDropped)
	}
	if got := partitions(t, pool); len(got) != 31 || got[0] != "listing_versions_"+cutoff.Format("20060102") {
		t.Errorf("%d partitions left, first %v; want 31 (cutoff day through today)", len(got), got[:1])
	}
	var oldest time.Time
	var n int
	if err := pool.QueryRow(ctx, `SELECT min(fetched_at), count(*) FROM raw.snapshots`).Scan(&oldest, &n); err != nil {
		t.Fatal(err)
	}
	if oldest.Before(cutoff) || n != 31 {
		t.Errorf("snapshots: %d left, oldest %v; want 31, none before %v", n, oldest, cutoff)
	}

	// Running it again is a no-op.
	if again, err := store.ApplyRetention(ctx, pool); err != nil || len(again) != 0 {
		t.Errorf("second run: dropped %v, err %v", again, err)
	}
}

func TestApplyRetentionGuards(t *testing.T) {
	pool := storetest.New(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `UPDATE app.settings SET value = '1' WHERE key = 'raw_retention_days'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyRetention(ctx, pool); err == nil {
		t.Error("raw_retention_days = 1: want error")
	}
	if _, err := pool.Exec(ctx, `UPDATE app.settings SET value = 'null' WHERE key = 'raw_retention_days'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.EnsureListingPartitions(ctx, pool, time.Now().AddDate(0, 0, -400), 1); err != nil {
		t.Fatal(err)
	}
	if dropped, err := store.ApplyRetention(ctx, pool); err != nil || len(dropped) != 0 {
		t.Errorf("null retention: dropped %v, err %v; want nothing dropped", dropped, err)
	}
	if _, err := pool.Exec(ctx, `SELECT raw.apply_retention(now() + interval '1 year')`); err == nil {
		t.Error("p_now in the future: want error")
	}
}

func TestSetRolePassword(t *testing.T) {
	pool := storetest.New(t)
	ctx := context.Background()

	// A throwaway role: the service roles are cluster-wide, and changing their
	// passwords could break a dev database on the same server.
	role := fmt.Sprintf("ah_test_login_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{role}.Sanitize())
	})
	password := `it's "quoted" \ and; DROP ROLE x; --`
	if err := store.SetRolePassword(ctx, pool, role, password); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(role, password)
	u.Path = "/" + dbname
	conn, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatalf("logging in with the new password: %v", err)
	}
	conn.Close(ctx)

	if err := store.SetRolePassword(ctx, pool, role, ""); err == nil {
		t.Error("empty password: want error")
	}
}
