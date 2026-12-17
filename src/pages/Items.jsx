import React, { useEffect, useMemo, useState } from 'react';
import { api, useApi, fmtMoney, fmtQty, fmtDateTime, normalize, DOC_TYPES, qtyStep, useLocation, downloadCsv } from '../lib.js';
import { PageHead, Modal, Field, Search, Badge, Empty, MoneyInput, Link } from '../ui.jsx';

export function ItemDetail({ id, config, onClose, onEdit }) {
  const { data, error } = useApi('/api/items/' + id);
  const reasons = Object.fromEntries(config.issueReasons.map((r) => [r.id, r.label]));
  return <Modal title={data ? `${data.code} · ${data.name}` : 'Đang tải…'} onClose={onClose} wide
    footer={onEdit && data && <button className="button" onClick={() => onEdit(data)}>Sửa thông tin</button>}>
    {error && <p className="form-error">{error}</p>}
    {data && <>
      <dl className="facts">
        <div><dt>Nhóm</dt><dd>{data.category ?? '—'}</dd></div>
        <div><dt>Đơn vị</dt><dd>{data.unit}</dd></div>
        <div><dt>Giá vốn</dt><dd>{fmtMoney(data.cost)}</dd></div>
        <div><dt>Giá bán</dt><dd>{fmtMoney(data.price)}</dd></div>
        <div><dt>Định mức tồn</dt><dd>{fmtQty(data.min_stock)}</dd></div>
        {config.itemFields.map((f) => <div key={f.id}><dt>{f.label}</dt><dd>{data.fields[f.id] || '—'}</dd></div>)}
      </dl>
      <h3>Tồn theo {config.labels.warehouse.toLowerCase()}</h3>
      <div className="chips">{data.balances.map((b) => <span key={b.warehouse_id} className="chip">{b.name}: <b>{fmtQty(b.qty)}</b> {data.unit}</span>)}
        <span className="chip strong">Tổng: <b>{fmtQty(data.on_hand)}</b> {data.unit}</span></div>
      <h3>Thẻ kho</h3>
      {data.ledger.length ? <div className="table-wrap"><table className="table compact">
        <thead><tr><th>Thời gian</th><th>Chứng từ</th><th>Kho</th><th className="num">Phát sinh</th><th className="num">Tồn sau</th><th className="num">Giá vốn</th></tr></thead>
        <tbody>{data.ledger.map((l) => <tr key={l.id}>
          <td>{fmtDateTime(l.occurred_at)}</td>
          <td>{l.number ? <Link to={DOC_TYPES[l.type].path + '?open=' + l.document_id}>{l.number}</Link> : '—'}{' '}
            <span className="muted">{l.reversal ? 'Hủy phiếu' : l.type === 'issue' ? reasons[l.reason] : DOC_TYPES[l.type]?.short}</span></td>
          <td>{l.warehouse_name}</td>
          <td className={'num ' + (l.delta > 0 ? 'text-green' : 'text-danger')}>{l.delta > 0 ? '+' : ''}{fmtQty(l.delta)}</td>
          <td className="num">{fmtQty(l.balance_after)}</td><td className="num muted">{fmtMoney(l.unit_cost)}</td>
        </tr>)}</tbody></table></div> : <Empty>Chưa có phát sinh.</Empty>}
    </>}
  </Modal>;
}

