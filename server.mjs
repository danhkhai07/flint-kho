// Flint Kho: one-file API + static server. Node >= 22 (node:sqlite), no runtime dependencies.
import { createServer } from 'node:http';
import { readFileSync, existsSync, readdirSync } from 'node:fs';
import { createHash, randomBytes, randomUUID, scryptSync, timingSafeEqual } from 'node:crypto';
import { DatabaseSync } from 'node:sqlite';

const root = new URL('./', import.meta.url);
const config = JSON.parse(readFileSync(new URL(process.env.KHO_CONFIG ?? 'kho.config.json', root)));
const qtyScale = 10 ** (config.quantityDecimals ?? 0);
const roundQty = (n) => Math.round(n * qtyScale) / qtyScale;
const [salt, verifier] = (process.env.KHO_PASSWORD_VERIFIER ?? '').split(':');
const authEnabled = Boolean(salt && verifier);
const demoEnabled = Boolean(config.demo?.enabled) && process.env.KHO_DEMO !== '0';

const db = new DatabaseSync(process.env.KHO_DB ?? 'kho.sqlite');
db.exec(`
  PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;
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
  CREATE TABLE IF NOT EXISTS suppliers (
    id TEXT PRIMARY KEY, code TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
    contact TEXT NOT NULL DEFAULT '', phone TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '',
    tax_code TEXT NOT NULL DEFAULT '', address TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '',
    opening_payable INTEGER NOT NULL DEFAULT 0, active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL);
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
  CREATE TABLE IF NOT EXISTS ledger (
    id INTEGER PRIMARY KEY AUTOINCREMENT, item_id TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    warehouse_id TEXT NOT NULL REFERENCES warehouses(id), document_id TEXT REFERENCES documents(id),
    delta REAL NOT NULL, balance_after REAL NOT NULL, unit_cost INTEGER NOT NULL, occurred_at TEXT NOT NULL,
    reversal INTEGER NOT NULL DEFAULT 0);
  CREATE INDEX IF NOT EXISTS ledger_item ON ledger(item_id, id DESC);
  CREATE TABLE IF NOT EXISTS payments (
    id TEXT PRIMARY KEY, supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
    document_id TEXT REFERENCES documents(id), amount INTEGER NOT NULL, method TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '', occurred_at TEXT NOT NULL, cancelled INTEGER NOT NULL DEFAULT 0);
  CREATE TABLE IF NOT EXISTS sessions (digest TEXT PRIMARY KEY, expires INTEGER NOT NULL);
`);

const DOC_TYPES = ['receipt', 'issue', 'transfer', 'count', 'supplier_return'];
const now = () => new Date().toISOString();

class HttpError extends Error {
  constructor(status, message) { super(message); this.status = status; }
}
const bad = (message) => new HttpError(400, message);

function tx(fn) {
  db.exec('BEGIN IMMEDIATE');
  try { const out = fn(); db.exec('COMMIT'); return out; }
  catch (error) { db.exec('ROLLBACK'); throw error; }
}

const one = (sql, ...args) => db.prepare(sql).get(...args);
const all = (sql, ...args) => db.prepare(sql).all(...args);
const run = (sql, ...args) => db.prepare(sql).run(...args);

// ---------- input helpers ----------
function str(data, key, { max = 200, required = false, label = key } = {}) {
  const value = data[key] ?? '';
  if (typeof value !== 'string' || value.length > max) throw bad(`${label}: tối đa ${max} ký tự.`);
  const out = value.trim();
  if (required && !out) throw bad(`Nhập ${label}.`);
  return out;
}
function money(value, label) {
  const n = Number(value ?? 0);
  if (!Number.isFinite(n) || n < 0 || n > 1e13) throw bad(`${label} không hợp lệ.`);
  return Math.round(n);
}
function qty(value, label, { allowZero = false } = {}) {
  const n = roundQty(Number(value));
  if (!Number.isFinite(n) || n < 0 || (!allowZero && n === 0) || n > 1e9) throw bad(`${label}: số lượng không hợp lệ.`);
  return n;
}
function nextCode(table, prefix, column = 'code') {
  const rows = all(`SELECT ${column} AS c FROM ${table} WHERE ${column} LIKE ?`, prefix + '%');
  const max = rows.reduce((m, r) => Math.max(m, Number(/^\D*(\d+)$/.exec(r.c)?.[1] ?? 0)), 0);
  return prefix + String(max + 1).padStart(table === 'documents' ? 6 : 4, '0');
}
const prefixFor = (key) => config.numbering?.[key] ?? key.slice(0, 2).toUpperCase();

