// Package narrow fits the API's 64-bit numbers into smaller database columns.
package narrow

import (
	"errors"
	"fmt"
	"math"
)

// ErrOutOfRange means a number is too big for its column.
var ErrOutOfRange = errors.New("out of range")

// Int16 narrows v to a smallint. field names it in the error.
func Int16(v int64, field string) (int16, error) {
	if v < math.MinInt16 || v > math.MaxInt16 {
		return 0, fmt.Errorf("%s %d: %w", field, v, ErrOutOfRange)
	}
	return int16(v), nil
}

// Int32 narrows v to an integer. field names it in the error.
func Int32(v int64, field string) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%s %d: %w", field, v, ErrOutOfRange)
	}
	return int32(v), nil
}
