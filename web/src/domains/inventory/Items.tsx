import { useEffect, useMemo, useState, type FormEvent } from 'react';
import type { PageProps } from '../../shared/ui';
import { download, message, useApi } from '../../shared/api';
import { FilterBar } from '../../shared/filters';
import { fmtDateTime, fmtMoney, fmtQty, normalize, qtyStep } from '../../shared/format';
import { Icon } from '../../shared/icons';
import { Link, useParam } from '../../shared/router';
import { can } from '../../shared/session';
import type { App, ItemDetail as ItemDetailView, ItemView } from '../../shared/types.gen';
import { Badge, Empty, Field, Modal, MoneyInput, Open, PageHead } from '../../shared/ui';
import { categories as categoriesQuery, item as itemQuery, items as itemsQuery, saveItem, stock, stockCsv, warehouses as warehousesQuery } from './api';
import { DOC_TYPES, reasonLabels } from './labels';

export function ItemDetail({ id, config, onClose, onEdit }: { id: string; config: App; onClose: () => void; onEdit?: (item: ItemDetailView) => void }) {
  const { data, error } = useApi(itemQuery(id));
  const reasons = reasonLabels(config);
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
      {data.ledger.length ? <div className="table-wrap"><table className="table compact fold detail">
        <thead><tr><th>Thời gian</th><th>Chứng từ</th><th>Kho</th><th className="num">Phát sinh</th><th className="num">Tồn sau</th><th className="num">Giá vốn</th></tr></thead>
        <tbody>{data.ledger.map((l) => <tr key={l.id}>
          <td className="at-low">{fmtDateTime(l.occurred_at)}</td>
          <td className="at-main">{l.number && l.type ? <Link to={DOC_TYPES[l.type].path + '?open=' + l.document_id}>{l.number}</Link> : '—'}{' '}
            <span className="muted">{l.reversal ? 'Hủy phiếu' : l.type === 'issue' ? reasons[l.reason ?? ''] : l.type && DOC_TYPES[l.type].short}</span></td>
          <td className="at-sub">{l.warehouse_name}</td>
          <td className={'num at-end ' + (l.delta > 0 ? 'text-green' : 'text-danger')}>{l.delta > 0 ? '+' : ''}{fmtQty(l.delta)}</td>
          <td className="num at-side"><span className="phone muted">Còn </span>{fmtQty(l.balance_after)}</td><td className="num muted desk">{fmtMoney(l.unit_cost)}</td>
        </tr>)}</tbody></table></div> : <Empty>Chưa có phát sinh.</Empty>}
    </>}
  </Modal>;
}

interface ItemFields {
  code: string; name: string; unit: string; category: string; barcode: string; cost: number; price: number; min_stock: number | string; note: string; fields: Record<string, string>; active: boolean;
}

export function ItemForm({ item, config, onClose, onSaved }: { item: ItemView | null; config: App; onClose: () => void; onSaved: () => void }) {
  const { data: categories } = useApi(categoriesQuery);
  const [form, setForm] = useState<ItemFields>(() => item ? { ...item, category: item.category ?? '' }
    : { code: '', name: '', unit: config.units[0] ?? '', category: '', barcode: '', cost: 0, price: 0, min_stock: 0, note: '', fields: {}, active: true });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof ItemFields>(k: K, v: ItemFields[K]) => setForm((f) => ({ ...f, [k]: v }));
  async function save(e: FormEvent) {
    e.preventDefault(); setBusy(true); setError('');
    try { await saveItem(item?.id, form); onSaved(); }
    catch (err) { setError(message(err)); } finally { setBusy(false); }
  }
  return <Modal title={item ? 'Sửa ' + config.labels.itemShort : 'Thêm ' + config.labels.item.toLowerCase()} onClose={onClose}
    footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="item-form" disabled={busy}>Lưu</button></>}>
    <form id="item-form" className="form-grid" onSubmit={save}>
      <Field label="Mã" hint={item ? '' : 'Bỏ trống để tự sinh'}><input value={form.code} onChange={(e) => set('code', e.target.value)} maxLength={40} /></Field>
      <Field label="Tên"><input value={form.name} onChange={(e) => set('name', e.target.value)} required maxLength={200} autoFocus /></Field>
      <Field label="Nhóm"><input list="category-list" value={form.category} onChange={(e) => set('category', e.target.value)} maxLength={80} />
        <datalist id="category-list">{categories?.map((c) => <option key={c} value={c} />)}</datalist></Field>
      <Field label="Đơn vị tính"><input list="unit-list" value={form.unit} onChange={(e) => set('unit', e.target.value)} required maxLength={30} />
        <datalist id="unit-list">{config.units.map((u) => <option key={u} value={u} />)}</datalist></Field>
      {!item && <Field label="Giá vốn ban đầu" hint="Tự cập nhật bình quân khi nhập hàng"><MoneyInput value={form.cost} onChange={(v) => set('cost', v)} /></Field>}
      <Field label="Giá bán"><MoneyInput value={form.price} onChange={(v) => set('price', v)} /></Field>
      <Field label="Định mức tồn tối thiểu"><input type="number" min="0" step={qtyStep()} value={form.min_stock} onChange={(e) => set('min_stock', e.target.value)} /></Field>
      <Field label="Mã vạch"><input value={form.barcode} onChange={(e) => set('barcode', e.target.value)} maxLength={60} /></Field>
      {config.itemFields.map((f) => <Field key={f.id} label={f.label}>
        <input value={form.fields?.[f.id] ?? ''} maxLength={200} onChange={(e) => setForm((cur) => ({ ...cur, fields: { ...cur.fields, [f.id]: e.target.value } }))} /></Field>)}
      <Field label="Ghi chú" wide><textarea rows={2} value={form.note} onChange={(e) => set('note', e.target.value)} maxLength={1000} /></Field>
      {item && <label className="check wide"><input type="checkbox" checked={form.active} onChange={(e) => set('active', e.target.checked)} /> Đang kinh doanh</label>}
      {error && <p className="form-error wide" role="alert">{error}</p>}
    </form>
  </Modal>;
}

