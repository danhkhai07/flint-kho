package sqlite

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"flintsoftware.vn/flint-kho/internal/inventory/app"
	"flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/database"
)

type Reports struct{ *database.DB }

func (r Reports) Warehouses(ctx context.Context) ([]app.WarehouseView, error) {
	return database.All[app.WarehouseView](ctx, r.DB, `SELECT w.id,w.code,w.name,w.address,w.active,
		coalesce(sum(b.qty*i.cost),0) AS stock_value, count(CASE WHEN b.qty>0 THEN 1 END) AS sku_count
		FROM warehouses w LEFT JOIN balances b ON b.warehouse_id=w.id LEFT JOIN items i ON i.id=b.item_id
		GROUP BY w.id ORDER BY w.code`)
}

func (r Reports) Categories(ctx context.Context) ([]string, error) {
	return database.All[string](ctx, r.DB, "SELECT name FROM categories ORDER BY name")
}

const itemColumns = `SELECT i.id,i.code,i.name,i.unit,i.barcode,i.cost,i.price,i.min_stock,i.fields,i.note,i.active,
	c.name AS category, coalesce((SELECT sum(qty) FROM balances b WHERE b.item_id=i.id),0) AS on_hand
	FROM items i LEFT JOIN categories c ON c.id=i.category_id`

func (r Reports) Items(ctx context.Context, query string) ([]app.ItemView, error) {
	rows, err := database.All[app.ItemView](ctx, r.DB, itemColumns+" ORDER BY i.code")
	if query = strings.TrimSpace(query); query != "" {
		rows = slices.DeleteFunc(rows, func(i app.ItemView) bool { return !kernel.Matches(query, i.Code, i.Name, i.Barcode) })
		rows = rows[:min(50, len(rows))]
	}
	return rows, err
}

func (r Reports) ItemDetail(ctx context.Context, id string) (*app.ItemDetail, error) {
	item, err := database.One[app.ItemView](ctx, r.DB, itemColumns+" WHERE i.id=?", id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, kernel.NotFound("")
	}
	out := &app.ItemDetail{ItemView: *item}
	if out.Balances, err = database.All[domain.Balance](ctx, r.DB, `SELECT w.id AS warehouse_id, w.name, coalesce(b.qty,0) AS qty
		FROM warehouses w LEFT JOIN balances b ON b.warehouse_id=w.id AND b.item_id=? ORDER BY w.code`, id); err != nil {
		return nil, err
	}
	out.Ledger, err = database.All[app.LedgerEntry](ctx, r.DB, `SELECT l.id,l.item_id,l.warehouse_id,l.document_id,l.delta,l.balance_after,l.unit_cost,l.occurred_at,l.reversal,
		d.number, d.type, d.reason, w.name AS warehouse_name FROM ledger l LEFT JOIN documents d ON d.id=l.document_id
		JOIN warehouses w ON w.id=l.warehouse_id WHERE l.item_id=? ORDER BY l.id DESC LIMIT 300`, id)
	return out, err
}

