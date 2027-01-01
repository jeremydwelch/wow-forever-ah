package narrow

import (
	"errors"
	"math"
	"testing"
)

func TestInt16(t *testing.T) {
	for _, v := range []int64{0, -5, math.MaxInt16, math.MinInt16} {
		if got, err := Int16(v, "x"); err != nil || int64(got) != v {
			t.Errorf("Int16(%d) = %d, %v", v, got, err)
		}
	}
	for _, v := range []int64{math.MaxInt16 + 1, math.MinInt16 - 1} {
		if _, err := Int16(v, "x"); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("Int16(%d): got %v, want ErrOutOfRange", v, err)
		}
	}
}

func TestInt32(t *testing.T) {
	for _, v := range []int64{0, -5, math.MaxInt32, math.MinInt32} {
		if got, err := Int32(v, "x"); err != nil || int64(got) != v {
			t.Errorf("Int32(%d) = %d, %v", v, got, err)
		}
	}
	for _, v := range []int64{math.MaxInt32 + 1, math.MinInt32 - 1} {
		if _, err := Int32(v, "x"); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("Int32(%d): got %v, want ErrOutOfRange", v, err)
		}
	}
}