export default function Items({ config, toast }: PageProps) {
  const { data, error, reload } = useApi(itemsQuery);
  const { data: categories } = useApi(categoriesQuery);
  const [q, setQ] = useState('');
  const [f, setF] = useState({ category: '', unit: '', active: '', stock: '' });
  const [editing, setEditing] = useState<ItemView | 'new' | null>(null);
  const [viewing, setViewing] = useState<string | null>(null);
  const units = useMemo(() => [...new Set((data ?? []).map((i) => i.unit))].sort(), [data]);
  const rows = (data ?? []).filter((i) => (!f.category || i.category === f.category) && (!f.unit || i.unit === f.unit)
    && (!f.active || String(i.active) === f.active)
    && (!f.stock || (f.stock === 'in' ? i.on_hand > 0 : f.stock === 'out' ? i.on_hand <= 0 : i.on_hand > 0 && i.on_hand <= i.min_stock))
    && normalize(i.code + ' ' + i.name + ' ' + i.barcode).includes(normalize(q)));
  return <>
    <PageHead title={config.labels.item} sub={data ? (rows.length === data.length ? `${data.length} mã` : `${rows.length} / ${data.length} mã`) : ''}>
      {can('prices') && <button className="button primary" onClick={() => setEditing('new')}><Icon name="plus" size={16} />Thêm {config.labels.itemShort}</button>}
    </PageHead>
    <FilterBar q={q} onQ={setQ} placeholder="Tìm theo mã, tên, mã vạch" values={f} onChange={setF} fields={[
      { key: 'category', label: 'Nhóm', type: 'select', options: (categories ?? []).map((c) => [c, c]) },
      { key: 'stock', label: 'Tồn kho', type: 'segmented', options: [['in', 'Còn hàng'], ['low', 'Dưới định mức'], ['out', 'Hết hàng']] },
      { key: 'active', label: 'Trạng thái', type: 'segmented', options: [['true', 'Đang kinh doanh'], ['false', 'Ngừng kinh doanh']] },
      { key: 'unit', label: 'Đơn vị tính', type: 'select', options: units.map((u) => [u, u]) },
    ]} />
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table fold">
      <thead><tr><th>Mã</th><th>Tên</th><th>Nhóm</th><th>ĐVT</th><th className="num">Giá vốn</th><th className="num">Giá bán</th><th className="num">Tồn</th><th /></tr></thead>
      <tbody>{rows.map((i) => <tr key={i.id} className="clickable" onClick={() => setViewing(i.id)}>
        <td className="at-low"><Open>{i.code}</Open></td><td className="at-main">{i.name} {!i.active && <Badge>Ngừng</Badge>}</td><td className="desk">{i.category}</td><td className="desk">{i.unit}</td>
        <td className="num desk">{fmtMoney(i.cost)}</td><td className="num at-end">{fmtMoney(i.price)}</td>
        <td className={'num at-side ' + (i.on_hand <= 0 ? 'text-danger' : i.on_hand <= i.min_stock ? 'text-warn' : '')}><span className="phone muted">Tồn </span>{fmtQty(i.on_hand)}<span className="phone"> {i.unit}</span></td>
        <td className="num desk">{can('prices') && <button className="button compact" onClick={(e) => { e.stopPropagation(); setEditing(i); }}>Sửa</button>}</td>
      </tr>)}</tbody></table>
      {!data && !error && <Empty>Đang tải…</Empty>}{data && !rows.length && <Empty>Không có {config.labels.itemShort} phù hợp.</Empty>}
    </div>
    {viewing && <ItemDetail id={viewing} config={config} onClose={() => setViewing(null)} onEdit={can('prices') ? (it) => { setViewing(null); setEditing(it); } : undefined} />}
    {editing && <ItemForm item={editing === 'new' ? null : editing} config={config} onClose={() => setEditing(null)}
      onSaved={() => { setEditing(null); reload(); toast('Đã lưu ' + config.labels.itemShort + '.'); }} />}
  </>;
}

