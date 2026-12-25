package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/store/db"
)

// ErrLocked means another run of the same job holds its lock.
var ErrLocked = errors.New("another run is in progress")

// Advisory lock keys: each job's name in ASCII.
const (
	catalogLock int64 = 0x636174616c6f67   // "catalog"
	scraperLock int64 = 0x7363726170657200 // "scraper", plus a byte for the region
	analyzeLock int64 = 0x616e616c797a6500 // "analyze", plus a byte for the region
)

// takeLock takes advisory lock key, or returns ErrLocked. The lock is held on
// one pooled connection until unlock is called (or the connection drops).
func takeLock(ctx context.Context, pool *pgxpool.Pool, key int64) (unlock func(), err error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	q := db.New(conn)
	ok, err := q.TryLock(ctx, key)
	if err != nil || !ok {
		conn.Release()
		if err == nil {
			err = ErrLocked
		}
		return nil, err
	}
	return func() {
		_, _ = q.Unlock(context.Background(), key)
		conn.Release()
	}, nil
}
