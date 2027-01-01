package store

import (
	"math"
	"time"
)

// Small conversions between Go values and column types, shared by the stores.

// nilIfEmpty maps "" to SQL NULL.
func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nilIfZero maps the zero time to SQL NULL.
func nilIfZero(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// clampInt32 limits a count to what an int32 query parameter holds.
func clampInt32(n int) int32 {
	return int32(max(min(n, math.MaxInt32), 0))
}
