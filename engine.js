// Flint Kho engine: business logic shared by the Node server and the static/browser build. The same file lives in
// flint-kho (engine.js) and flint-ban-hang (kho/engine.js, where sales.js posts stock documents inside its own transaction): change both.
// `db` must offer exec(sql) and prepare(sql).get/all/run(...args) (node:sqlite, or the sql.js shim in src/localDb.js).
export class HttpError extends Error {
  constructor(status, message) { super(message); this.status = status; }
}
// a leading = + - @ in typed text would run as a formula when the file is opened in Excel
export const csvCell = (v) => { const s = typeof v === 'string' && /^[=+\-@\t]/.test(v) ? "'" + v : String(v ?? ''); return /[",\r\n]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s; };
const ok = (status, body) => ({ status, body });
const normalize = (v) => (v ?? '').toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replaceAll('đ', 'd');

export function createEngine({ db, config, seed, demoEnabled }) {
  const qtyScale = 10 ** (config.quantityDecimals ?? 0);
  const roundQty = (n) => Math.round(n * qtyScale) / qtyScale;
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
  CREATE INDEX IF NOT EXISTS document_lines_document ON document_lines(document_id);
  CREATE INDEX IF NOT EXISTS ledger_document ON ledger(document_id);
  CREATE TABLE IF NOT EXISTS counters (key TEXT PRIMARY KEY, value INTEGER NOT NULL);
  CREATE TABLE IF NOT EXISTS sessions (digest TEXT PRIMARY KEY, expires INTEGER NOT NULL);
`);

  // columns added after the first release: the average cost around a receipt, so that cancelling it can put the old one back
  for (const column of ['cost_before', 'cost_after']) if (!db.prepare('PRAGMA table_info(document_lines)').all().some((c) => c.name === column)) db.exec(`ALTER TABLE document_lines ADD COLUMN ${column} INTEGER`);

const DOC_TYPES = ['receipt', 'issue', 'transfer', 'count', 'supplier_return'];
const now = () => new Date().toISOString();

const bad = (message) => new HttpError(400, message);

const hooks = { commit: null }; // runs inside the outermost transaction, right before it is committed
let depth = 0; // nested calls join the outer transaction, so a whole request is all or nothing
function tx(fn) {
  if (depth) return fn();
  db.exec('BEGIN IMMEDIATE'); depth = 1;
  try { const out = fn(); hooks.commit?.(); db.exec('COMMIT'); return out; }
  catch (error) { db.exec('ROLLBACK'); throw error; }
  finally { depth = 0; }
}

const clean = (args) => args.map((a) => a === undefined ? null : typeof a === 'boolean' ? Number(a) : a);
  const one = (sql, ...args) => db.prepare(sql).get(...clean(args));
  const all = (sql, ...args) => db.prepare(sql).all(...clean(args));
  const run = (sql, ...args) => db.prepare(sql).run(...clean(args));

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
  const n = String(value ?? '').trim() === '' ? NaN : roundQty(Number(value)); // blank is not zero: a count left empty must not empty the shelf
  if (!Number.isFinite(n) || n < 0 || (!allowZero && n === 0) || n > 1e9) throw bad(`${label}: số lượng không hợp lệ.`);
  return n;
}
function nextCode(table, prefix, column = 'code') {
  return prefix + String(nextSerial(table, column, prefix)).padStart(table === 'documents' ? 6 : 4, '0');
}
// The highest number in use plus one, or one above the last number ever given out: a deleted draft's number is not reused.
function nextSerial(table, column, prefix) {
  const top = one(`SELECT max(CAST(substr(${column},?) AS INTEGER)) AS n FROM ${table} WHERE substr(${column},1,?)=? COLLATE NOCASE AND substr(${column},?) GLOB '[0-9]*' AND substr(${column},?) NOT GLOB '*[^0-9]*'`, prefix.length + 1, prefix.length, prefix, prefix.length + 1, prefix.length + 1)?.n ?? 0;
  const n = Math.max(top, one('SELECT value FROM counters WHERE key=?', `${table}:${prefix}`)?.value ?? 0) + 1;
  run('INSERT INTO counters VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value', `${table}:${prefix}`, n);
  return n;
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
  if (one('SELECT 1 FROM warehouses WHERE code=? AND id<>?', code, id ?? '')) throw bad(`Mã ${code} đã tồn tại.`);
  if (id) {
    if (!active && one('SELECT 1 FROM balances WHERE warehouse_id=? AND qty<>0', id)) throw bad('Kho còn tồn, chuyển hết hàng trước khi ngừng sử dụng.');
    if (!run('UPDATE warehouses SET code=?,name=?,address=?,active=? WHERE id=?', code, name, address, active, id).changes) throw new HttpError(404, 'Không tìm thấy kho.');
    return id;
  }
  const newId = crypto.randomUUID();
  run('INSERT INTO warehouses(id,code,name,address,active) VALUES (?,?,?,?,?)', newId, code, name, address, active);
  return newId;
}

function categoryId(name) {
  const clean = (name ?? '').trim();
  if (!clean) return null;
  const found = one('SELECT id FROM categories WHERE name=?', clean);
  if (found) return found.id;
  const id = crypto.randomUUID();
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
  if (id && data.active === false && one('SELECT 1 FROM items i JOIN balances b ON b.item_id=i.id WHERE i.id=? AND i.active=1 AND b.qty<>0', id)) throw bad(`${code} còn tồn kho, xuất hết trước khi ngừng sử dụng.`);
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
    const newId = crypto.randomUUID();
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
    const newId = crypto.randomUUID();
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

// The opposite: goods that came in at unitCost leave again as if they had never arrived. With nothing left the cost stays.
function unreceiveCost(itemId, qty, unitCost, fallback = null) {
  const { cost } = one('SELECT cost FROM items WHERE id=?', itemId); const left = roundQty(one('SELECT coalesce(sum(qty),0) AS q FROM balances WHERE item_id=?', itemId).q - qty);
  const back = left > 0 ? Math.round(((left + qty) * cost - qty * unitCost) / left) : -1;
  run('UPDATE items SET cost=? WHERE id=?', back >= 0 ? back : fallback ?? cost, itemId);
}

function getDocument(id) {
  const doc = one(`SELECT d.*, w.name AS warehouse_name, w2.name AS to_warehouse_name, s.name AS supplier_name, s.code AS supplier_code
    FROM documents d JOIN warehouses w ON w.id=d.warehouse_id LEFT JOIN warehouses w2 ON w2.id=d.to_warehouse_id
    LEFT JOIN suppliers s ON s.id=d.supplier_id WHERE d.id=?`, id);
  if (!doc) throw new HttpError(404, 'Không tìm thấy phiếu.');
  doc.lines = all(`SELECT l.*, i.code, i.name, i.unit, i.cost AS current_cost,
      coalesce((SELECT qty FROM balances b WHERE b.item_id=l.item_id AND b.warehouse_id=?),0) AS stock
    FROM document_lines l JOIN items i ON i.id=l.item_id WHERE l.document_id=? ORDER BY l.id`, doc.warehouse_id, id).map(({ cost_before, cost_after, ...line }) => line);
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
    const item = one('SELECT id, code, cost FROM items WHERE id=?', line?.item_id);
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
  const docId = id ?? crypto.randomUUID();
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
  const closed = one('SELECT name FROM warehouses WHERE id IN (?,?) AND active=0', doc.warehouse_id, doc.to_warehouse_id);
  if (closed) throw bad(`${closed.name} đã ngừng sử dụng, sửa phiếu để chọn kho khác.`);
  const at = doc.occurred_at; const paidShare = doc.subtotal > 0 ? doc.total / doc.subtotal : 1; // a discount on the whole receipt lowers the cost of every line
  for (const line of doc.lines) {
    if (doc.type === 'receipt') {
      receiveCost(line.item_id, line.qty, line.unit_cost * paidShare);
      run('UPDATE document_lines SET cost_before=?, cost_after=(SELECT cost FROM items WHERE id=?) WHERE id=?', line.current_cost, line.item_id, line.id);
      move(line.item_id, doc.warehouse_id, line.qty, id, Math.round(line.unit_cost * paidShare), at);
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
      crypto.randomUUID(), doc.supplier_id, id, doc.paid, config.paymentMethods?.[0] ?? '', 'Thanh toán khi nhập ' + doc.number, at);
  }
  run("UPDATE documents SET status='completed', completed_at=? WHERE id=?", now(), id);
}

function cancelDocument(id) {
  const doc = getDocument(id);
  if (doc.status === 'cancelled') throw bad('Phiếu đã hủy.');
  if (doc.status === 'completed') {
    const at = now();
    for (const entry of all('SELECT * FROM ledger WHERE document_id=? AND reversal=0 ORDER BY id DESC', id)) {
      if (doc.type === 'receipt') { // nothing came in since: take the old cost back, otherwise take this receipt out of the average
        const line = one('SELECT cost_before, cost_after FROM document_lines WHERE document_id=? AND item_id=?', id, entry.item_id); const { cost } = one('SELECT cost FROM items WHERE id=?', entry.item_id);
        const later = one("SELECT 1 FROM ledger l LEFT JOIN documents d ON d.id=l.document_id WHERE l.item_id=? AND l.id>? AND l.delta>0 AND coalesce(d.type,'')<>'transfer'", entry.item_id, entry.id);
        if (line.cost_before !== null && cost === line.cost_after && !later) run('UPDATE items SET cost=? WHERE id=?', line.cost_before, entry.item_id); else unreceiveCost(entry.item_id, entry.delta, entry.unit_cost, line.cost_before);
      } else if (entry.delta < 0 && doc.type !== 'transfer') receiveCost(entry.item_id, -entry.delta, entry.unit_cost);
      move(entry.item_id, entry.warehouse_id, -entry.delta, id, entry.unit_cost, at, 1);
    }
    run('UPDATE payments SET cancelled=1 WHERE document_id=?', id);
  }
  run("UPDATE documents SET status='cancelled', cancelled_at=? WHERE id=?", now(), id);
}

const matches = (q, ...texts) => { const want = normalize(q); return texts.some((t) => normalize(t).includes(want)); };
function listDocuments(params) {
  const where = []; const args = [];
  if (DOC_TYPES.includes(params.get('type'))) { where.push('d.type=?'); args.push(params.get('type')); }
  if (['draft', 'completed', 'cancelled'].includes(params.get('status'))) { where.push('d.status=?'); args.push(params.get('status')); }
  if (params.get('warehouse')) { where.push('(d.warehouse_id=? OR d.to_warehouse_id=?)'); args.push(params.get('warehouse'), params.get('warehouse')); }
  if (params.get('supplier')) { where.push('d.supplier_id=?'); args.push(params.get('supplier')); }
    if (params.get('reason')) { where.push('d.reason=?'); args.push(params.get('reason')); }
    if (params.get('from')) { where.push('d.occurred_at>=?'); args.push(params.get('from')); }
    if (params.get('to')) { where.push('d.occurred_at<?'); args.push(params.get('to')); }
  const q = params.get('q')?.trim();
  if (q) { // SQLite ignores capitals for plain letters only, so names with accents are compared here
    const ids = all('SELECT d.id, d.number, d.note, d.ref, s.name, s.code FROM documents d LEFT JOIN suppliers s ON s.id=d.supplier_id').filter((d) => matches(q, d.number, d.note, d.ref, d.name, d.code)).map((d) => d.id);
    where.push('d.id IN (SELECT value FROM json_each(?))'); args.push(JSON.stringify(ids));
  }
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
  if (params.get('category')) { where.push('c.name=?'); args.push(params.get('category')); }
  let rows = all(`SELECT i.id,i.code,i.name,i.unit,i.cost,i.price,i.min_stock,i.barcode,c.name AS category, ${qtyExpr} AS qty
    FROM items i LEFT JOIN categories c ON c.id=i.category_id WHERE ${where.join(' AND ')} ORDER BY i.code`, ...args);
  const byWh = new Map(); for (const b of all('SELECT item_id, warehouse_id, qty FROM balances')) { if (!byWh.has(b.item_id)) byWh.set(b.item_id, {}); byWh.get(b.item_id)[b.warehouse_id] = b.qty; }
  if (q) rows = rows.filter((r) => matches(q, r.code, r.name, r.barcode));
  rows = rows.map(({ barcode, ...r }) => ({ ...r, value: Math.round(r.qty * r.cost), low: r.qty <= r.min_stock,
    per_warehouse: byWh.get(r.id) ?? {} }));
  const filter = params.get('filter');
  if (filter === 'low') rows = rows.filter((r) => r.low && r.qty > 0);
  if (filter === 'out') rows = rows.filter((r) => r.qty <= 0);
  if (filter === 'in') rows = rows.filter((r) => r.qty > 0);
  return rows;
}

function overview() {
  const totals = one(`SELECT coalesce(sum(b.qty*i.cost),0) AS value, coalesce(sum(b.qty),0) AS qty FROM balances b JOIN items i ON i.id=b.item_id`);
  const itemRows = stock(new URLSearchParams());
  const offset = config.utcOffsetMinutes ?? 420; // days start at midnight in the shop, not in UTC
  const since = new Date(Math.floor((Date.now() + offset * 6e4) / 864e5) * 864e5 - 29 * 864e5 - offset * 6e4).toISOString();
  const flows = all(`SELECT date(l.occurred_at, ?) AS day,
      sum(CASE WHEN delta>0 AND d.type='receipt' THEN delta*l.unit_cost ELSE 0 END) AS in_value,
      sum(CASE WHEN delta<0 AND d.type IN ('issue','supplier_return') THEN -delta*l.unit_cost ELSE 0 END) AS out_value
    FROM ledger l JOIN documents d ON d.id=l.document_id WHERE l.reversal=0 AND d.status='completed' AND l.occurred_at>=? GROUP BY day ORDER BY day`, `${offset} minutes`, since);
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
    tx(() => {
    run('DELETE FROM counters'); for (const t of ['payments', 'ledger', 'document_lines', 'documents', 'balances', 'items', 'categories', 'suppliers', 'warehouses']) run(`DELETE FROM ${t}`);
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
      run('INSERT INTO payments(id,supplier_id,amount,method,note,occurred_at) VALUES (?,?,?,?,?,?)', crypto.randomUUID(), sup[p.supplier], p.amount, p.method, p.note, day(p.daysAgo));
    }
  });
}
  let seeded = false;
  if (demoEnabled && seed && !one('SELECT 1 FROM warehouses LIMIT 1')) { seedDemo(); seeded = true; }

  // Routes everything except config/login/auth, which belong to the host.
  function handle(method, path, params, body) {
    let m;

  if (path === '/api/overview') return ok(200, overview());
  if (path === '/api/demo/reset' && method === 'POST') {
    if (!demoEnabled) throw new HttpError(404, 'Không tìm thấy.');
    seedDemo();
    return ok(200, { ok: true });
  }
  if (path === '/api/warehouses') {
    if (method === 'GET') return ok(200, listWarehouses());
    if (method === 'POST') return ok(201, { id: tx(() => saveWarehouse(body)) });
  }
  if ((m = /^\/api\/warehouses\/([\w-]+)$/.exec(path)) && method === 'PUT') return ok(200, { id: tx(() => saveWarehouse(body, m[1])) });
  if (path === '/api/categories' && method === 'GET') return ok(200, all('SELECT name FROM categories ORDER BY name').map((r) => r.name));

  if (path === '/api/items') {
    if (method === 'GET') {
      const q = params.get('q')?.trim();
      let rows = all(`${itemSelect} ORDER BY i.code`);
      if (q) rows = rows.filter((i) => matches(q, i.code, i.name, i.barcode)).slice(0, 50);
      return ok(200, rows.map(parseItem));
    }
    if (method === 'POST') return ok(201, { id: tx(() => saveItem(body)) });
  }
  if ((m = /^\/api\/items\/([\w-]+)$/.exec(path))) {
    if (method === 'GET') {
      const item = parseItem(one(`${itemSelect} WHERE i.id=?`, m[1]));
      if (!item) throw new HttpError(404, 'Không tìm thấy.');
      item.balances = all('SELECT w.id AS warehouse_id, w.name, coalesce(b.qty,0) AS qty FROM warehouses w LEFT JOIN balances b ON b.warehouse_id=w.id AND b.item_id=? ORDER BY w.code', m[1]);
      item.ledger = all(`SELECT l.*, d.number, d.type, d.reason, w.name AS warehouse_name FROM ledger l LEFT JOIN documents d ON d.id=l.document_id
        JOIN warehouses w ON w.id=l.warehouse_id WHERE l.item_id=? ORDER BY l.id DESC LIMIT 300`, m[1]);
      return ok(200, item);
    }
    if (method === 'PUT') return ok(200, { id: tx(() => saveItem(body, m[1])) });
  }

  if (path === '/api/stock' && method === 'GET') return ok(200, stock(params));
  if (path === '/api/stock.csv' && method === 'GET') {
    const whs = listWarehouses();
    const head = ['Mã', 'Tên', 'Nhóm', 'ĐVT', ...whs.map((w) => w.name), 'Tổng tồn', 'Giá vốn', 'Giá trị tồn', 'Định mức'];
    const lines = stock(params).map((r) => [r.code, r.name, r.category, r.unit, ...whs.map((w) => r.per_warehouse[w.id] ?? 0), r.qty, r.cost, r.value, r.min_stock].map(csvCell).join(','));
    return ({ status: 200, body: '﻿' + [head.map(csvCell).join(','), ...lines].join('\n'), type: 'text/csv; charset=utf-8' });
  }

  if (path === '/api/suppliers') {
    if (method === 'GET') return ok(200, supplierRows());
    if (method === 'POST') return ok(201, { id: tx(() => saveSupplier(body)) });
  }
  if ((m = /^\/api\/suppliers\/([\w-]+)$/.exec(path))) {
    if (method === 'GET') {
      const s = supplierRows('WHERE s.id=?', m[1])[0];
      if (!s) throw new HttpError(404, 'Không tìm thấy.');
      s.documents = listDocuments(new URLSearchParams({ supplier: m[1] }));
      s.payments = all('SELECT p.*, d.number FROM payments p LEFT JOIN documents d ON d.id=p.document_id WHERE p.supplier_id=? AND p.cancelled=0 ORDER BY p.occurred_at DESC', m[1]);
      return ok(200, s);
    }
    if (method === 'PUT') return ok(200, { id: tx(() => saveSupplier(body, m[1])) });
  }
  if ((m = /^\/api\/suppliers\/([\w-]+)\/payments$/.exec(path)) && method === 'POST') {
    const amount = money(body.amount, 'Số tiền');
    if (!amount) throw bad('Nhập số tiền.');
    if (!one('SELECT 1 FROM suppliers WHERE id=?', m[1])) throw new HttpError(404, 'Không tìm thấy.');
    tx(() => run('INSERT INTO payments(id,supplier_id,amount,method,note,occurred_at) VALUES (?,?,?,?,?,?)', crypto.randomUUID(), m[1], amount,
      str(body, 'method', { max: 60 }), str(body, 'note', { max: 300 }), now()));
    return ok(201, { ok: true });
  }

  if ((m = /^\/api\/suppliers\/([\w-]+)\/payments\/([\w-]+)\/cancel$/.exec(path)) && method === 'POST') {
    const payment = one('SELECT * FROM payments WHERE id=? AND supplier_id=?', m[2], m[1]);
    if (!payment) throw new HttpError(404, 'Không tìm thấy.');
    if (payment.cancelled) throw bad('Khoản trả này đã hủy.');
    if (payment.document_id) throw bad('Khoản này trả cùng phiếu nhập, hãy hủy phiếu nhập.');
    tx(() => run('UPDATE payments SET cancelled=1 WHERE id=?', payment.id));
    return ok(200, { ok: true });
  }

  if (path === '/api/documents') {
    if (method === 'GET') return ok(200, listDocuments(params));
    if (method === 'POST') {
      const id = tx(() => { const id = writeDocument(body); if (body.complete) completeDocument(id); return id; });
      return ok(201, getDocument(id));
    }
  }
  if ((m = /^\/api\/documents\/([\w-]+)(?:\/(complete|cancel))?$/.exec(path))) {
    const [, id, action] = m;
    if (!action && method === 'GET') return ok(200, getDocument(id));
    if (!action && method === 'PUT') { tx(() => { writeDocument(body, id); if (body.complete) completeDocument(id); }); return ok(200, getDocument(id)); }
    if (!action && method === 'DELETE') {
      const doc = one('SELECT status FROM documents WHERE id=?', id);
      if (doc?.status !== 'draft') throw bad('Chỉ xóa được phiếu tạm, phiếu đã hoàn thành thì hủy.');
      tx(() => run('DELETE FROM documents WHERE id=?', id));
      return ok(200, { ok: true });
    }
    if (action === 'complete' && method === 'POST') { tx(() => completeDocument(id)); return ok(200, getDocument(id)); }
    if (action === 'cancel' && method === 'POST') { tx(() => cancelDocument(id)); return ok(200, getDocument(id)); }
  }
  throw new HttpError(404, 'Không tìm thấy.');
  }
  return { handle, hooks, one, all, run, tx, inTx: () => depth > 0, nextSerial, saveItem, saveWarehouse, seedDemo, seeded, writeDocument, completeDocument, cancelDocument, listWarehouses, stock, move, receiveCost, unreceiveCost };
}