export function Stock({ config, toast }: PageProps) {
  const initial = useParam('filter') ?? '';
  const { data: warehouses } = useApi(warehousesQuery);
  const { data: categories } = useApi(categoriesQuery);
  const [q, setQ] = useState('');
  const [f, setF] = useState({ warehouse: '', category: '', filter: initial });
  useEffect(() => setF((cur) => ({ ...cur, filter: initial })), [initial]);
  const wh = f.warehouse;
  const { data, error } = useApi(stock(f));
  const [viewing, setViewing] = useState<string | null>(null);
  const rows = (data ?? []).filter((i) => normalize(i.code + ' ' + i.name).includes(normalize(q)));
  const active = (warehouses ?? []).filter((w) => w.active);
  const total = rows.reduce((s, r) => s + r.value, 0);
  return <>
    <PageHead title="Tồn kho" sub={`${rows.length} mã · giá trị ${fmtMoney(total)} ${config.currency.symbol}`}>
      <button className="button" onClick={() => void download(stockCsv(f), 'ton-kho.csv').catch((e: unknown) => toast(message(e), 'error'))}>Xuất Excel (CSV)</button>
      <Link className="button primary" to="/kiem-kho/moi">Kiểm kho</Link>
    </PageHead>
    <FilterBar q={q} onQ={setQ} placeholder="Tìm theo mã, tên" values={f} onChange={setF} fields={[
      { key: 'warehouse', label: config.labels.warehouse, type: 'select', all: 'Tất cả ' + config.labels.warehouse.toLowerCase(), options: active.map((w) => [w.id, w.name]) },
      { key: 'filter', label: 'Trạng thái tồn', type: 'segmented', options: [['in', 'Còn hàng'], ['low', 'Sắp hết'], ['out', 'Hết hàng']] },
      { key: 'category', label: 'Nhóm', type: 'select', options: (categories ?? []).map((c) => [c, c]) },
    ]} />
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table fold">
      <thead><tr><th>Mã</th><th>Tên</th><th>ĐVT</th>{!wh && active.length > 1 && active.map((w) => <th key={w.id} className="num">{w.name}</th>)}
        <th className="num">{wh ? 'Tồn' : 'Tổng tồn'}</th><th className="num">Định mức</th><th className="num">Giá vốn</th><th className="num">Giá trị tồn</th></tr></thead>
      <tbody>{rows.map((r) => <tr key={r.id} className="clickable" onClick={() => setViewing(r.id)}>
        <td className="at-low"><Open>{r.code}</Open></td><td className="at-main">{r.name}{r.qty <= 0 ? <Badge tone="red">Hết</Badge> : r.low && <Badge tone="amber">Sắp hết</Badge>}</td><td className="desk">{r.unit}</td>
        {!wh && active.length > 1 && active.map((w) => <td key={w.id} className="num muted desk">{fmtQty(r.per_warehouse[w.id] ?? 0)}</td>)}
        <td className="num at-end"><b>{fmtQty(r.qty)}</b><span className="phone"> {r.unit}</span></td><td className="num muted desk">{fmtQty(r.min_stock)}</td>
        <td className="num desk">{fmtMoney(r.cost)}</td><td className="num at-side">{fmtMoney(r.value)}</td>
      </tr>)}</tbody>
      {rows.length > 0 && <tfoot><tr><td colSpan={3 + (!wh && active.length > 1 ? active.length : 0)}>Tổng</td>
        <td className="num">{fmtQty(rows.reduce((s, r) => s + r.qty, 0))}</td><td /><td /><td className="num">{fmtMoney(total)}</td></tr></tfoot>}
    </table>{!data && !error && <Empty>Đang tải…</Empty>}{data && !rows.length && <Empty>Không có mã nào phù hợp.</Empty>}</div>
    {viewing && <ItemDetail id={viewing} config={config} onClose={() => setViewing(null)} />}
  </>;
}