// ---------- master data ----------
function listWarehouses() {
  return all(`SELECT w.*, coalesce(sum(b.qty * i.cost),0) AS stock_value, count(CASE WHEN b.qty>0 THEN 1 END) AS sku_count
    FROM warehouses w LEFT JOIN balances b ON b.warehouse_id=w.id LEFT JOIN items i ON i.id=b.item_id
    GROUP BY w.id ORDER BY w.code`);
}
function saveWarehouse(data, id) {
  const name = str(data, 'name', { required: true, label: 'tên kho' });
  const code = str(data, 'code', { max: 30 }) || (id ? one('SELECT code FROM warehouses WHERE id=?', id)?.code : nextCode('warehouses', prefixFor('warehouse')));
  const address = str(data, 'address', { max: 300 });
  const active = data.active === false ? 0 : 1;
  if (id) {
    if (!active && one('SELECT 1 FROM balances WHERE warehouse_id=? AND qty<>0', id)) throw bad('Kho còn tồn, chuyển hết hàng trước khi ngừng sử dụng.');
    if (!run('UPDATE warehouses SET code=?,name=?,address=?,active=? WHERE id=?', code, name, address, active, id).changes) throw new HttpError(404, 'Không tìm thấy kho.');
    return id;
  }
  const newId = randomUUID();
  run('INSERT INTO warehouses(id,code,name,address,active) VALUES (?,?,?,?,?)', newId, code, name, address, active);
  return newId;
}

function categoryId(name) {
  const clean = (name ?? '').trim();
  if (!clean) return null;
  const found = one('SELECT id FROM categories WHERE name=?', clean);
  if (found) return found.id;
  const id = randomUUID();
  run('INSERT INTO categories(id,name) VALUES (?,?)', id, clean.slice(0, 80));
  return id;
}

const itemSelect = `SELECT i.id,i.code,i.name,i.unit,i.barcode,i.cost,i.price,i.min_stock,i.fields,i.note,i.active,
  c.name AS category, coalesce((SELECT sum(qty) FROM balances b WHERE b.item_id=i.id),0) AS on_hand
  FROM items i LEFT JOIN categories c ON c.id=i.category_id`;
const parseItem = (row) => row && ({ ...row, fields: JSON.parse(row.fields), active: Boolean(row.active) });

function saveItem(data, id) {
  const name = str(data, 'name', { required: true, label: 'tên ' + config.labels.itemShort });
  const unit = str(data, 'unit', { max: 30, required: true, label: 'đơn vị tính' });
  const code = str(data, 'code', { max: 40 }) || (id ? one('SELECT code FROM items WHERE id=?', id)?.code : nextCode('items', prefixFor('item')));
  const fields = {};
  for (const f of config.itemFields ?? []) fields[f.id] = typeof data.fields?.[f.id] === 'string' ? data.fields[f.id].trim().slice(0, 200) : '';
  const values = [code, name, unit, categoryId(str(data, 'category', { max: 80 })), str(data, 'barcode', { max: 60 }),
    money(data.price, 'Giá bán'), qty(data.min_stock ?? 0, 'Định mức tồn', { allowZero: true }), JSON.stringify(fields),
    str(data, 'note', { max: 1000 }), data.active === false ? 0 : 1];
  try {
    if (id) {
      if (!run('UPDATE items SET code=?,name=?,unit=?,category_id=?,barcode=?,price=?,min_stock=?,fields=?,note=?,active=? WHERE id=?', ...values, id).changes) throw new HttpError(404, 'Không tìm thấy.');
      return id;
    }
    const newId = randomUUID();
    const cost = money(data.cost, 'Giá vốn');
    run('INSERT INTO items(code,name,unit,category_id,barcode,price,min_stock,fields,note,active,id,cost,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)', ...values, newId, cost, now());
    return newId;
  } catch (error) {
    if (String(error.message).includes('UNIQUE')) throw bad(`Mã ${code} đã tồn tại.`);
    throw error;
  }
}

function supplierRows(where = '', ...args) {
  return all(`SELECT s.*,
    s.opening_payable
      + coalesce((SELECT sum(total) FROM documents d WHERE d.supplier_id=s.id AND d.type='receipt' AND d.status='completed'),0)
      - coalesce((SELECT sum(total) FROM documents d WHERE d.supplier_id=s.id AND d.type='supplier_return' AND d.status='completed'),0)
      - coalesce((SELECT sum(amount) FROM payments p WHERE p.supplier_id=s.id AND p.cancelled=0),0) AS payable,
    coalesce((SELECT sum(total) FROM documents d WHERE d.supplier_id=s.id AND d.type='receipt' AND d.status='completed'),0) AS purchased,
    (SELECT max(occurred_at) FROM documents d WHERE d.supplier_id=s.id AND d.status='completed') AS last_activity
    FROM suppliers s ${where} ORDER BY s.code`, ...args).map((r) => ({ ...r, active: Boolean(r.active) }));
}
function saveSupplier(data, id) {
  const name = str(data, 'name', { required: true, label: 'tên nhà cung cấp' });
  const code = str(data, 'code', { max: 40 }) || (id ? one('SELECT code FROM suppliers WHERE id=?', id)?.code : nextCode('suppliers', prefixFor('supplier')));
  const values = [code, name, str(data, 'contact', { max: 120 }), str(data, 'phone', { max: 60 }), str(data, 'email', { max: 160 }),
    str(data, 'tax_code', { max: 40 }), str(data, 'address', { max: 300 }), str(data, 'note', { max: 1000 }),
    money(data.opening_payable, 'Nợ đầu kỳ'), data.active === false ? 0 : 1];
  try {
    if (id) {
      if (!run('UPDATE suppliers SET code=?,name=?,contact=?,phone=?,email=?,tax_code=?,address=?,note=?,opening_payable=?,active=? WHERE id=?', ...values, id).changes) throw new HttpError(404, 'Không tìm thấy.');
      return id;
    }
    const newId = randomUUID();
    run('INSERT INTO suppliers(code,name,contact,phone,email,tax_code,address,note,opening_payable,active,id,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)', ...values, newId, now());
    return newId;
  } catch (error) {
    if (String(error.message).includes('UNIQUE')) throw bad(`Mã ${code} đã tồn tại.`);
    throw error;
  }
}

