package domain

import "testing"

// Rules can be tested without a database: this is the average cost on its own.
func TestAverageCost(t *testing.T) {
	card := NewStockCard(ItemRef{ID: "a", Cost: 10}, []Balance{{WarehouseID: "w", Qty: 3}}, Policy{Precision: 2})
	card.AverageIn(4, 11) // (3*10 + 4*11) / 7 = 10.57
	if card.Cost != 11 {
		t.Fatalf("cost is %d", card.Cost)
	}
	if err := card.move("w", 4, 11, "", false); err != nil {
		t.Fatal(err)
	}
	card.AverageOut(4, 11, nil)
	if card.Cost != 11 || len(card.Pending()) != 1 || card.At("w") != 7 {
		t.Fatalf("cost %d, %d movements, stock %v", card.Cost, len(card.Pending()), card.At("w"))
	}
	if err := card.move("w", -8, 11, "", false); err == nil || card.At("w") != 7 {
		t.Fatal("stock went below zero")
	}
}
