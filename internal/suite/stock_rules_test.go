package suite

import (
	"testing"

	"flintsoftware.vn/flint-kho/internal/inventory/app"
)

func TestCancelledCountLeavesTheAverage(t *testing.T) {
	s := store(t, nil)
	s.receive(10, 100)
	c := s.doc("count", L{M{"item_id": s.A, "actual_qty": 20}})
	s.receive(20, 400) // (20*100 + 20*400) / 40
	s.holds(40, 250)
	s.cancel(c)
	s.holds(30, 300) // 10 at 100 and 20 at 400
}

func TestHugeDocumentsAreRefused(t *testing.T) {
	s := store(t, nil)
	s.fails(s.tryDoc("receipt", L{M{"item_id": s.A, "qty": 1e9, "unit_cost": 1e13}}), 400, "quá lớn")
}

// A receipt that was still a draft when its goods were retired: what is on the shelf stays in sight.
func TestStockOfRetiredGoodsIsListed(t *testing.T) {
	s := store(t, nil)
	s.do("PUT", "/api/items/"+s.A, M{"name": "A", "unit": "Cái", "price": 100, "active": false})
	same(s, len(get[[]app.StockRow](s, "/api/stock")), 1)
	s.receive(2, 5)
	same(s, len(get[[]app.StockRow](s, "/api/stock")), 2)
	same(s, get[*app.Overview](s, "/api/overview").StockValue, 10)
}

func TestLongNumbersAreNotCountedOn(t *testing.T) {
	s := store(t, nil)
	s.add("/api/items", M{"name": "x", "unit": "Cái", "code": "HH99999999999999999999999"})
	same(s, s.item(s.add("/api/items", M{"name": "y", "unit": "Cái"})).Code, "HH0003")
	same(s, s.item(s.add("/api/items", M{"name": "z", "unit": "Cái"})).Code, "HH0004")
}
