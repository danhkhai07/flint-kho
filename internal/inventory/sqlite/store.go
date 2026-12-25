package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"flintsoftware.vn/flint-kho/internal/inventory/domain"
	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/numbering"
)

type Store struct {
	*database.DB
	Numbers numbering.Numbering
}

func (s Store) Warehouse(ctx context.Context, id string) (*domain.Warehouse, error) {
	row, err := database.One[struct {
		ID      string `json:"id"`
		Code    string `json:"code"`
		Name    string `json:"name"`
		Address string `json:"address"`
		Active  bool   `json:"active"`
	}](ctx, s.DB, "SELECT id,code,name,address,active FROM warehouses WHERE id=?", id)
	if row == nil {
		return nil, err
	}
	w := domain.Warehouse(*row)
	return &w, nil
}

func (s Store) SaveWarehouse(ctx context.Context, w domain.Warehouse, isNew bool) error {
	query := "UPDATE warehouses SET code=?,name=?,address=?,active=? WHERE id=?"
	if isNew {
		query = "INSERT INTO warehouses(code,name,address,active,id) VALUES (?,?,?,?,?)"
	}
	_, err := s.Exec(ctx, query, w.Code, w.Name, w.Address, w.Active, w.ID)
	return err
}
func (s Store) WarehouseHoldsStock(ctx context.Context, id string) (bool, error) {
	return database.Exists(ctx, s.DB, "SELECT 1 FROM balances WHERE warehouse_id=? AND qty<>0", id)
}
func (s Store) NextWarehouseCode(ctx context.Context) (string, error) {
	return s.Numbers.Next(ctx, numbering.Series{Key: "warehouse", Table: "warehouses", Column: "code", Width: 4})
}
func (s Store) WarehouseCodeTaken(ctx context.Context, code, exceptID string) (bool, error) {
	return database.Exists(ctx, s.DB, "SELECT 1 FROM warehouses WHERE code=? AND id<>?", code, exceptID)
}

func (s Store) Item(ctx context.Context, id string) (*domain.Item, error) {
	row, err := database.One[struct {
		Code   string `json:"code"`
		Cost   int64  `json:"cost"`
		Active bool   `json:"active"`
	}](ctx, s.DB, "SELECT code,cost,active FROM items WHERE id=?", id)
	if row == nil {
		return nil, err
	}
	return &domain.Item{ID: id, Code: row.Code, Cost: row.Cost, Active: row.Active}, nil
}

func (s Store) SaveItem(ctx context.Context, i domain.Item, isNew bool) error {
	fields, err := json.Marshal(i.Fields)
	if err != nil {
		return err
	}
	args := []any{i.Code, i.Name, i.Unit, i.CategoryID, i.Barcode, i.Price, i.MinStock, string(fields), i.Note, i.Active, i.ID}
	query := "UPDATE items SET code=?,name=?,unit=?,category_id=?,barcode=?,price=?,min_stock=?,fields=?,note=?,active=? WHERE id=?"
	if isNew {
		query = "INSERT INTO items(code,name,unit,category_id,barcode,price,min_stock,fields,note,active,id,cost,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)"
		args = append(args, i.Cost, i.CreatedAt)
	}
	_, err = s.Exec(ctx, query, args...)
	return err
}
func (s Store) ItemHoldsStock(ctx context.Context, id string) (bool, error) {
	return database.Exists(ctx, s.DB, "SELECT 1 FROM balances WHERE item_id=? AND qty<>0", id)
}
func (s Store) NextItemCode(ctx context.Context) (string, error) {
	return s.Numbers.Next(ctx, numbering.Series{Key: "item", Table: "items", Column: "code", Width: 4})
}
func (s Store) ItemCodeTaken(ctx context.Context, code, exceptID string) (bool, error) {
	return database.Exists(ctx, s.DB, "SELECT 1 FROM items WHERE code=? AND id<>?", code, exceptID)
}

