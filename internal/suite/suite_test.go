package suite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"flintsoftware.vn/flint-kho/internal/inventory/app"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/router"
	buying "flintsoftware.vn/flint-kho/internal/purchasing/app"
)

// These are the tests of the JavaScript release (flint-kho, test/kho.test.mjs), asked through the same API.

const testConfig = `{"labels":{"item":"Hàng hóa","itemShort":"hàng","warehouse":"Kho","supplier":"NCC"},"quantityDecimals":2,
	"paymentMethods":["Tiền mặt"],"issueReasons":[{"id":"sale","label":"Bán"},{"id":"internal","label":"i"},{"id":"production","label":"p"},{"id":"damage","label":"d"}]}`

type M = map[string]any
type L = []any

type shop struct {
	*testing.T
	*Suite
	w1, w2, A, B, sup string
}

func open(t *testing.T, change func(*config.Config), seed []byte) *shop {
	t.Helper()
	cfg, err := config.Parse([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(cfg)
	}
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := New(context.Background(), db, cfg, []byte(testConfig), seed)
	if err != nil {
		t.Fatal(err)
	}
	return &shop{T: t, Suite: s}
}

// store has two warehouses, two items and one supplier.
func store(t *testing.T, change func(*config.Config)) *shop {
	t.Helper()
	s := open(t, change, nil)
	s.w1, s.w2 = s.add("/api/warehouses", M{"name": "Một"}), s.add("/api/warehouses", M{"name": "Hai"})
	s.A, s.B = s.add("/api/items", M{"name": "A", "unit": "Cái", "price": 100}), s.add("/api/items", M{"name": "B", "unit": "Cái", "price": 100})
	s.sup = s.add("/api/suppliers", M{"name": "NCC"})
	return s
}

func (s *shop) call(method, target string, body any) router.Response {
	s.Helper()
	u, err := url.Parse(target)
	if err != nil {
		s.Fatal(err)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		s.Fatal(err)
	}
	if body == nil {
		raw = nil
	}
	return s.Router.Serve(context.Background(), &router.Request{Method: method, Path: u.Path, Query: u.Query(), Body: raw})
}

func (s *shop) do(method, target string, body any) router.Response {
	s.Helper()
	r := s.call(method, target, body)
	if r.Status >= 300 {
		s.Fatalf("%s %s: %d %v", method, target, r.Status, r.Body)
	}
	return r
}
func (s *shop) add(path string, body M) string {
	s.Helper()
	return s.do("POST", path, body).Body.(router.IDReply).ID
}
func get[T any](s *shop, target string) T { s.Helper(); return s.do("GET", target, nil).Body.(T) }

func (s *shop) fails(r router.Response, status int, pattern string) {
	s.Helper()
	if e, ok := r.Body.(router.ErrorReply); !ok || r.Status != status || !regexp.MustCompile(pattern).MatchString(e.Error) {
		s.Fatalf("expected %d %q, got %d %+v", status, pattern, r.Status, r.Body)
	}
}

func merge(base M, more ...M) M {
	for _, m := range more {
		for k, v := range m {
			base[k] = v
		}
	}
	return base
}
func (s *shop) tryDoc(kind string, lines L, more ...M) router.Response {
	return s.call("POST", "/api/documents", merge(M{"type": kind, "warehouse_id": s.w1, "supplier_id": s.sup, "reason": "sale", "complete": true, "lines": lines}, more...))
}
func (s *shop) doc(kind string, lines L, more ...M) *app.DocumentView {
	s.Helper()
	r := s.tryDoc(kind, lines, more...)
	if r.Status != 201 {
		s.Fatalf("%s: %d %v", kind, r.Status, r.Body)
	}
	return r.Body.(*app.DocumentView)
}
func (s *shop) receive(qty, cost float64, more ...M) *app.DocumentView {
	s.Helper()
	return s.doc("receipt", L{M{"item_id": s.A, "qty": qty, "unit_cost": cost}}, more...)
}
func (s *shop) issue(qty float64, more ...M) *app.DocumentView {
	s.Helper()
	return s.doc("issue", L{M{"item_id": s.A, "qty": qty}}, more...)
}
func (s *shop) item(id string) *app.ItemDetail {
	s.Helper()
	return get[*app.ItemDetail](s, "/api/items/"+id)
}
func (s *shop) cancel(d *app.DocumentView) {
	s.Helper()
	s.do("POST", "/api/documents/"+d.ID+"/cancel", nil)
}
func (s *shop) supplier() buying.SupplierView {
	s.Helper()
	return get[[]buying.SupplierView](s, "/api/suppliers")[0]
}
func (s *shop) holds(qty float64, cost int64) {
	s.Helper()
	if i := s.item(s.A); i.OnHand != qty || i.Cost != cost {
		s.Fatalf("stock and cost: want %v at %v, got %v at %v", qty, cost, i.OnHand, i.Cost)
	}
}
func same[T comparable](s *shop, got, want T) {
	s.Helper()
	if got != want {
		s.Fatalf("got %v, want %v", got, want)
	}
}

func TestDocumentsMoveStockAndDebt(t *testing.T) {
	s := store(t, nil)
	s.receive(10, 60, M{"paid": 100})
	s.issue(3)
	s.doc("transfer", L{M{"item_id": s.A, "qty": 2}}, M{"to_warehouse_id": s.w2})
	b := s.item(s.A).Balances
	same(s, b[0].Qty, 5)
	same(s, b[1].Qty, 2)
	c := s.doc("count", L{M{"item_id": s.A, "actual_qty": 4}})
	same(s, c.Total, -60)
	same(s, *c.Lines[0].BookQty, 5)
	s.doc("supplier_return", L{M{"item_id": s.A, "qty": 1, "unit_cost": 60}})
	s.holds(5, 60)
	same(s, s.supplier().Payable, 600-100-60)
}

func TestStockNeverBelowZero(t *testing.T) {
	s := store(t, nil)
	s.receive(5, 10)
	s.fails(s.tryDoc("issue", L{M{"item_id": s.A, "qty": 6}}), 400, "Không đủ tồn: HH0001 A tại Một chỉ còn 5")
	same(s, len(get[[]app.DocumentRow](s, "/api/documents?type=issue")), 0)
	s.holds(5, 10)
	r := get[[]app.DocumentRow](s, "/api/documents")[0]
	s.issue(1)
	s.fails(s.call("POST", "/api/documents/"+r.ID+"/cancel", nil), 400, "Không đủ tồn")
	same(s, get[*app.DocumentView](s, "/api/documents/"+r.ID).Status, "completed")

	free := store(t, func(c *config.Config) { c.AllowNegativeStock = true })
	free.issue(2)
	free.holds(-2, 0)
}

func TestAverageCostAndCancelledReceipts(t *testing.T) {
	s := store(t, nil)
	s.receive(3, 10)
	s.receive(4, 11)
	s.holds(7, 11)
	wrong := s.receive(10, 6000)
	if s.item(s.A).Cost < 3000 {
		t.Fatal("the mistyped price should have moved the average")
	}
	s.cancel(wrong)
	s.holds(7, 11)
	same(s, get[*app.Overview](s, "/api/overview").StockValue, 77)
	first := s.receive(7, 111)
	s.receive(14, 61)
	s.holds(28, 61)
	s.cancel(first)
	s.holds(21, 44) // 7 at 11 and 14 at 61
}

func TestCancelledIssueKeepsItsCost(t *testing.T) {
	s := store(t, nil)
	s.receive(10, 60)
	out := s.issue(10)
	s.receive(10, 100)
	s.holds(10, 100)
	s.cancel(out)
	s.holds(20, 80)
}

func TestDiscountLowersCost(t *testing.T) {
	s := store(t, nil)
	r := s.receive(10, 100, M{"discount": 100})
	s.holds(10, 90)
	same(s, get[*app.Overview](s, "/api/overview").StockValue, 900)
	same(s, s.supplier().Payable, 900)
	same(s, r.Lines[0].UnitCost, 100)
	s.cancel(r)
	s.holds(0, 0)
	same(s, s.supplier().Payable, 0)
}

func TestBlankCountIsRefused(t *testing.T) {
	s := store(t, nil)
	s.receive(10, 5)
	for _, v := range []any{"", nil, " "} {
		s.fails(s.tryDoc("count", L{M{"item_id": s.A, "actual_qty": v}}), 400, "số lượng")
	}
	s.fails(s.tryDoc("count", L{M{"item_id": s.A}}), 400, "số lượng")
	s.holds(10, 5)
	s.doc("count", L{M{"item_id": s.A, "actual_qty": "0"}})
	s.holds(0, 5)
}

func TestNumbersAndCodes(t *testing.T) {
	s := store(t, func(c *config.Config) { c.Numbering["issue"] = "PX26" })
	s.receive(9, 1)
	a := s.issue(1, M{"complete": false})
	same(s, a.Number, "PX26000001")
	s.do("DELETE", "/api/documents/"+a.ID, nil)
	same(s, s.issue(1).Number, "PX26000002")
	same(s, s.issue(1).Number, "PX26000003")
	s.add("/api/items", M{"name": "C", "unit": "Cái", "code": "hh0003"})
	same(s, s.item(s.add("/api/items", M{"name": "D", "unit": "Cái"})).Code, "HH0004")
	s.fails(s.call("POST", "/api/items", M{"name": "E", "unit": "Cái", "code": "HH0003"}), 400, "đã tồn tại")
	s.fails(s.call("POST", "/api/warehouses", M{"name": "x", "code": "k0001"}), 400, "đã tồn tại")
	s.fails(s.call("PUT", "/api/warehouses/"+s.w2, M{"name": "x", "code": "K0001"}), 400, "đã tồn tại")
}

func TestSearchIgnoresAccentsAndCapitals(t *testing.T) {
	s := store(t, nil)
	id := s.add("/api/items", M{"name": "Ổ cắm Điện", "unit": "Cái"})
	for _, q := range []string{"ổ cắm", "o cam", "ĐIỆN", "dien"} {
		stock, items := get[[]app.StockRow](s, "/api/stock?q="+url.QueryEscape(q)), get[[]app.ItemView](s, "/api/items?q="+url.QueryEscape(q))
		if len(stock) != 1 || stock[0].ID != id || len(items) != 1 || items[0].ID != id {
			t.Fatalf("%s: %v %v", q, stock, items)
		}
	}
	same(s, len(get[[]app.StockRow](s, "/api/stock?q=%25")), 0)
	s.receive(1, 1, M{"note": "Giao Đợt Hai"})
	same(s, len(get[[]app.DocumentRow](s, "/api/documents?q="+url.QueryEscape("đợt hai"))), 1)
	same(s, len(get[[]app.DocumentRow](s, "/api/documents?q=ncc")), 1)
}

func TestClosedWarehousesAndItems(t *testing.T) {
	s := store(t, nil)
	s.receive(2, 5)
	off := M{"name": "A", "unit": "Cái", "active": false}
	s.fails(s.call("PUT", "/api/warehouses/"+s.w1, M{"name": "Một", "active": false}), 400, "còn tồn")
	s.fails(s.call("PUT", "/api/items/"+s.A, off), 400, "HH0001 còn tồn")
	draft := s.receive(1, 1, M{"warehouse_id": s.w2, "complete": false})
	s.do("PUT", "/api/warehouses/"+s.w2, M{"name": "Hai", "active": false})
	s.fails(s.call("POST", "/api/documents/"+draft.ID+"/complete", nil), 400, "ngừng")
	s.issue(2)
	s.do("PUT", "/api/items/"+s.A, off)
	same(s, len(get[[]app.StockRow](s, "/api/stock")), 1)
	s.do("PUT", "/api/items/"+s.A, merge(off, M{"note": "vẫn sửa được"}))
	same(s, s.item(s.A).Cost, 5)
}

func TestCancelSupplierPayment(t *testing.T) {
	s := store(t, nil)
	s.receive(1, 1000, M{"paid": 300})
	path := "/api/suppliers/" + s.sup
	s.do("POST", path+"/payments", M{"amount": 500, "method": "Tiền mặt"})
	same(s, s.supplier().Payable, 200)
	var own, linked string
	for _, p := range get[*buying.SupplierDetail](s, path).Payments {
		if p.DocumentID == nil {
			own = p.ID
		} else {
			linked = p.ID
		}
	}
	s.do("POST", path+"/payments/"+own+"/cancel", nil)
	d := get[*buying.SupplierDetail](s, path)
	same(s, d.Payable, 700)
	same(s, len(d.Payments), 1)
	s.fails(s.call("POST", path+"/payments/"+own+"/cancel", nil), 400, "đã hủy")
	s.fails(s.call("POST", path+"/payments/"+linked+"/cancel", nil), 400, "phiếu nhập")
	s.fails(s.call("POST", path+"/payments", M{"amount": 0}), 400, "Nhập số tiền")
}

func TestChartFollowsTheShopCalendar(t *testing.T) {
	s := store(t, nil)
	day := time.Now().UTC().Add(7*time.Hour).AddDate(0, 0, -2).Format(time.DateOnly)
	s.receive(1, 100, M{"occurred_at": day + "T01:00:00+07:00"})
	flows := get[*app.Overview](s, "/api/overview").Flows
	if len(flows) != 1 || flows[0].Day != day || flows[0].InValue != 100 {
		t.Fatal(flows)
	}
}

func TestBadInput(t *testing.T) {
	s := store(t, nil)
	line := func(more M) M { return merge(M{"item_id": s.A, "qty": 1, "unit_cost": 1}, more) }
	for _, c := range []struct {
		lines   L
		pattern string
	}{{L{}, "ít nhất"}, {L{nil}, "không tồn tại"}, {L{line(nil), line(nil)}, "bị lặp"}, {L{line(M{"qty": -1})}, "số lượng"},
		{L{line(M{"qty": 0.001})}, "số lượng"}, {L{line(M{"unit_cost": "x"})}, "đơn giá"}, {L{line(M{"qty": "NaN"})}, "số lượng"}, {L{line(M{"unit_cost": "Inf"})}, "đơn giá"}} {
		s.fails(s.tryDoc("receipt", c.lines), 400, c.pattern)
	}
	s.fails(s.call("GET", "/api/items/none", nil), 404, "")
	s.fails(s.call("PUT", "/api/suppliers/none", M{"name": "x"}), 404, "")
	s.fails(s.call("POST", "/api/items", M{"name": " ", "unit": "Cái"}), 400, "Nhập tên hàng")
	s.fails(s.call("POST", "/api/items", M{"name": 5}), 400, "không hợp lệ")
	s.fails(s.tryDoc("receipt", L{line(nil)}, M{"supplier_id": ""}), 400, "nhà cung cấp")
	s.fails(s.tryDoc("transfer", L{line(nil)}, M{"to_warehouse_id": s.w1}), 400, "khác kho xuất")
}

func TestCSVDefusesFormulas(t *testing.T) {
	s := store(t, nil)
	s.add("/api/items", M{"name": "=1+1", "unit": "a\rb", "code": `x"y`})
	csv := s.do("GET", "/api/stock.csv", nil).Body.(string)
	for _, want := range []string{"\uFEFFMã,", "'=1+1", "\"a\rb\"", `"x""y"`} {
		if !strings.Contains(csv, want) {
			t.Fatalf("%q not in %q", want, csv)
		}
	}
}

func TestDemoDataAddsUp(t *testing.T) {
	seed, err := os.ReadFile("../../configs/kho/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	s := open(t, nil, seed)
	first := get[*app.Overview](s, "/api/overview")
	same(s, len(get[[]app.StockRow](s, "/api/stock")), 14)
	s.do("POST", "/api/demo/reset", nil)
	same(s, get[*app.Overview](s, "/api/overview").StockValue, first.StockValue)
	s.check()
}

// check: every balance is the sum of its ledger, and the ledger's running balance is right at every step.
func (s *shop) check() {
	s.Helper()
	ctx := context.Background()
	type entry struct {
		Item    string  `json:"item_id"`
		House   string  `json:"warehouse_id"`
		Delta   float64 `json:"delta"`
		After   float64 `json:"balance_after"`
		Balance float64 `json:"qty"`
	}
	rows, err := database.All[entry](ctx, s.DB, `SELECT l.item_id,l.warehouse_id,l.delta,l.balance_after,b.qty FROM ledger l
		JOIN balances b ON b.item_id=l.item_id AND b.warehouse_id=l.warehouse_id ORDER BY l.item_id,l.warehouse_id,l.id`)
	if err != nil {
		s.Fatal(err)
	}
	run := 0.0
	for i, r := range rows {
		if i == 0 || rows[i-1].Item != r.Item || rows[i-1].House != r.House {
			run = 0
		}
		run = s.Config.Get().QuantityDecimals.Round(run + r.Delta)
		if r.After != run || r.After < 0 {
			s.Fatalf("ledger says %v, sum is %v", r.After, run)
		}
		if last := i == len(rows)-1 || rows[i+1].Item != r.Item || rows[i+1].House != r.House; last && r.Balance != run {
			s.Fatalf("balance is %v, ledger ends at %v", r.Balance, run)
		}
	}
	if bad, err := database.Exists(ctx, s.DB, "SELECT 1 FROM items WHERE cost<0 OR typeof(cost)<>'integer'"); err != nil || bad {
		s.Fatal("negative or broken cost", err)
	}
}

func TestTwoThousandRandomDocuments(t *testing.T) {
	s := store(t, nil)
	n := 7
	rnd := func(k int) int { n = n * 48271 % 2147483647; return n % k }
	var made []string
	refused := 0
	kinds := []string{"receipt", "receipt", "issue", "transfer", "count", "supplier_return"}
	settle := func(r router.Response) bool {
		if r.Status == 400 {
			refused++
			return false
		}
		if r.Status >= 300 {
			t.Fatal(r)
		}
		return true
	}
	for i := range 2000 {
		if rnd(4) == 0 && len(made) > 0 {
			settle(s.call("POST", "/api/documents/"+made[rnd(len(made))]+"/cancel", nil))
			continue
		}
		kind, a, b := kinds[rnd(6)], s.w2, s.w1
		if rnd(2) == 1 {
			a, b = b, a
		}
		lines := L{}
		for _, id := range []string{s.A, s.B}[:1+rnd(2)] {
			lines = append(lines, M{"item_id": id, "qty": float64(1+rnd(900)) / 100, "actual_qty": float64(rnd(2000)) / 100, "unit_cost": 50 + rnd(100)})
		}
		if r := s.tryDoc(kind, lines, M{"warehouse_id": a, "to_warehouse_id": b, "discount": rnd(50), "paid": rnd(100)}); settle(r) {
			made = append(made, r.Body.(*app.DocumentView).ID)
		}
		if i%100 == 0 {
			s.check()
		}
	}
	s.check()
	if len(made) < 500 || refused < 50 {
		t.Fatal(len(made), refused)
	}
	for i := len(made) - 1; i >= 0; i-- {
		settle(s.call("POST", "/api/documents/"+made[i]+"/cancel", nil))
	}
	s.check()
}

// Requests that arrive together queue up: stock is never sold twice and no number is given out twice.
func TestConcurrentIssues(t *testing.T) {
	cfg, _ := config.Parse([]byte(testConfig))
	db, err := database.Open(t.TempDir() + "/kho #1.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	suite, err := New(context.Background(), db, cfg, []byte(testConfig), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &shop{T: t, Suite: suite}
	s.w1, s.A, s.sup = s.add("/api/warehouses", M{"name": "Một"}), s.add("/api/items", M{"name": "A", "unit": "Cái"}), s.add("/api/suppliers", M{"name": "N"})
	s.receive(10, 5)
	results := make(chan int)
	for range 25 {
		go func() { results <- s.tryDoc("issue", L{M{"item_id": s.A, "qty": 1}}).Status }()
	}
	count := map[int]int{}
	for range 25 {
		count[<-results]++
	}
	if fmt.Sprint(count) != "map[201:10 400:15]" {
		t.Fatal(count)
	}
	s.holds(0, 5)
	s.check()
}