// ---------- stock engine ----------
const balanceOf = (itemId, whId) => one('SELECT qty FROM balances WHERE item_id=? AND warehouse_id=?', itemId, whId)?.qty ?? 0;
function move(itemId, whId, delta, docId, unitCost, at, reversal = 0) {
  const after = roundQty(balanceOf(itemId, whId) + delta);
  if (after < 0 && !config.allowNegativeStock) {
    const item = one('SELECT code,name FROM items WHERE id=?', itemId);
    const wh = one('SELECT name FROM warehouses WHERE id=?', whId);
    throw bad(`Không đủ tồn: ${item.code} ${item.name} tại ${wh.name} chỉ còn ${balanceOf(itemId, whId)}.`);
  }
  run('INSERT INTO balances(item_id,warehouse_id,qty) VALUES (?,?,?) ON CONFLICT(item_id,warehouse_id) DO UPDATE SET qty=excluded.qty', itemId, whId, after);
  run('INSERT INTO ledger(item_id,warehouse_id,document_id,delta,balance_after,unit_cost,occurred_at,reversal) VALUES (?,?,?,?,?,?,?,?)',
    itemId, whId, docId, roundQty(delta), after, unitCost, at, reversal);
}
// Moving weighted average cost across all warehouses (like most VN retail software).
function receiveCost(itemId, addQty, unitCost) {
  const item = one('SELECT cost FROM items WHERE id=?', itemId);
  const onHand = Math.max(0, one('SELECT coalesce(sum(qty),0) AS q FROM balances WHERE item_id=?', itemId).q);
  const cost = onHand + addQty > 0 ? Math.round((onHand * item.cost + addQty * unitCost) / (onHand + addQty)) : unitCost;
  run('UPDATE items SET cost=? WHERE id=?', cost, itemId);
}

function getDocument(id) {
  const doc = one(`SELECT d.*, w.name AS warehouse_name, w2.name AS to_warehouse_name, s.name AS supplier_name, s.code AS supplier_code
    FROM documents d JOIN warehouses w ON w.id=d.warehouse_id LEFT JOIN warehouses w2 ON w2.id=d.to_warehouse_id
    LEFT JOIN suppliers s ON s.id=d.supplier_id WHERE d.id=?`, id);
  if (!doc) throw new HttpError(404, 'Không tìm thấy phiếu.');
  doc.lines = all(`SELECT l.*, i.code, i.name, i.unit, i.cost AS current_cost,
      coalesce((SELECT qty FROM balances b WHERE b.item_id=l.item_id AND b.warehouse_id=?),0) AS stock
    FROM document_lines l JOIN items i ON i.id=l.item_id WHERE l.document_id=? ORDER BY l.id`, doc.warehouse_id, id);
  return doc;
}