func (s Store) ItemsThatMoved(ctx context.Context) ([]string, error) {
	return database.All[string](ctx, s.DB, "SELECT DISTINCT item_id FROM ledger")
}
func (s Store) SetCost(ctx context.Context, itemID string, cost int64) error {
	_, err := s.Exec(ctx, "UPDATE items SET cost=? WHERE id=?", cost, itemID)
	return err
}

func (s Store) CategoryID(ctx context.Context, name string) (string, error) {
	found, err := database.One[string](ctx, s.DB, "SELECT id FROM categories WHERE name=?", name)
	if err != nil {
		return "", err
	}
	if found != nil {
		return *found, nil
	}
	id := kernel.NewID()
	_, err = s.Exec(ctx, "INSERT INTO categories(id,name) VALUES (?,?)", id, name)
	return id, err
}

func list(ids []string) string { raw, _ := json.Marshal(ids); return string(raw) }

func (s Store) ItemRefs(ctx context.Context, ids []string) (map[string]domain.ItemRef, error) {
	rows, err := database.All[domain.ItemRef](ctx, s.DB, "SELECT id,code,name,cost FROM items WHERE id IN (SELECT value FROM json_each(?))", list(ids))
	out := map[string]domain.ItemRef{}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, err
}

func (s Store) Cards(ctx context.Context, itemIDs []string, policy domain.Policy) (domain.Cards, error) {
	refs, err := s.ItemRefs(ctx, itemIDs)
	if err != nil {
		return nil, err
	}
	rows, err := database.All[struct {
		ItemID string `json:"item_id"`
		domain.Balance
	}](ctx, s.DB, `SELECT i.id AS item_id, w.id AS warehouse_id, w.name, coalesce(b.qty,0) AS qty
		FROM items i CROSS JOIN warehouses w LEFT JOIN balances b ON b.item_id=i.id AND b.warehouse_id=w.id
		WHERE i.id IN (SELECT value FROM json_each(?)) ORDER BY w.code`, list(itemIDs))
	if err != nil {
		return nil, err
	}
	balances := map[string][]domain.Balance{}
	for _, r := range rows {
		balances[r.ItemID] = append(balances[r.ItemID], r.Balance)
	}
	cards := domain.Cards{}
	for id, ref := range refs {
		cards[id] = domain.NewStockCard(ref, balances[id], policy)
	}
	return cards, nil
}

// SaveCards writes the new movements, line by line in the order the document lists its goods.
func (s Store) SaveCards(ctx context.Context, cards domain.Cards, documentID string) error {
	order, err := database.All[string](ctx, s.DB, "SELECT item_id FROM document_lines WHERE document_id=? ORDER BY id", documentID)
	if err != nil {
		return err
	}
	_, err = s.saveMovements(ctx, cards, order, &documentID)
	return err
}

func (s Store) SaveMovements(ctx context.Context, cards domain.Cards, order []string) ([]int64, error) {
	return s.saveMovements(ctx, cards, order, nil)
}

func (s Store) saveMovements(ctx context.Context, cards domain.Cards, order []string, documentID *string) (ledgerIDs []int64, err error) {
	for _, id := range order {
		card := cards[id]
		if len(card.Pending()) == 0 {
			continue
		}
		if _, err := s.Exec(ctx, "UPDATE items SET cost=? WHERE id=?", card.Cost, id); err != nil {
			return nil, err
		}
		for _, m := range card.Pending() {
			if _, err := s.Exec(ctx, "INSERT INTO balances(item_id,warehouse_id,qty) VALUES (?,?,?) ON CONFLICT(item_id,warehouse_id) DO UPDATE SET qty=excluded.qty",
				id, m.WarehouseID, m.BalanceAfter); err != nil {
				return nil, err
			}
			row, err := database.One[int64](ctx, s.DB, "INSERT INTO ledger(item_id,warehouse_id,document_id,delta,balance_after,unit_cost,occurred_at,reversal) VALUES (?,?,?,?,?,?,?,?) RETURNING id",
				id, m.WarehouseID, documentID, m.Delta, m.BalanceAfter, m.UnitCost, m.OccurredAt, m.Reversal)
			if err != nil {
				return nil, err
			}
			ledgerIDs = append(ledgerIDs, *row)
		}
	}
	return ledgerIDs, nil
}

