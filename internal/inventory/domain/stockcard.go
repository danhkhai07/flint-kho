package domain

import (
	"flintsoftware.vn/flint-kho/internal/kernel"
)

type Policy struct {
	Precision     kernel.Precision
	AllowNegative bool
}

// StockCard is one item with its stock in every warehouse and its average cost (thẻ kho). All changes to stock go
// through it, so the balance and the list of movements cannot drift apart.
type StockCard struct {
	Item     ItemRef
	Cost     int64
	balances []Balance
	pending  []Movement
	policy   Policy
}

type Cards map[string]*StockCard

type Balance struct {
	WarehouseID string  `json:"warehouse_id"`
	Name        string  `json:"name"`
	Qty         float64 `json:"qty"`
}

// Movement is one line in the history of a card.
type Movement struct {
	ItemID        string  `json:"item_id"`
	WarehouseID   string  `json:"warehouse_id"`
	Delta         float64 `json:"delta"`
	BalanceAfter  float64 `json:"balance_after"`
	UnitCost      int64   `json:"unit_cost"`
	OccurredAt    string  `json:"occurred_at"`
	Reversal      bool    `json:"reversal"`
	ReceivedSince bool    `json:"received_since"` // read only: other goods came in after this one
}

// NewStockCard takes the stock of the item in every warehouse, also where it is zero.
func NewStockCard(item ItemRef, balances []Balance, policy Policy) *StockCard {
	return &StockCard{Item: item, Cost: item.Cost, balances: balances, policy: policy}
}

func (c *StockCard) at(warehouseID string) *Balance {
	for i := range c.balances {
		if c.balances[i].WarehouseID == warehouseID {
			return &c.balances[i]
		}
	}
	c.balances = append(c.balances, Balance{WarehouseID: warehouseID})
	return &c.balances[len(c.balances)-1]
}
func (c *StockCard) At(warehouseID string) float64 { return c.at(warehouseID).Qty }

func (c *StockCard) OnHand() float64 {
	var sum float64
	for _, b := range c.balances {
		sum += b.Qty
	}
	return c.policy.Precision.Round(sum)
}

// Pending returns the movements that still have to be stored.
func (c *StockCard) Pending() []Movement { return c.pending }

func (c *StockCard) move(warehouseID string, delta float64, unitCost int64, at string, reversal bool) error {
	b := c.at(warehouseID)
	after := c.policy.Precision.Round(b.Qty + delta)
	if after < 0 && !c.policy.AllowNegative {
		return kernel.Invalid("Không đủ tồn: %s %s tại %s chỉ còn %s.", c.Item.Code, c.Item.Name, b.Name, kernel.FormatNumber(b.Qty))
	}
	b.Qty = after
	c.pending = append(c.pending, Movement{ItemID: c.Item.ID, WarehouseID: warehouseID, Delta: c.policy.Precision.Round(delta),
		BalanceAfter: after, UnitCost: unitCost, OccurredAt: at, Reversal: reversal})
	return nil
}

func (c *StockCard) SetCost(cost int64) { c.Cost = cost }

// AverageIn works goods that are about to arrive into the average cost, which is one figure for all warehouses.
func (c *StockCard) AverageIn(qty, unitCost float64) {
	onHand := max(0, c.OnHand())
	if onHand+qty > 0 {
		c.Cost = kernel.Round((onHand*float64(c.Cost) + qty*unitCost) / (onHand + qty))
	} else {
		c.Cost = kernel.Round(unitCost)
	}
}

// AverageOut is the opposite: goods that came in at unitCost are about to leave as if they had never arrived.
// When nothing is left, or the sum makes no sense, the cost becomes fallback or stays.
func (c *StockCard) AverageOut(qty float64, unitCost int64, fallback *int64) {
	if left := c.policy.Precision.Round(c.OnHand() - qty); left > 0 {
		if back := kernel.Round(((left+qty)*float64(c.Cost) - qty*float64(unitCost)) / left); back >= 0 {
			c.Cost = back
			return
		}
	}
	if fallback != nil {
		c.Cost = *fallback
	}
}

// TakeBack puts goods on the shelf again at the cost they left with, or takes such a return back.
func (c *StockCard) TakeBack(warehouseID string, qty float64, cost int64, at string, undo bool) error {
	if undo {
		c.AverageOut(qty, cost, nil)
		qty = -qty
	} else {
		c.AverageIn(qty, float64(cost))
	}
	return c.move(warehouseID, qty, cost, at, undo)
}