function writeDocument(data, id) {
  const existing = id ? one('SELECT * FROM documents WHERE id=?', id) : null;
  if (id && !existing) throw new HttpError(404, 'Không tìm thấy phiếu.');
  if (existing && existing.status !== 'draft') throw bad('Chỉ sửa được phiếu tạm.');
  const type = existing?.type ?? data.type;
  if (!DOC_TYPES.includes(type)) throw bad('Loại phiếu không hợp lệ.');
  const wh = one('SELECT id FROM warehouses WHERE id=? AND active=1', data.warehouse_id);
  if (!wh) throw bad('Chọn kho.');
  let toWh = null; let supplier = null; let reason = '';
  if (type === 'transfer') {
    toWh = one('SELECT id FROM warehouses WHERE id=? AND active=1', data.to_warehouse_id)?.id;
    if (!toWh || toWh === wh.id) throw bad('Chọn kho nhận khác kho xuất.');
  }
  if (type === 'receipt' || type === 'supplier_return') {
    supplier = one('SELECT id FROM suppliers WHERE id=?', data.supplier_id)?.id;
    if (!supplier) throw bad('Chọn nhà cung cấp.');
  }
  if (type === 'issue') {
    reason = (config.issueReasons ?? []).some((r) => r.id === data.reason) ? data.reason : '';
    if (!reason) throw bad('Chọn lý do xuất.');
  }
  if (!Array.isArray(data.lines) || data.lines.length === 0) throw bad('Thêm ít nhất một dòng hàng.');
  if (data.lines.length > 500) throw bad('Tối đa 500 dòng mỗi phiếu.');
  const seen = new Set();
  const lines = data.lines.map((line, index) => {
    const item = one('SELECT id, code, cost FROM items WHERE id=?', line.item_id);
    if (!item) throw bad(`Dòng ${index + 1}: hàng không tồn tại.`);
    if (seen.has(item.id)) throw bad(`${item.code} bị lặp, gộp thành một dòng.`);
    seen.add(item.id);
    if (type === 'count') return { item_id: item.id, qty: 0, unit_cost: item.cost, actual_qty: qty(line.actual_qty, item.code, { allowZero: true }) };
    const unitCost = ['receipt', 'supplier_return'].includes(type) ? money(line.unit_cost, `${item.code} đơn giá`) : item.cost;
    return { item_id: item.id, qty: qty(line.qty, item.code), unit_cost: unitCost, actual_qty: null };
  });
  const subtotal = lines.reduce((s, l) => s + Math.round(l.qty * l.unit_cost), 0);
  const discount = type === 'receipt' ? Math.min(money(data.discount, 'Chiết khấu'), subtotal) : 0;
  const total = subtotal - discount;
  const paid = type === 'receipt' ? Math.min(money(data.paid, 'Tiền trả NCC'), total) : 0;
  const occurredAt = data.occurred_at && !Number.isNaN(Date.parse(data.occurred_at)) ? new Date(data.occurred_at).toISOString() : now();
  const docId = id ?? randomUUID();
  const fields = [wh.id, toWh, supplier, reason, str(data, 'note', { max: 1000 }), str(data, 'ref', { max: 80 }), occurredAt, subtotal, discount, total, paid];
  if (existing) {
    run('UPDATE documents SET warehouse_id=?,to_warehouse_id=?,supplier_id=?,reason=?,note=?,ref=?,occurred_at=?,subtotal=?,discount=?,total=?,paid=? WHERE id=?', ...fields, docId);
    run('DELETE FROM document_lines WHERE document_id=?', docId);
  } else {
    run('INSERT INTO documents(warehouse_id,to_warehouse_id,supplier_id,reason,note,ref,occurred_at,subtotal,discount,total,paid,id,type,number,status,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)',
      ...fields, docId, type, nextCode('documents', prefixFor(type), 'number'), 'draft', now());
  }
  const insert = db.prepare('INSERT INTO document_lines(document_id,item_id,qty,unit_cost,actual_qty) VALUES (?,?,?,?,?)');
  for (const l of lines) insert.run(docId, l.item_id, l.qty, l.unit_cost, l.actual_qty);
  return docId;
}

function completeDocument(id) {
  const doc = getDocument(id);
  if (doc.status !== 'draft') throw bad('Phiếu đã được xử lý.');
  const at = doc.occurred_at;
  for (const line of doc.lines) {
    if (doc.type === 'receipt') {
      receiveCost(line.item_id, line.qty, line.unit_cost);
      move(line.item_id, doc.warehouse_id, line.qty, id, line.unit_cost, at);
    } else if (doc.type === 'issue' || doc.type === 'supplier_return') {
      move(line.item_id, doc.warehouse_id, -line.qty, id, line.current_cost, at);
    } else if (doc.type === 'transfer') {
      move(line.item_id, doc.warehouse_id, -line.qty, id, line.current_cost, at);
      move(line.item_id, doc.to_warehouse_id, line.qty, id, line.current_cost, at);
    } else if (doc.type === 'count') {
      const book = balanceOf(line.item_id, doc.warehouse_id);
      const delta = roundQty(line.actual_qty - book);
      run('UPDATE document_lines SET book_qty=?, qty=?, unit_cost=? WHERE id=?', book, delta, line.current_cost, line.id);
      if (delta !== 0) move(line.item_id, doc.warehouse_id, delta, id, line.current_cost, at);
    }
  }
  if (doc.type === 'count') {
    const value = one('SELECT coalesce(sum(qty*unit_cost),0) AS v FROM document_lines WHERE document_id=?', id).v;
    run('UPDATE documents SET subtotal=?, total=? WHERE id=?', Math.round(value), Math.round(value), id);
  }
  if (doc.type === 'issue' || doc.type === 'transfer') {
    run('UPDATE document_lines SET unit_cost=(SELECT cost FROM items WHERE items.id=document_lines.item_id) WHERE document_id=?', id);
    const value = one('SELECT coalesce(sum(qty*unit_cost),0) AS v FROM document_lines WHERE document_id=?', id).v;
    run('UPDATE documents SET subtotal=?, total=? WHERE id=?', Math.round(value), Math.round(value), id);
  }
  if (doc.type === 'receipt' && doc.paid > 0) {
    run('INSERT INTO payments(id,supplier_id,document_id,amount,method,note,occurred_at) VALUES (?,?,?,?,?,?,?)',
      randomUUID(), doc.supplier_id, id, doc.paid, config.paymentMethods?.[0] ?? '', 'Thanh toán khi nhập ' + doc.number, at);
  }
  run("UPDATE documents SET status='completed', completed_at=? WHERE id=?", now(), id);
}

