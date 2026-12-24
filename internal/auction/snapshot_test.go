package auction

import "testing"

func TestChangesEmpty(t *testing.T) {
	if !(Changes{}).Empty() {
		t.Error("zero Changes not empty")
	}
	if (Changes{Close: []int64{1}}).Empty() || (Changes{Insert: []Listing{{ID: 1}}}).Empty() {
		t.Error("non-zero Changes reported empty")
	}
}
