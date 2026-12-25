// Package sqlite stores the warehouse in SQLite. The tables are those of the JavaScript releases of Flint Kho,
// so a client's existing file opens as it is.
package sqlite

import "flintsoftware.vn/flint-kho/internal/platform/database"

var Migrations = []database.Migration{
	database.SQL(`
	CREATE TABLE IF NOT EXISTS warehouses (
		id TEXT PRIMARY KEY, code TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
		address TEXT NOT NULL DEFAULT '', active INTEGER NOT NULL DEFAULT 1);
	CREATE TABLE IF NOT EXISTS categories (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE);
	CREATE TABLE IF NOT EXISTS items (
		id TEXT PRIMARY KEY, code TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
		unit TEXT NOT NULL, category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
		barcode TEXT NOT NULL DEFAULT '', cost INTEGER NOT NULL DEFAULT 0, price INTEGER NOT NULL DEFAULT 0,
		min_stock REAL NOT NULL DEFAULT 0, fields TEXT NOT NULL DEFAULT '{}', note TEXT NOT NULL DEFAULT '',
		active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS balances (
		item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
		warehouse_id TEXT NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
		qty REAL NOT NULL DEFAULT 0, PRIMARY KEY (item_id, warehouse_id));
	CREATE TABLE IF NOT EXISTS documents (
		id TEXT PRIMARY KEY, type TEXT NOT NULL CHECK (type IN ('receipt','issue','transfer','count','supplier_return')),
		number TEXT NOT NULL UNIQUE, status TEXT NOT NULL CHECK (status IN ('draft','completed','cancelled')),
		warehouse_id TEXT NOT NULL REFERENCES warehouses(id), to_warehouse_id TEXT REFERENCES warehouses(id),
		supplier_id TEXT REFERENCES suppliers(id), reason TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '',
		ref TEXT NOT NULL DEFAULT '', occurred_at TEXT NOT NULL, subtotal INTEGER NOT NULL DEFAULT 0,
		discount INTEGER NOT NULL DEFAULT 0, total INTEGER NOT NULL DEFAULT 0, paid INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL, completed_at TEXT, cancelled_at TEXT);
	CREATE INDEX IF NOT EXISTS documents_type_time ON documents(type, occurred_at DESC);
	CREATE TABLE IF NOT EXISTS document_lines (
		id INTEGER PRIMARY KEY AUTOINCREMENT, document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
		item_id TEXT NOT NULL REFERENCES items(id), qty REAL NOT NULL DEFAULT 0, unit_cost INTEGER NOT NULL DEFAULT 0,
		book_qty REAL, actual_qty REAL);
	CREATE INDEX IF NOT EXISTS document_lines_document ON document_lines(document_id);
	CREATE TABLE IF NOT EXISTS ledger (
		id INTEGER PRIMARY KEY AUTOINCREMENT, item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
		warehouse_id TEXT NOT NULL REFERENCES warehouses(id), document_id TEXT REFERENCES documents(id),
		delta REAL NOT NULL, balance_after REAL NOT NULL, unit_cost INTEGER NOT NULL, occurred_at TEXT NOT NULL,
		reversal INTEGER NOT NULL DEFAULT 0);
	CREATE INDEX IF NOT EXISTS ledger_item ON ledger(item_id, id DESC);
	CREATE INDEX IF NOT EXISTS ledger_document ON ledger(document_id);`),
	database.AddColumn("document_lines", "cost_before", "INTEGER"),
	database.AddColumn("document_lines", "cost_after", "INTEGER"),
	database.SQL("CREATE TABLE IF NOT EXISTS item_images (item_id TEXT PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE, data TEXT NOT NULL, updated_at TEXT NOT NULL)"),
}

// Tables in the order they can be emptied for the demo.
var Tables = []string{"item_images", "ledger", "document_lines", "documents", "balances", "items", "categories", "warehouses"}