function cancelDocument(id) {
  const doc = getDocument(id);
  if (doc.status === 'cancelled') throw bad('Phiếu đã hủy.');
  if (doc.status === 'completed') {
    const at = now();
    for (const entry of all('SELECT * FROM ledger WHERE document_id=? AND reversal=0 ORDER BY id DESC', id)) {
      move(entry.item_id, entry.warehouse_id, -entry.delta, id, entry.unit_cost, at, 1);
    }
    run('UPDATE payments SET cancelled=1 WHERE document_id=?', id);
  }
  run("UPDATE documents SET status='cancelled', cancelled_at=? WHERE id=?", now(), id);
}

function listDocuments(params) {
  const where = []; const args = [];
  if (DOC_TYPES.includes(params.get('type'))) { where.push('d.type=?'); args.push(params.get('type')); }
  if (['draft', 'completed', 'cancelled'].includes(params.get('status'))) { where.push('d.status=?'); args.push(params.get('status')); }
  if (params.get('warehouse')) { where.push('(d.warehouse_id=? OR d.to_warehouse_id=?)'); args.push(params.get('warehouse'), params.get('warehouse')); }
  if (params.get('supplier')) { where.push('d.supplier_id=?'); args.push(params.get('supplier')); }
  const q = params.get('q')?.trim();
  if (q) { where.push('(d.number LIKE ? OR d.note LIKE ? OR d.ref LIKE ? OR s.name LIKE ?)'); args.push(...Array(4).fill(`%${q}%`)); }
  return all(`SELECT d.id,d.type,d.number,d.status,d.reason,d.note,d.ref,d.occurred_at,d.total,d.paid,
      w.name AS warehouse_name, w2.name AS to_warehouse_name, s.name AS supplier_name,
      (SELECT count(*) FROM document_lines l WHERE l.document_id=d.id) AS line_count,
      (SELECT coalesce(sum(abs(qty)),0) FROM document_lines l WHERE l.document_id=d.id) AS total_qty
    FROM documents d JOIN warehouses w ON w.id=d.warehouse_id LEFT JOIN warehouses w2 ON w2.id=d.to_warehouse_id
    LEFT JOIN suppliers s ON s.id=d.supplier_id ${where.length ? 'WHERE ' + where.join(' AND ') : ''}
    ORDER BY d.occurred_at DESC, d.number DESC LIMIT 500`, ...args);
}

function stock(params) {
  const wh = params.get('warehouse');
  const args = [];
  const qtyExpr = wh ? 'coalesce((SELECT qty FROM balances b WHERE b.item_id=i.id AND b.warehouse_id=?),0)' : 'coalesce((SELECT sum(qty) FROM balances b WHERE b.item_id=i.id),0)';
  if (wh) args.push(wh);
  const where = ['i.active=1'];
  const q = params.get('q')?.trim();
  if (q) { where.push('(i.code LIKE ? OR i.name LIKE ? OR i.barcode LIKE ?)'); args.push(`%${q}%`, `%${q}%`, `%${q}%`); }
  if (params.get('category')) { where.push('c.name=?'); args.push(params.get('category')); }
  let rows = all(`SELECT i.id,i.code,i.name,i.unit,i.cost,i.price,i.min_stock,c.name AS category, ${qtyExpr} AS qty
    FROM items i LEFT JOIN categories c ON c.id=i.category_id WHERE ${where.join(' AND ')} ORDER BY i.code`, ...args);
  const byWh = all('SELECT item_id, warehouse_id, qty FROM balances');
  rows = rows.map((r) => ({ ...r, value: Math.round(r.qty * r.cost), low: r.qty <= r.min_stock,
    per_warehouse: Object.fromEntries(byWh.filter((b) => b.item_id === r.id).map((b) => [b.warehouse_id, b.qty])) }));
  const filter = params.get('filter');
  if (filter === 'low') rows = rows.filter((r) => r.low && r.qty > 0);
  if (filter === 'out') rows = rows.filter((r) => r.qty <= 0);
  if (filter === 'in') rows = rows.filter((r) => r.qty > 0);
  return rows;
}

