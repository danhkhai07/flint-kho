import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { DatabaseSync } from 'node:sqlite';
import { createEngine } from '../engine.js';

const seed = JSON.parse(readFileSync(new URL('../seed/demo.json', import.meta.url)));
const config = { labels: { itemShort: 'hàng' }, quantityDecimals: 2, numbering: { receipt: 'PN', issue: 'PX', item: 'HH', warehouse: 'K', supplier: 'NCC' }, paymentMethods: ['Tiền mặt'],
  issueReasons: [{ id: 'sale', label: 'Bán' }], allowNegativeStock: false };
// Two warehouses, two items, one supplier. `receive` and `issue` complete a document in the first warehouse.
function store(over = {}, options = {}) {
  const db = new DatabaseSync(':memory:'); const engine = createEngine({ db, config: { ...config, ...over }, seed, demoEnabled: false, ...options });
  const call = (method, url, body = {}) => { const u = new URL(url, 'http://x'); return engine.handle(method, u.pathname, u.searchParams, body).body; };
  const s = { db, engine, get: (u) => call('GET', u), post: (u, b) => call('POST', u, b), put: (u, b) => call('PUT', u, b), del: (u) => call('DELETE', u) };
  if (options.demoEnabled) return s;
  const [w1, w2] = ['Một', 'Hai'].map((name) => s.post('/api/warehouses', { name }).id); const [A, B] = ['A', 'B'].map((name) => s.post('/api/items', { name, unit: 'Cái', price: 100 }).id);
  const sup = s.post('/api/suppliers', { name: 'NCC' }).id;
  const doc = (type, lines, more = {}) => s.post('/api/documents', { type, warehouse_id: w1, supplier_id: sup, reason: 'sale', complete: true, lines, ...more });
  const receive = (qty, unit_cost, more) => doc('receipt', [{ item_id: A, qty, unit_cost }], more); const issue = (qty, more) => doc('issue', [{ item_id: A, qty }], more);
  const item = (id = A) => s.get('/api/items/' + id);
  return { ...s, w1, w2, A, B, sup, doc, receive, issue, item, cost: () => item().cost, qty: () => item().on_hand, cancel: (d) => s.post(`/api/documents/${d.id}/cancel`) };
}
const fails = (fn, re) => assert.throws(fn, (e) => (e.status === 400 && re.test(e.message)) || assert.fail(`unexpected: ${e.status} ${e.message}`));