export function ItemForm({ item, config, onClose, onSaved }) {
  const { data: categories } = useApi('/api/categories');
  const [form, setForm] = useState(() => item ? { ...item, category: item.category ?? '' }
    : { code: '', name: '', unit: config.units[0], category: '', barcode: '', cost: 0, price: 0, min_stock: 0, note: '', fields: {}, active: true });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const set = (k) => (e) => setForm((f) => ({ ...f, [k]: e?.target ? (e.target.type === 'checkbox' ? e.target.checked : e.target.value) : e }));
  async function save(e) {
    e.preventDefault(); setBusy(true); setError('');
    try { await api('/api/items' + (item ? '/' + item.id : ''), item ? 'PUT' : 'POST', form); onSaved(); }
    catch (err) { setError(err.message); } finally { setBusy(false); }
  }
  return <Modal title={item ? 'Sửa ' + config.labels.itemShort : 'Thêm ' + config.labels.item.toLowerCase()} onClose={onClose}
    footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="item-form" disabled={busy}>Lưu</button></>}>
    <form id="item-form" className="form-grid" onSubmit={save}>
      <Field label="Mã" hint={item ? '' : 'Bỏ trống để tự sinh'}><input value={form.code} onChange={set('code')} maxLength={40} /></Field>
      <Field label="Tên"><input value={form.name} onChange={set('name')} required maxLength={200} autoFocus /></Field>
      <Field label="Nhóm"><input list="category-list" value={form.category} onChange={set('category')} maxLength={80} />
        <datalist id="category-list">{categories?.map((c) => <option key={c} value={c} />)}</datalist></Field>
      <Field label="Đơn vị tính"><input list="unit-list" value={form.unit} onChange={set('unit')} required maxLength={30} />
        <datalist id="unit-list">{config.units.map((u) => <option key={u} value={u} />)}</datalist></Field>
      {!item && <Field label="Giá vốn ban đầu" hint="Tự cập nhật bình quân khi nhập hàng"><MoneyInput value={form.cost} onChange={set('cost')} /></Field>}
      <Field label="Giá bán"><MoneyInput value={form.price} onChange={set('price')} /></Field>
      <Field label="Định mức tồn tối thiểu"><input type="number" min="0" step={qtyStep()} value={form.min_stock} onChange={set('min_stock')} /></Field>
      <Field label="Mã vạch"><input value={form.barcode} onChange={set('barcode')} maxLength={60} /></Field>
      {config.itemFields.map((f) => <Field key={f.id} label={f.label}>
        <input value={form.fields?.[f.id] ?? ''} maxLength={200} onChange={(e) => setForm((cur) => ({ ...cur, fields: { ...cur.fields, [f.id]: e.target.value } }))} /></Field>)}
      <Field label="Ghi chú" wide><textarea rows={2} value={form.note} onChange={set('note')} maxLength={1000} /></Field>
      {item && <label className="check wide"><input type="checkbox" checked={form.active} onChange={set('active')} /> Đang kinh doanh</label>}
      {error && <p className="form-error wide" role="alert">{error}</p>}
    </form>
  </Modal>;
}

export default function Items({ config, toast }) {
  const { data, error, reload } = useApi('/api/items');
  const [q, setQ] = useState('');
  const [category, setCategory] = useState('');
  const [editing, setEditing] = useState(null);
  const [viewing, setViewing] = useState(null);
  const categories = useMemo(() => [...new Set((data ?? []).map((i) => i.category).filter(Boolean))].sort(), [data]);
  const rows = (data ?? []).filter((i) => (!category || i.category === category) && normalize(i.code + ' ' + i.name + ' ' + i.barcode).includes(normalize(q)));
  return <>
    <PageHead title={config.labels.item} sub={`${data?.length ?? 0} mã`}>
      <button className="button primary" onClick={() => setEditing('new')}>+ Thêm {config.labels.itemShort}</button>
    </PageHead>
    <div className="toolbar">
      <Search value={q} onChange={setQ} placeholder="Tìm theo mã, tên, mã vạch" />
      <select value={category} onChange={(e) => setCategory(e.target.value)} aria-label="Lọc theo nhóm">
        <option value="">Tất cả nhóm</option>{categories.map((c) => <option key={c}>{c}</option>)}</select>
    </div>
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table">
      <thead><tr><th>Mã</th><th>Tên</th><th>Nhóm</th><th>ĐVT</th><th className="num">Giá vốn</th><th className="num">Giá bán</th><th className="num">Tồn</th><th /></tr></thead>
      <tbody>{rows.map((i) => <tr key={i.id} className="clickable" onClick={() => setViewing(i.id)}>
        <td><b>{i.code}</b></td><td>{i.name} {!i.active && <Badge>Ngừng</Badge>}</td><td>{i.category}</td><td>{i.unit}</td>
        <td className="num">{fmtMoney(i.cost)}</td><td className="num">{fmtMoney(i.price)}</td>
        <td className={'num ' + (i.on_hand <= 0 ? 'text-danger' : i.on_hand <= i.min_stock ? 'text-warn' : '')}>{fmtQty(i.on_hand)}</td>
        <td className="num"><button className="button compact" onClick={(e) => { e.stopPropagation(); setEditing(i); }}>Sửa</button></td>
      </tr>)}</tbody></table>
      {data && !rows.length && <Empty>Không có {config.labels.itemShort} phù hợp.</Empty>}
    </div>
    {viewing && <ItemDetail id={viewing} config={config} onClose={() => setViewing(null)} onEdit={(it) => { setViewing(null); setEditing(it); }} />}
    {editing && <ItemForm item={editing === 'new' ? null : editing} config={config} onClose={() => setEditing(null)}
      onSaved={() => { setEditing(null); reload(); toast('Đã lưu ' + config.labels.itemShort + '.'); }} />}
  </>;
}