func (r Reports) Documents(ctx context.Context, f app.DocumentFilter) ([]app.DocumentRow, error) {
	where, args := []string{"1=1"}, []any{}
	add := func(condition string, values ...any) {
		where = append(where, condition)
		args = append(args, values...)
	}
	for condition, value := range map[string]string{"d.type=?": f.Type, "d.status=?": f.Status, "d.supplier_id=?": f.Supplier,
		"d.reason=?": f.Reason, "d.occurred_at>=?": f.From, "d.occurred_at<?": f.To} {
		if value != "" {
			add(condition, value)
		}
	}
	if f.Warehouse != "" {
		add("(d.warehouse_id=? OR d.to_warehouse_id=?)", f.Warehouse, f.Warehouse)
	}
	if query := strings.TrimSpace(f.Query); query != "" { // SQLite ignores capitals for plain letters only, so names with accents are compared here
		rows, err := database.All[struct {
			ID     string `json:"id"`
			Number string `json:"number"`
			Note   string `json:"note"`
			Ref    string `json:"ref"`
			Name   string `json:"name"`
			Code   string `json:"code"`
		}](ctx, r.DB, "SELECT d.id, d.number, d.note, d.ref, coalesce(s.name,'') AS name, coalesce(s.code,'') AS code FROM documents d LEFT JOIN suppliers s ON s.id=d.supplier_id")
		if err != nil {
			return nil, err
		}
		ids := []string{}
		for _, d := range rows {
			if kernel.Matches(query, d.Number, d.Note, d.Ref, d.Name, d.Code) {
				ids = append(ids, d.ID)
			}
		}
		add("d.id IN (SELECT value FROM json_each(?))", list(ids))
	}
	limit := f.Limit
	if limit == 0 {
		limit = 500
	}
	return database.All[app.DocumentRow](ctx, r.DB, fmt.Sprintf(`SELECT d.id,d.type,d.number,d.status,d.reason,d.note,d.ref,d.occurred_at,d.total,d.paid,
		w.name AS warehouse_name, w2.name AS to_warehouse_name, s.name AS supplier_name,
		(SELECT count(*) FROM document_lines l WHERE l.document_id=d.id) AS line_count,
		(SELECT coalesce(sum(abs(qty)),0) FROM document_lines l WHERE l.document_id=d.id) AS total_qty
		FROM documents d JOIN warehouses w ON w.id=d.warehouse_id LEFT JOIN warehouses w2 ON w2.id=d.to_warehouse_id
		LEFT JOIN suppliers s ON s.id=d.supplier_id WHERE %s ORDER BY d.occurred_at DESC, d.number DESC LIMIT %d`, strings.Join(where, " AND "), limit), args...)
}

func (r Reports) DocumentView(ctx context.Context, id string) (*app.DocumentView, error) {
	head, err := database.One[app.DocumentHead](ctx, r.DB, `SELECT d.id,d.type,d.number,d.status,d.warehouse_id,d.to_warehouse_id,d.supplier_id,d.reason,d.note,d.ref,d.occurred_at,
		d.subtotal,d.discount,d.total,d.paid,d.created_at,d.completed_at,d.cancelled_at,
		w.name AS warehouse_name, w2.name AS to_warehouse_name, s.name AS supplier_name, s.code AS supplier_code
		FROM documents d JOIN warehouses w ON w.id=d.warehouse_id LEFT JOIN warehouses w2 ON w2.id=d.to_warehouse_id
		LEFT JOIN suppliers s ON s.id=d.supplier_id WHERE d.id=?`, id)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, kernel.NotFound("phiếu")
	}
	lines, err := database.All[app.DocumentLine](ctx, r.DB, `SELECT l.id,l.document_id,l.item_id,l.qty,l.unit_cost,l.book_qty,l.actual_qty,
		i.code, i.name, i.unit, i.cost AS current_cost,
		coalesce((SELECT qty FROM balances b WHERE b.item_id=l.item_id AND b.warehouse_id=?),0) AS stock
		FROM document_lines l JOIN items i ON i.id=l.item_id WHERE l.document_id=? ORDER BY l.id`, head.WarehouseID, id)
	return &app.DocumentView{DocumentHead: *head, Lines: lines}, err
}