test('receipt, issue, transfer, count and supplier return move stock and debt', () => {
  const s = store(); s.receive(10, 60, { paid: 100 }); s.issue(3);
  s.doc('transfer', [{ item_id: s.A, qty: 2 }], { to_warehouse_id: s.w2 }); assert.deepEqual(s.item().balances.map((b) => b.qty), [5, 2]);
  const c = s.doc('count', [{ item_id: s.A, actual_qty: 4 }]); assert.equal(c.total, -60); assert.equal(c.lines[0].book_qty, 5);
  s.doc('supplier_return', [{ item_id: s.A, qty: 1, unit_cost: 60 }]); assert.equal(s.qty(), 5); assert.equal(s.get('/api/suppliers')[0].payable, 600 - 100 - 60);
});
test('stock never goes below zero and a refused document leaves nothing behind', () => {
  const s = store(); s.receive(5, 10); fails(() => s.issue(6), /Không đủ tồn/); assert.equal(s.get('/api/documents?type=issue').length, 0); assert.equal(s.qty(), 5);
  const r = s.get('/api/documents')[0]; s.issue(1); fails(() => s.cancel(r), /Không đủ tồn/); assert.equal(s.get('/api/documents/' + r.id).status, 'completed');
  const free = store({ allowNegativeStock: true }); free.issue(2); assert.equal(free.qty(), -2);
});
test('average cost, and cancelling a mistyped receipt puts the old cost back', () => {
  const s = store(); s.receive(3, 10); s.receive(4, 11); assert.equal(s.cost(), 11);
  const wrong = s.receive(10, 6000); assert.ok(s.cost() > 3000); s.cancel(wrong); assert.equal(s.cost(), 11); assert.equal(s.qty(), 7); assert.equal(s.get('/api/overview').stock_value, 77);
  const first = s.receive(7, 111); s.receive(14, 61); assert.equal(s.cost(), 61); s.cancel(first); assert.equal(s.cost(), 44); // 7 at 11 and 14 at 61
});
test('goods that come back when an issue is cancelled keep the cost they left with', () => {
  const s = store(); s.receive(10, 60); const out = s.issue(10); s.receive(10, 100); assert.equal(s.cost(), 100); s.cancel(out); assert.equal(s.qty(), 20); assert.equal(s.cost(), 80);
});
test('a discount on the receipt lowers the cost of the goods', () => {
  const s = store(); const r = s.receive(10, 100, { discount: 100 }); assert.equal(s.cost(), 90); assert.equal(s.get('/api/overview').stock_value, 900); assert.equal(s.get('/api/suppliers')[0].payable, 900);
  assert.equal(r.lines[0].unit_cost, 100); assert.equal('cost_before' in r.lines[0], false); s.cancel(r); assert.equal(s.cost(), 0); assert.equal(s.get('/api/suppliers')[0].payable, 0);
});
test('a blank count is refused instead of emptying the shelf', () => {
  const s = store(); s.receive(10, 5); for (const v of ['', null, undefined, ' ']) fails(() => s.doc('count', [{ item_id: s.A, actual_qty: v }]), /số lượng/); assert.equal(s.qty(), 10);
  s.doc('count', [{ item_id: s.A, actual_qty: 0 }]); assert.equal(s.qty(), 0);
});
test('numbers and codes: never reused, prefixes with digits, codes typed in lower case', () => {
  const s = store({ numbering: { ...config.numbering, issue: 'PX26' } }); s.receive(9, 1);
  const a = s.issue(1, { complete: false }); assert.equal(a.number, 'PX26000001'); s.del('/api/documents/' + a.id); assert.equal(s.issue(1).number, 'PX26000002'); assert.equal(s.issue(1).number, 'PX26000003');
  s.post('/api/items', { name: 'C', unit: 'Cái', code: 'hh0003' }); const d = s.post('/api/items', { name: 'D', unit: 'Cái' }).id; assert.equal(s.item(d).code, 'HH0004');
  fails(() => s.post('/api/items', { name: 'E', unit: 'Cái', code: 'HH0003' }), /đã tồn tại/); fails(() => s.post('/api/warehouses', { name: 'x', code: 'k0001' }), /đã tồn tại/); fails(() => s.put('/api/warehouses/' + s.w2, { name: 'x', code: 'K0001' }), /đã tồn tại/);
});
test('search ignores accents and capitals', () => {
  const s = store(); const id = s.post('/api/items', { name: 'Ổ cắm Điện', unit: 'Cái' }).id;
  for (const q of ['ổ cắm', 'o cam', 'ĐIỆN', 'dien']) { assert.deepEqual(s.get('/api/stock?q=' + encodeURIComponent(q)).map((i) => i.id), [id], q); assert.deepEqual(s.get('/api/items?q=' + encodeURIComponent(q)).map((i) => i.id), [id], q); }
  assert.equal(s.get('/api/stock?q=%25').length, 0); s.receive(1, 1, { note: 'Giao Đợt Hai' }); assert.equal(s.get('/api/documents?q=' + encodeURIComponent('đợt hai')).length, 1); assert.equal(s.get('/api/documents?q=ncc').length, 1);
});
test('closed warehouses and items', () => {
  const s = store(); s.receive(2, 5); fails(() => s.put('/api/warehouses/' + s.w1, { name: 'Một', active: false }), /còn tồn/); fails(() => s.put('/api/items/' + s.A, { ...s.item(), active: false }), /còn tồn/);
  const draft = s.receive(1, 1, { warehouse_id: s.w2, complete: false }); s.put('/api/warehouses/' + s.w2, { name: 'Hai', active: false }); fails(() => s.post(`/api/documents/${draft.id}/complete`), /ngừng/);
  s.issue(2); s.put('/api/items/' + s.A, { ...s.item(), active: false }); assert.equal(s.get('/api/stock').length, 1); s.put('/api/items/' + s.A, { ...s.item(), note: 'vẫn sửa được' });
});
test('a supplier payment typed by mistake can be cancelled, one that belongs to a receipt cannot', () => {
  const s = store(); s.receive(1, 1000, { paid: 300 }); s.post(`/api/suppliers/${s.sup}/payments`, { amount: 500, method: 'Tiền mặt' });
  const of = () => s.get('/api/suppliers/' + s.sup); assert.equal(of().payable, 200); const [own, linked] = [of().payments.find((p) => !p.document_id), of().payments.find((p) => p.document_id)];
  s.post(`/api/suppliers/${s.sup}/payments/${own.id}/cancel`); assert.equal(of().payable, 700); assert.equal(of().payments.length, 1);
  fails(() => s.post(`/api/suppliers/${s.sup}/payments/${own.id}/cancel`), /đã hủy/); fails(() => s.post(`/api/suppliers/${s.sup}/payments/${linked.id}/cancel`), /phiếu nhập/);
});
test('the 30 day chart follows the shop calendar, not UTC', () => {
  const s = store(); const day = new Date(Date.now() + 7 * 36e5 - 2 * 864e5).toISOString().slice(0, 10); s.receive(1, 100, { occurred_at: day + 'T01:00:00+07:00' });
  assert.deepEqual(s.get('/api/overview').flows.map((f) => [f.day, f.in_value]), [[day, 100]]);
});
test('bad input is refused with a message', () => {
  const s = store(); const line = { item_id: s.A, qty: 1, unit_cost: 1 };
  for (const [lines, re] of [[[], /ít nhất/], [[null], /không tồn tại/], [[line, line], /bị lặp/], [[{ ...line, qty: -1 }], /số lượng/], [[{ ...line, qty: 0.001 }], /số lượng/], [[{ ...line, unit_cost: 'x' }], /đơn giá/]]) fails(() => s.doc('receipt', lines), re);
  assert.throws(() => s.get('/api/items/none'), { status: 404 }); assert.throws(() => s.put('/api/suppliers/none', { name: 'x' }), { status: 404 });
});
test('text that would run as a formula in Excel is defused, quotes and line breaks survive', () => {
  const s = store(); s.post('/api/items', { name: '=1+1', unit: 'a\rb', code: 'x"y' }); const csv = s.get('/api/stock.csv'); assert.match(csv, /'=1\+1/); assert.match(csv, /"a\rb"/); assert.match(csv, /"x""y"/);
});
test('demo data adds up', () => {
  const s = store({ issueReasons: ['sale', 'internal', 'production', 'damage', 'other'].map((id) => ({ id, label: id })) }, { demoEnabled: true }); assert.ok(s.get('/api/stock').length); s.post('/api/demo/reset'); check(s);
});

// Every balance is the sum of its ledger, and the ledger's running balance is right at every step.
function check(s) {
  for (const b of s.engine.all('SELECT * FROM balances')) { let run = 0; for (const l of s.engine.all('SELECT * FROM ledger WHERE item_id=? AND warehouse_id=? ORDER BY id', b.item_id, b.warehouse_id)) { run = Math.round((run + l.delta) * 100) / 100; assert.equal(l.balance_after, run); } assert.equal(b.qty, run); assert.ok(b.qty >= 0); }
  for (const i of s.engine.all('SELECT cost FROM items')) assert.ok(Number.isInteger(i.cost) && i.cost >= 0, 'cost ' + i.cost);
}
test('two thousand random documents keep stock, ledger, cost and debt in step', () => {
  let n = 7; const rnd = (k) => { n = (n * 48271) % 2147483647; return n % k; }; const s = store(); const made = []; let refused = 0;
  for (let i = 0; i < 2000; i++) {
    try {
      if (rnd(4) === 0 && made.length) { s.cancel({ id: made[rnd(made.length)] }); continue; }
      const type = ['receipt', 'receipt', 'issue', 'transfer', 'count', 'supplier_return'][rnd(6)]; const [a, b] = rnd(2) ? [s.w1, s.w2] : [s.w2, s.w1];
      const lines = [s.A, s.B].slice(0, 1 + rnd(2)).map((item_id) => ({ item_id, qty: (1 + rnd(900)) / 100, actual_qty: rnd(2000) / 100, unit_cost: 50 + rnd(100) }));
      made.push(s.doc(type, lines, { warehouse_id: a, to_warehouse_id: b, discount: rnd(3) ? 0 : rnd(50), paid: rnd(100) }).id);
    } catch (e) { if (e.status !== 400) throw e; refused += 1; }
    if (i % 100 === 0) check(s);
  }
  check(s); assert.ok(made.length > 500 && refused > 50);
  for (const id of made.reverse()) try { s.cancel({ id }); } catch (e) { if (e.status !== 400) throw e; }
  check(s);
});
