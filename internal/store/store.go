// Package store is the Postgres access layer: connecting, schema migrations,
// role logins and partition maintenance. Every service reads its connection
// string from DATABASE_URL, so docker and hosted Postgres differ only in config.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/jeremydwelch/wow-forever-ah/migrations"
)

// Service roles, created NOLOGIN by the migrations.
const (
	RoleScraper  = "ah_scraper"
	RoleCatalog  = "ah_catalog"
	RoleAnalyzer = "ah_analyzer"
	RoleAPI      = "ah_api"
)

// ServiceRoles maps each service role to the environment variable holding its
// login password.
var ServiceRoles = []struct{ Role, PasswordEnv string }{
	{RoleScraper, "AH_SCRAPER_DB_PASSWORD"},
	{RoleCatalog, "AH_CATALOG_DB_PASSWORD"},
	{RoleAnalyzer, "AH_ANALYZER_DB_PASSWORD"},
	{RoleAPI, "AH_API_DB_PASSWORD"},
}

// Open connects a pool and checks the connection. maxConns <= 0 keeps the
// pgxpool default.
func Open(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx parse errors can echo the URL, password included.
		return nil, errors.New("invalid database URL")
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connecting: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connecting: %w", err)
	}
	return pool, nil
}

// Migrate applies all pending migrations. It must run as the database owner.
// A session advisory lock keeps two migrators from running at once.
func Migrate(ctx context.Context, pool *pgxpool.Pool) ([]*goose.MigrationResult, error) {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := newProvider(db)
	if err != nil {
		return nil, err
	}
	return p.Up(ctx)
}

// MigrationStatus reports each migration and whether it is applied.
func MigrationStatus(ctx context.Context, pool *pgxpool.Pool) ([]*goose.MigrationStatus, error) {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := newProvider(db)
	if err != nil {
		return nil, err
	}
	return p.Status(ctx)
}

func newProvider(db *sql.DB) (*goose.Provider, error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
}

// SetRolePassword lets a service role log in with password. It must run as
// the database owner (or a role with CREATEROLE). The password is sent as a
// bind parameter and quoted server-side; it's never logged here.
func SetRolePassword(ctx context.Context, pool *pgxpool.Pool, role, password string) error {
	if password == "" {
		return fmt.Errorf("empty password for %s", role)
	}
	var stmt string
	if err := pool.QueryRow(ctx, `SELECT format('ALTER ROLE %I LOGIN PASSWORD %L', $1::text, $2::text)`,
		role, password).Scan(&stmt); err != nil {
		return fmt.Errorf("building ALTER ROLE for %s: %w", role, err)
	}
	if _, err := pool.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("setting password for %s: %w", role, err)
	}
	return nil
}

// Querier is satisfied by *pgxpool.Pool, *pgx.Conn and pgx.Tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// EnsureListingPartitions creates any missing daily partitions of
// raw.listing_versions for the UTC days [from, from+days). It returns the
// partitions it created.
func EnsureListingPartitions(ctx context.Context, q Querier, from time.Time, days int) ([]string, error) {
	day := from.UTC().Format(time.DateOnly)
	return queryStrings(ctx, q, `SELECT raw.ensure_listing_partitions($1::date, $2)`, day, days)
}

// ApplyRetention drops raw partitions and snapshot rows older than the
// raw_retention_days setting. It returns the partitions it dropped.
func ApplyRetention(ctx context.Context, q Querier) ([]string, error) {
	return queryStrings(ctx, q, `SELECT raw.apply_retention()`)
}

func queryStrings(ctx context.Context, q Querier, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}