function overview() {
  const totals = one(`SELECT coalesce(sum(b.qty*i.cost),0) AS value, coalesce(sum(b.qty),0) AS qty FROM balances b JOIN items i ON i.id=b.item_id`);
  const itemRows = stock(new URLSearchParams());
  const since = new Date(Date.now() - 30 * 864e5).toISOString();
  const flows = all(`SELECT substr(l.occurred_at,1,10) AS day,
      sum(CASE WHEN delta>0 AND d.type='receipt' THEN delta*l.unit_cost ELSE 0 END) AS in_value,
      sum(CASE WHEN delta<0 AND d.type IN ('issue','supplier_return') THEN -delta*l.unit_cost ELSE 0 END) AS out_value
    FROM ledger l JOIN documents d ON d.id=l.document_id WHERE l.reversal=0 AND d.status='completed' AND l.occurred_at>=? GROUP BY day ORDER BY day`, since);
  const top = all(`SELECT i.code,i.name,i.unit, sum(-l.delta) AS qty FROM ledger l JOIN documents d ON d.id=l.document_id JOIN items i ON i.id=l.item_id
    WHERE d.type='issue' AND d.status='completed' AND l.reversal=0 AND l.occurred_at>=? GROUP BY i.id ORDER BY qty DESC LIMIT 5`, since);
  return {
    stock_value: Math.round(totals.value), stock_qty: totals.qty,
    sku_total: itemRows.length, sku_low: itemRows.filter((r) => r.low && r.qty > 0).length, sku_out: itemRows.filter((r) => r.qty <= 0).length,
    payable: supplierRows().reduce((s, r) => s + r.payable, 0),
    drafts: one("SELECT count(*) AS n FROM documents WHERE status='draft'").n,
    flows, top, low: itemRows.filter((r) => r.low).sort((a, b) => a.qty - b.qty).slice(0, 8),
    recent: listDocuments(new URLSearchParams()).slice(0, 8),
    warehouses: listWarehouses(),
  };
}

// ---------- demo seed ----------
function seedDemo() {
  const seed = JSON.parse(readFileSync(new URL(config.demo.seed, root)));
  tx(() => {
    for (const t of ['payments', 'ledger', 'document_lines', 'documents', 'balances', 'items', 'categories', 'suppliers', 'warehouses']) run(`DELETE FROM ${t}`);
    const wh = {}; const items = {}; const sup = {};
    for (const w of seed.warehouses) wh[w.code] = saveWarehouse(w);
    for (const c of seed.categories) categoryId(c);
    for (const i of seed.items) items[i.code] = saveItem({ ...i, min_stock: i.minStock });
    for (const s of seed.suppliers) sup[s.code] = saveSupplier({ ...s, tax_code: s.taxCode, opening_payable: s.openingPayable });
    const day = (n) => { const d = new Date(Date.now() - n * 864e5); d.setHours(9 + (n % 7), (n * 13) % 60, 0, 0); return d.toISOString(); };
    for (const d of seed.documents) {
      const id = writeDocument({
        type: d.type, warehouse_id: wh[d.warehouse], to_warehouse_id: wh[d.toWarehouse], supplier_id: sup[d.supplier],
        reason: d.reason, note: d.note ?? '', paid: d.paid ?? 0, occurred_at: day(d.daysAgo),
        lines: d.lines.map(([code, q, cost]) => d.type === 'count' ? { item_id: items[code], actual_qty: q } : { item_id: items[code], qty: q, unit_cost: cost }),
      });
      if (!d.draft) completeDocument(id);
    }
    for (const p of seed.payments ?? []) {
      run('INSERT INTO payments(id,supplier_id,amount,method,note,occurred_at) VALUES (?,?,?,?,?,?)', randomUUID(), sup[p.supplier], p.amount, p.method, p.note, day(p.daysAgo));
    }
  });
}
if (demoEnabled && !one('SELECT 1 FROM warehouses LIMIT 1')) seedDemo();

// ---------- http ----------
const cookieName = 'flint_kho';
const digest = (t) => createHash('sha256').update(t).digest('hex');
function signedIn(req) {
  if (!authEnabled) return true;
  const token = (req.headers.cookie ?? '').split(';').map((p) => p.trim()).find((p) => p.startsWith(cookieName + '='))?.slice(cookieName.length + 1);
  return Boolean(token && one('SELECT 1 FROM sessions WHERE digest=? AND expires>?', digest(token), Date.now()));
}

