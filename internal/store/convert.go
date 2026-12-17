package store

import (
	"fmt"
	"math"
	"time"
)

// Small conversions between Go values and column types, shared by the stores.

func toInt16(v int64, field string) (int16, error) {
	if v < math.MinInt16 || v > math.MaxInt16 {
		return 0, fmt.Errorf("%s %d out of range", field, v)
	}
	return int16(v), nil
}

func toInt32(v int64, field string) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%s %d out of range", field, v)
	}
	return int32(v), nil
}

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