type documentRow struct {
	ID            string              `json:"id"`
	Type          domain.DocumentType `json:"type"`
	Number        string              `json:"number"`
	Status        domain.Status       `json:"status"`
	WarehouseID   string              `json:"warehouse_id"`
	ToWarehouseID *string             `json:"to_warehouse_id"`
	SupplierID    *string             `json:"supplier_id"`
	Reason        string              `json:"reason"`
	Note          string              `json:"note"`
	Ref           string              `json:"ref"`
	OccurredAt    string              `json:"occurred_at"`
	Subtotal      int64               `json:"subtotal"`
	Discount      int64               `json:"discount"`
	Total         int64               `json:"total"`
	Paid          int64               `json:"paid"`
	CreatedAt     string              `json:"created_at"`
	CompletedAt   *string             `json:"completed_at"`
	CancelledAt   *string             `json:"cancelled_at"`
}
type lineRow struct {
	ID         int64    `json:"id"`
	ItemID     string   `json:"item_id"`
	Qty        float64  `json:"qty"`
	UnitCost   int64    `json:"unit_cost"`
	BookQty    *float64 `json:"book_qty"`
	ActualQty  *float64 `json:"actual_qty"`
	CostBefore *int64   `json:"cost_before"`
	CostAfter  *int64   `json:"cost_after"`
}

func (s Store) Document(ctx context.Context, id string) (*domain.Document, error) {
	r, err := database.One[documentRow](ctx, s.DB, `SELECT id,type,number,status,warehouse_id,to_warehouse_id,supplier_id,reason,note,ref,occurred_at,
		subtotal,discount,total,paid,created_at,completed_at,cancelled_at FROM documents WHERE id=?`, id)
	if r == nil {
		return nil, err
	}
	lines, err := database.All[lineRow](ctx, s.DB, "SELECT id,item_id,qty,unit_cost,book_qty,actual_qty,cost_before,cost_after FROM document_lines WHERE document_id=? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	d := &domain.Document{ID: r.ID, Type: r.Type, Number: r.Number, Status: r.Status, WarehouseID: r.WarehouseID, ToWarehouseID: r.ToWarehouseID,
		SupplierID: r.SupplierID, Reason: r.Reason, Note: r.Note, Ref: r.Ref, OccurredAt: r.OccurredAt, Subtotal: r.Subtotal, Discount: r.Discount,
		Total: r.Total, Paid: r.Paid, CreatedAt: r.CreatedAt, CompletedAt: r.CompletedAt, CancelledAt: r.CancelledAt}
	for _, l := range lines {
		d.Lines = append(d.Lines, domain.Line(l))
	}
	return d, nil
}

func (s Store) NextDocumentNumber(ctx context.Context, t domain.DocumentType) (string, error) {
	return s.Numbers.Next(ctx, numbering.Series{Key: string(t), Table: "documents", Column: "number", Width: 6})
}