function reply(res, status, body, type = 'application/json; charset=utf-8') {
  res.writeHead(status, { 'Content-Type': type });
  res.end(typeof body === 'string' || Buffer.isBuffer(body) ? body : JSON.stringify(body));
}
async function readBody(req) {
  const chunks = []; let size = 0;
  for await (const c of req) { size += c.length; if (size > 512_000) throw new HttpError(413, 'Nội dung quá lớn.'); chunks.push(c); }
  if (!size) return {};
  try { const v = JSON.parse(Buffer.concat(chunks)); if (v && typeof v === 'object' && !Array.isArray(v)) return v; } catch { /* fallthrough */ }
  throw bad('Dữ liệu gửi lên không hợp lệ.');
}
const csvCell = (v) => /[",\n]/.test(String(v ?? '')) ? `"${String(v).replaceAll('"', '""')}"` : String(v ?? '');

async function api(req, res, path, params) {
  const method = req.method;
  if (path === '/api/config' && method === 'GET') {
    return reply(res, 200, { ...config, demo: { enabled: demoEnabled }, auth: { enabled: authEnabled, signedIn: signedIn(req) } });
  }
  if (path === '/api/login' && method === 'POST') {
    const { password } = await readBody(req);
    if (!authEnabled) return reply(res, 200, { ok: true });
    const ok = typeof password === 'string' && password.length < 512 && timingSafeEqual(scryptSync(password, salt, 32), Buffer.from(verifier, 'hex'));
    if (!ok) throw new HttpError(401, 'Mật khẩu không đúng.');
    const token = randomBytes(32).toString('hex');
    run('INSERT INTO sessions VALUES (?,?)', digest(token), Date.now() + 7 * 864e5);
    res.setHeader('Set-Cookie', `${cookieName}=${token}; Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Lax`);
    return reply(res, 200, { ok: true });
  }
  if (!signedIn(req)) throw new HttpError(401, 'Đăng nhập để tiếp tục.');
  if (method !== 'GET') {
    const origin = req.headers.origin;
    if (origin && new URL(origin).host !== req.headers.host) throw new HttpError(403, 'Yêu cầu không hợp lệ.');
  }
  const body = ['POST', 'PUT'].includes(method) ? await readBody(req) : null;
  let m;

  if (path === '/api/overview') return reply(res, 200, overview());
  if (path === '/api/demo/reset' && method === 'POST') {
    if (!demoEnabled) throw new HttpError(404, 'Không tìm thấy.');
    seedDemo();
    return reply(res, 200, { ok: true });
  }
  if (path === '/api/warehouses') {
    if (method === 'GET') return reply(res, 200, listWarehouses());
    if (method === 'POST') return reply(res, 201, { id: tx(() => saveWarehouse(body)) });
  }
  if ((m = /^\/api\/warehouses\/([\w-]+)$/.exec(path)) && method === 'PUT') return reply(res, 200, { id: tx(() => saveWarehouse(body, m[1])) });
  if (path === '/api/categories' && method === 'GET') return reply(res, 200, all('SELECT name FROM categories ORDER BY name').map((r) => r.name));

  if (path === '/api/items') {
    if (method === 'GET') {
      const q = params.get('q')?.trim();
      const rows = q ? all(`${itemSelect} WHERE i.code LIKE ? OR i.name LIKE ? OR i.barcode LIKE ? ORDER BY i.code LIMIT 50`, `%${q}%`, `%${q}%`, `%${q}%`)
        : all(`${itemSelect} ORDER BY i.code`);
      return reply(res, 200, rows.map(parseItem));
    }
    if (method === 'POST') return reply(res, 201, { id: tx(() => saveItem(body)) });
  }
  if ((m = /^\/api\/items\/([\w-]+)$/.exec(path))) {
    if (method === 'GET') {
      const item = parseItem(one(`${itemSelect} WHERE i.id=?`, m[1]));
      if (!item) throw new HttpError(404, 'Không tìm thấy.');
      item.balances = all('SELECT w.id AS warehouse_id, w.name, coalesce(b.qty,0) AS qty FROM warehouses w LEFT JOIN balances b ON b.warehouse_id=w.id AND b.item_id=? ORDER BY w.code', m[1]);
      item.ledger = all(`SELECT l.*, d.number, d.type, d.reason, w.name AS warehouse_name FROM ledger l LEFT JOIN documents d ON d.id=l.document_id
        JOIN warehouses w ON w.id=l.warehouse_id WHERE l.item_id=? ORDER BY l.id DESC LIMIT 300`, m[1]);
      return reply(res, 200, item);
    }
    if (method === 'PUT') return reply(res, 200, { id: tx(() => saveItem(body, m[1])) });
  }

  if (path === '/api/stock' && method === 'GET') return reply(res, 200, stock(params));
  if (path === '/api/stock.csv' && method === 'GET') {
    const whs = listWarehouses();
    const head = ['Mã', 'Tên', 'Nhóm', 'ĐVT', ...whs.map((w) => w.name), 'Tổng tồn', 'Giá vốn', 'Giá trị tồn', 'Định mức'];
    const lines = stock(params).map((r) => [r.code, r.name, r.category, r.unit, ...whs.map((w) => r.per_warehouse[w.id] ?? 0), r.qty, r.cost, r.value, r.min_stock].map(csvCell).join(','));
    res.setHeader('Content-Disposition', 'attachment; filename="ton-kho.csv"');
    return reply(res, 200, '﻿' + [head.map(csvCell).join(','), ...lines].join('\n'), 'text/csv; charset=utf-8');
  }

  if (path === '/api/suppliers') {
    if (method === 'GET') return reply(res, 200, supplierRows());
    if (method === 'POST') return reply(res, 201, { id: tx(() => saveSupplier(body)) });
  }
  if ((m = /^\/api\/suppliers\/([\w-]+)$/.exec(path))) {
    if (method === 'GET') {
      const s = supplierRows('WHERE s.id=?', m[1])[0];
      if (!s) throw new HttpError(404, 'Không tìm thấy.');
      s.documents = listDocuments(new URLSearchParams({ supplier: m[1] }));
      s.payments = all('SELECT p.*, d.number FROM payments p LEFT JOIN documents d ON d.id=p.document_id WHERE p.supplier_id=? AND p.cancelled=0 ORDER BY p.occurred_at DESC', m[1]);
      return reply(res, 200, s);
    }
    if (method === 'PUT') return reply(res, 200, { id: tx(() => saveSupplier(body, m[1])) });
  }
  if ((m = /^\/api\/suppliers\/([\w-]+)\/payments$/.exec(path)) && method === 'POST') {
    const amount = money(body.amount, 'Số tiền');
    if (!amount) throw bad('Nhập số tiền.');
    if (!one('SELECT 1 FROM suppliers WHERE id=?', m[1])) throw new HttpError(404, 'Không tìm thấy.');
    run('INSERT INTO payments(id,supplier_id,amount,method,note,occurred_at) VALUES (?,?,?,?,?,?)', randomUUID(), m[1], amount,
      str(body, 'method', { max: 60 }), str(body, 'note', { max: 300 }), now());
    return reply(res, 201, { ok: true });
  }

  if (path === '/api/documents') {
    if (method === 'GET') return reply(res, 200, listDocuments(params));
    if (method === 'POST') {
      const id = tx(() => { const id = writeDocument(body); if (body.complete) completeDocument(id); return id; });
      return reply(res, 201, getDocument(id));
    }
  }
  if ((m = /^\/api\/documents\/([\w-]+)(?:\/(complete|cancel))?$/.exec(path))) {
    const [, id, action] = m;
    if (!action && method === 'GET') return reply(res, 200, getDocument(id));
    if (!action && method === 'PUT') { tx(() => { writeDocument(body, id); if (body.complete) completeDocument(id); }); return reply(res, 200, getDocument(id)); }
    if (!action && method === 'DELETE') {
      const doc = one('SELECT status FROM documents WHERE id=?', id);
      if (doc?.status !== 'draft') throw bad('Chỉ xóa được phiếu tạm, phiếu đã hoàn thành thì hủy.');
      run('DELETE FROM documents WHERE id=?', id);
      return reply(res, 200, { ok: true });
    }
    if (action === 'complete' && method === 'POST') { tx(() => completeDocument(id)); return reply(res, 200, getDocument(id)); }
    if (action === 'cancel' && method === 'POST') { tx(() => cancelDocument(id)); return reply(res, 200, getDocument(id)); }
  }
  throw new HttpError(404, 'Không tìm thấy.');
}

// static
const dist = new URL('./dist/', root);
const types = { js: 'text/javascript', css: 'text/css', svg: 'image/svg+xml', woff2: 'font/woff2', woff: 'font/woff', png: 'image/png', ico: 'image/x-icon', webmanifest: 'application/manifest+json' };
const assets = new Map();
function loadAssets(dir = dist, prefix = '/') {
  if (!existsSync(dir)) return;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) loadAssets(new URL(entry.name + '/', dir), prefix + entry.name + '/');
    else if (types[entry.name.split('.').at(-1)]) assets.set(prefix + entry.name, { type: types[entry.name.split('.').at(-1)], body: readFileSync(new URL(entry.name, dir)) });
  }
}
loadAssets();
const html = existsSync(new URL('index.html', dist)) ? readFileSync(new URL('index.html', dist)) : 'Chạy npm run build trước.';
const csp = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors " + (process.env.KHO_FRAME_ANCESTORS ?? "'self'");