func (r Reports) Stock(ctx context.Context, f app.StockFilter) ([]app.StockRow, error) {
	args := []any{}
	qty := "coalesce((SELECT sum(qty) FROM balances b WHERE b.item_id=i.id),0)"
	if f.Warehouse != "" {
		qty = "coalesce((SELECT qty FROM balances b WHERE b.item_id=i.id AND b.warehouse_id=?),0)"
		args = append(args, f.Warehouse)
	}
	category := ""
	if f.Category != "" {
		category = "AND c.name=?"
		args = append(args, f.Category)
	}
	levels, err := database.All[struct {
		app.StockLevel
		Barcode string `json:"barcode"`
	}](ctx, r.DB, "SELECT i.id,i.code,i.name,i.unit,i.cost,i.price,i.min_stock,i.barcode,c.name AS category, "+qty+
		" AS qty FROM items i LEFT JOIN categories c ON c.id=i.category_id WHERE (i.active=1 OR EXISTS (SELECT 1 FROM balances b WHERE b.item_id=i.id AND b.qty<>0)) "+category+" ORDER BY i.code", args...)
	if err != nil {
		return nil, err
	}
	balances, err := database.All[struct {
		ItemID      string  `json:"item_id"`
		WarehouseID string  `json:"warehouse_id"`
		Qty         float64 `json:"qty"`
	}](ctx, r.DB, "SELECT item_id, warehouse_id, qty FROM balances")
	if err != nil {
		return nil, err
	}
	perItem := map[string]map[string]float64{}
	for _, b := range balances {
		if perItem[b.ItemID] == nil {
			perItem[b.ItemID] = map[string]float64{}
		}
		perItem[b.ItemID][b.WarehouseID] = b.Qty
	}
	out, query := []app.StockRow{}, strings.TrimSpace(f.Query)
	for _, l := range levels {
		row := app.StockRow{StockLevel: l.StockLevel, Value: kernel.Round(l.Qty * float64(l.Cost)), Low: l.Qty <= l.MinStock, PerWarehouse: perItem[l.ID], Barcode: l.Barcode}
		if row.PerWarehouse == nil {
			row.PerWarehouse = map[string]float64{}
		}
		if query != "" && !kernel.Matches(query, l.Code, l.Name, l.Barcode) ||
			f.State == "low" && !(row.Low && row.Qty > 0) || f.State == "out" && row.Qty > 0 || f.State == "in" && row.Qty <= 0 {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (r Reports) StockTotals(ctx context.Context) (value, qty float64, err error) {
	row, err := database.One[struct {
		Value float64 `json:"value"`
		Qty   float64 `json:"qty"`
	}](ctx, r.DB, "SELECT coalesce(sum(b.qty*i.cost),0) AS value, coalesce(sum(b.qty),0) AS qty FROM balances b JOIN items i ON i.id=b.item_id")
	if row == nil {
		return 0, 0, err
	}
	return row.Value, row.Qty, nil
}

func (r Reports) Drafts(ctx context.Context) (int, error) {
	n, err := database.One[int](ctx, r.DB, "SELECT count(*) FROM documents WHERE status='draft'")
	if n == nil {
		return 0, err
	}
	return *n, nil
}

func (r Reports) Flows(ctx context.Context, since string, utcOffsetMinutes int) ([]app.Flow, error) {
	return database.All[app.Flow](ctx, r.DB, `SELECT date(l.occurred_at, ?) AS day,
		sum(CASE WHEN delta>0 AND d.type='receipt' THEN delta*l.unit_cost ELSE 0 END) AS in_value,
		sum(CASE WHEN delta<0 AND d.type IN ('issue','supplier_return') THEN -delta*l.unit_cost ELSE 0 END) AS out_value
		FROM ledger l JOIN documents d ON d.id=l.document_id WHERE l.reversal=0 AND d.status='completed' AND l.occurred_at>=? GROUP BY day ORDER BY day`,
		fmt.Sprintf("%d minutes", utcOffsetMinutes), since)
}

func (r Reports) TopIssued(ctx context.Context, since string) ([]app.TopItem, error) {
	return database.All[app.TopItem](ctx, r.DB, `SELECT i.code,i.name,i.unit, sum(-l.delta) AS qty FROM ledger l JOIN documents d ON d.id=l.document_id JOIN items i ON i.id=l.item_id
		WHERE d.type='issue' AND d.status='completed' AND l.reversal=0 AND l.occurred_at>=? GROUP BY i.id ORDER BY qty DESC, i.code LIMIT 5`, since)
}
