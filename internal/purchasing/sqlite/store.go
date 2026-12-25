// Package sqlite stores suppliers and payments. What is owed is always worked out from the documents, never kept.
package sqlite

import (
	"context"

	"flintsoftware.vn/flint-kho/internal/platform/database"
	"flintsoftware.vn/flint-kho/internal/platform/numbering"
	"flintsoftware.vn/flint-kho/internal/purchasing/app"
	"flintsoftware.vn/flint-kho/internal/purchasing/domain"
)

var Migrations = []database.Migration{
	database.SQL(`
	CREATE TABLE IF NOT EXISTS suppliers (
		id TEXT PRIMARY KEY, code TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
		contact TEXT NOT NULL DEFAULT '', phone TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '',
		tax_code TEXT NOT NULL DEFAULT '', address TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '',
		opening_payable INTEGER NOT NULL DEFAULT 0, active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS payments (
		id TEXT PRIMARY KEY, supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
		document_id TEXT REFERENCES documents(id), amount INTEGER NOT NULL, method TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT '', occurred_at TEXT NOT NULL, cancelled INTEGER NOT NULL DEFAULT 0);
	CREATE INDEX IF NOT EXISTS payments_supplier ON payments(supplier_id);`),
}

var Tables = []string{"payments", "suppliers"}

type Store struct {
	*database.DB
	Numbers numbering.Numbering
}

func (s Store) SupplierCode(ctx context.Context, id string) (string, error) {
	code, err := database.One[string](ctx, s.DB, "SELECT code FROM suppliers WHERE id=?", id)
	if code == nil {
		return "", err
	}
	return *code, nil
}

func (s Store) SaveSupplier(ctx context.Context, x domain.Supplier, isNew bool) error {
	args := []any{x.Code, x.Name, x.Contact, x.Phone, x.Email, x.TaxCode, x.Address, x.Note, x.OpeningPayable, x.Active, x.ID}
	query := "UPDATE suppliers SET code=?,name=?,contact=?,phone=?,email=?,tax_code=?,address=?,note=?,opening_payable=?,active=? WHERE id=?"
	if isNew {
		query = "INSERT INTO suppliers(code,name,contact,phone,email,tax_code,address,note,opening_payable,active,id,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)"
		args = append(args, x.CreatedAt)
	}
	_, err := s.Exec(ctx, query, args...)
	return err
}
func (s Store) NextSupplierCode(ctx context.Context) (string, error) {
	return s.Numbers.Next(ctx, numbering.Series{Key: "supplier", Table: "suppliers", Column: "code", Width: 4})
}
func (s Store) SupplierCodeTaken(ctx context.Context, code, exceptID string) (bool, error) {
	return database.Exists(ctx, s.DB, "SELECT 1 FROM suppliers WHERE code=? AND id<>?", code, exceptID)
}

const paymentColumns = "p.id,p.supplier_id,p.document_id,p.amount,p.method,p.note,p.occurred_at,p.cancelled"

func (s Store) Payment(ctx context.Context, supplierID, id string) (*domain.Payment, error) {
	return database.One[domain.Payment](ctx, s.DB, "SELECT "+paymentColumns+" FROM payments p WHERE p.id=? AND p.supplier_id=?", id, supplierID)
}
func (s Store) SavePayment(ctx context.Context, p domain.Payment) error {
	_, err := s.Exec(ctx, `INSERT INTO payments(id,supplier_id,document_id,amount,method,note,occurred_at,cancelled) VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET cancelled=excluded.cancelled`, p.ID, p.SupplierID, p.DocumentID, p.Amount, p.Method, p.Note, p.OccurredAt, p.Cancelled)
	return err
}
func (s Store) CancelPaymentsOf(ctx context.Context, documentID string) error {
	_, err := s.Exec(ctx, "UPDATE payments SET cancelled=1 WHERE document_id=?", documentID)
	return err
}

const supplierRows = `SELECT s.id,s.code,s.name,s.contact,s.phone,s.email,s.tax_code,s.address,s.note,s.opening_payable,s.active,s.created_at,
	s.opening_payable + coalesce(d.purchased,0) - coalesce(d.returned,0) - coalesce(p.paid,0) AS payable,
	coalesce(d.purchased,0) AS purchased, d.last_activity
	FROM suppliers s
	LEFT JOIN (SELECT supplier_id, sum(CASE WHEN type='receipt' THEN total ELSE 0 END) AS purchased,
		sum(CASE WHEN type='supplier_return' THEN total ELSE 0 END) AS returned, max(occurred_at) AS last_activity
		FROM documents WHERE status='completed' AND supplier_id IS NOT NULL GROUP BY supplier_id) d ON d.supplier_id=s.id
	LEFT JOIN (SELECT supplier_id, sum(amount) AS paid FROM payments WHERE cancelled=0 GROUP BY supplier_id) p ON p.supplier_id=s.id`

func (s Store) Suppliers(ctx context.Context) ([]app.SupplierView, error) {
	return database.All[app.SupplierView](ctx, s.DB, supplierRows+" ORDER BY s.code")
}
func (s Store) SupplierView(ctx context.Context, id string) (*app.SupplierView, error) {
	return database.One[app.SupplierView](ctx, s.DB, supplierRows+" WHERE s.id=?", id)
}
func (s Store) TotalPayable(ctx context.Context) (int64, error) {
	total, err := database.One[int64](ctx, s.DB, "SELECT coalesce(sum(payable),0) FROM ("+supplierRows+")")
	if total == nil {
		return 0, err
	}
	return *total, nil
}
func (s Store) Payments(ctx context.Context, supplierID string) ([]app.PaymentView, error) {
	return database.All[app.PaymentView](ctx, s.DB, "SELECT "+paymentColumns+`, d.number FROM payments p LEFT JOIN documents d ON d.id=p.document_id
		WHERE p.supplier_id=? AND p.cancelled=0 ORDER BY p.occurred_at DESC`, supplierID)
}