createServer(async (req, res) => {
  res.setHeader('X-Content-Type-Options', 'nosniff');
  res.setHeader('Referrer-Policy', 'same-origin');
  res.setHeader('Content-Security-Policy', csp);
  try {
    const url = new URL(req.url, 'http://localhost');
    if (url.pathname.startsWith('/api/')) {
      res.setHeader('Cache-Control', 'no-store');
      return await api(req, res, url.pathname, url.searchParams);
    }
    const asset = assets.get(url.pathname);
    if (asset && url.pathname !== '/index.html') {
      res.setHeader('Cache-Control', url.pathname.startsWith('/assets/') ? 'public, max-age=31536000, immutable' : 'no-cache');
      return reply(res, 200, asset.body, asset.type);
    }
    res.setHeader('Cache-Control', 'no-cache');
    return reply(res, 200, html, 'text/html; charset=utf-8');
  } catch (error) {
    if (error instanceof HttpError) return reply(res, error.status, { error: error.message });
    console.error(error);
    return reply(res, 500, { error: 'Có lỗi xảy ra, hãy thử lại.' });
  }
}).listen(Number(process.env.PORT ?? 5240), process.env.HOST ?? '127.0.0.1', () => {
  console.log(`Flint Kho on http://${process.env.HOST ?? '127.0.0.1'}:${process.env.PORT ?? 5240}`);
});