func (s Store) SaveDocument(ctx context.Context, d *domain.Document, isNew bool) error {
	query := `UPDATE documents SET type=?,number=?,status=?,warehouse_id=?,to_warehouse_id=?,supplier_id=?,reason=?,note=?,ref=?,occurred_at=?,
		subtotal=?,discount=?,total=?,paid=?,created_at=?,completed_at=?,cancelled_at=? WHERE id=?`
	if isNew {
		query = `INSERT INTO documents(type,number,status,warehouse_id,to_warehouse_id,supplier_id,reason,note,ref,occurred_at,
			subtotal,discount,total,paid,created_at,completed_at,cancelled_at,id) VALUES (` + strings.Repeat("?,", 17) + "?)"
	}
	if _, err := s.Exec(ctx, query, d.Type, d.Number, d.Status, d.WarehouseID, d.ToWarehouseID, d.SupplierID, d.Reason, d.Note, d.Ref, d.OccurredAt,
		d.Subtotal, d.Discount, d.Total, d.Paid, d.CreatedAt, d.CompletedAt, d.CancelledAt, d.ID); err != nil {
		return err
	}
	if _, err := s.Exec(ctx, "DELETE FROM document_lines WHERE document_id=?", d.ID); err != nil {
		return err
	}
	for _, l := range d.Lines {
		var id any // a new line gets its number from the database, an old one keeps it
		if l.ID != 0 {
			id = l.ID
		}
		if _, err := s.Exec(ctx, "INSERT INTO document_lines(id,document_id,item_id,qty,unit_cost,book_qty,actual_qty,cost_before,cost_after) VALUES (?,?,?,?,?,?,?,?,?)",
			id, d.ID, l.ItemID, l.Qty, l.UnitCost, l.BookQty, l.ActualQty, l.CostBefore, l.CostAfter); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) DeleteDocument(ctx context.Context, id string) error {
	_, err := s.Exec(ctx, "DELETE FROM documents WHERE id=?", id) // the lines go with it
	return err
}

func (s Store) Movements(ctx context.Context, documentID string) ([]domain.Movement, error) {
	return database.All[domain.Movement](ctx, s.DB, `SELECT m.item_id, m.warehouse_id, m.delta, m.balance_after, m.unit_cost, m.occurred_at, m.reversal,
		EXISTS(SELECT 1 FROM ledger l LEFT JOIN documents d ON d.id=l.document_id
			WHERE l.item_id=m.item_id AND l.id>m.id AND l.delta>0 AND coalesce(d.type,'')<>'transfer') AS received_since
		FROM ledger m WHERE m.document_id=? AND m.reversal=0 ORDER BY m.id DESC`, documentID)
}

// Pictures keeps pictures of goods in the database. As addresses the browser fetches each picture once;
// the demo has no server to fetch from, so it gets the pictures themselves.
type Pictures struct {
	*database.DB
	AsAddress bool
}

func (p Pictures) Pictures(ctx context.Context) (map[string]string, error) {
	memo := p.Memo(ctx)
	if kept, ok := memo[p].(map[string]string); ok {
		return kept, nil
	}
	data := "data"
	if p.AsAddress {
		data = "CASE WHEN substr(data,1,1)='/' THEN data ELSE '' END AS data"
	}
	rows, err := database.All[struct {
		ItemID    string `json:"item_id"`
		Data      string `json:"data"`
		UpdatedAt string `json:"updated_at"`
	}](ctx, p.DB, "SELECT item_id, updated_at, "+data+" FROM item_images")
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		if out[r.ItemID] = r.Data; r.Data == "" { // the address carries a version, so browsers can keep the picture
			out[r.ItemID] = "/api/items/" + r.ItemID + "/image?v=" + strings.NewReplacer("-", "", ":", "", ".", "").Replace(r.UpdatedAt)
		}
	}
	memo[p] = out
	return out, err
}

func (p Pictures) Picture(ctx context.Context, itemID string) (string, error) {
	data, err := database.One[string](ctx, p.DB, "SELECT data FROM item_images WHERE item_id=?", itemID)
	if data == nil {
		return "", err
	}
	return *data, nil
}

func (p Pictures) SavePicture(ctx context.Context, itemID, data string) (err error) {
	delete(p.Memo(ctx), p)
	if data == "" {
		_, err = p.Exec(ctx, "DELETE FROM item_images WHERE item_id=?", itemID)
	} else {
		_, err = p.Exec(ctx, "INSERT INTO item_images VALUES (?,?,?) ON CONFLICT(item_id) DO UPDATE SET data=excluded.data, updated_at=excluded.updated_at", itemID, data, kernel.Now())
	}
	return err
}