export function Stock({ config }) {
  const loc = useLocation();
  const initial = new URLSearchParams(loc.split('?')[1]).get('filter') ?? '';
  const { data: warehouses } = useApi('/api/warehouses');
  const [wh, setWh] = useState('');
  const [filter, setFilter] = useState(initial);
  const [q, setQ] = useState('');
  const [category, setCategory] = useState('');
  useEffect(() => setFilter(initial), [initial]);
  const params = new URLSearchParams({ ...(wh && { warehouse: wh }), ...(filter && { filter }) }).toString();
  const { data, error } = useApi('/api/stock?' + params);
  const [viewing, setViewing] = useState(null);
  const categories = useMemo(() => [...new Set((data ?? []).map((i) => i.category).filter(Boolean))].sort(), [data]);
  const rows = (data ?? []).filter((i) => (!category || i.category === category) && normalize(i.code + ' ' + i.name).includes(normalize(q)));
  const active = (warehouses ?? []).filter((w) => w.active);
  const total = rows.reduce((s, r) => s + r.value, 0);
  return <>
    <PageHead title="Tồn kho" sub={`${rows.length} mã · giá trị ${fmtMoney(total)} ${config.currency.symbol}`}>
      <button className="button" onClick={() => downloadCsv('/api/stock.csv?' + params, 'ton-kho.csv')}>Xuất Excel (CSV)</button>
      <Link className="button primary" to="/kiem-kho/moi">Kiểm kho</Link>
    </PageHead>
    <div className="toolbar">
      <Search value={q} onChange={setQ} placeholder="Tìm theo mã, tên" />
      <select value={wh} onChange={(e) => setWh(e.target.value)} aria-label="Kho"><option value="">Tất cả {config.labels.warehouse.toLowerCase()}</option>
        {active.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select>
      <select value={category} onChange={(e) => setCategory(e.target.value)} aria-label="Nhóm"><option value="">Tất cả nhóm</option>
        {categories.map((c) => <option key={c}>{c}</option>)}</select>
      <div className="segmented" role="group" aria-label="Trạng thái tồn">
        {[['', 'Tất cả'], ['in', 'Còn hàng'], ['low', 'Sắp hết'], ['out', 'Hết hàng']].map(([v, l]) =>
          <button key={v} aria-pressed={filter === v} onClick={() => setFilter(v)}>{l}</button>)}
      </div>
    </div>
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table">
      <thead><tr><th>Mã</th><th>Tên</th><th>ĐVT</th>{!wh && active.length > 1 && active.map((w) => <th key={w.id} className="num">{w.name}</th>)}
        <th className="num">{wh ? 'Tồn' : 'Tổng tồn'}</th><th className="num">Định mức</th><th className="num">Giá vốn</th><th className="num">Giá trị tồn</th></tr></thead>
      <tbody>{rows.map((r) => <tr key={r.id} className="clickable" onClick={() => setViewing(r.id)}>
        <td><b>{r.code}</b></td><td>{r.name}{r.qty <= 0 ? <Badge tone="red">Hết</Badge> : r.low && <Badge tone="amber">Sắp hết</Badge>}</td><td>{r.unit}</td>
        {!wh && active.length > 1 && active.map((w) => <td key={w.id} className="num muted">{fmtQty(r.per_warehouse[w.id] ?? 0)}</td>)}
        <td className="num"><b>{fmtQty(r.qty)}</b></td><td className="num muted">{fmtQty(r.min_stock)}</td>
        <td className="num">{fmtMoney(r.cost)}</td><td className="num">{fmtMoney(r.value)}</td>
      </tr>)}</tbody>
      {rows.length > 0 && <tfoot><tr><td colSpan={3 + (!wh && active.length > 1 ? active.length : 0)}>Tổng</td>
        <td className="num">{fmtQty(rows.reduce((s, r) => s + r.qty, 0))}</td><td /><td /><td className="num">{fmtMoney(total)}</td></tr></tfoot>}
    </table>{data && !rows.length && <Empty>Không có mã nào phù hợp.</Empty>}</div>
    {viewing && <ItemDetail id={viewing} config={config} onClose={() => setViewing(null)} />}
  </>;
}
