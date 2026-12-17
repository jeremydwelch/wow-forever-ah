package catalog

import "testing"

func TestUnitPurchasePrice(t *testing.T) {
	tests := []struct {
		price int64
		qty   int32
		want  int64
	}{
		{3000, 1, 3000},
		{100, 5, 20}, // vials come in 5s
		{101, 5, 20}, // rounds down
		{50, 0, 50},  // no quantity: price as is
	}
	for _, tt := range tests {
		if got := (Item{PurchasePrice: tt.price, PurchaseQuantity: tt.qty}).UnitPurchasePrice(); got != tt.want {
			t.Errorf("%d for %d: got %d, want %d", tt.price, tt.qty, got, tt.want)
		}
	}
}
