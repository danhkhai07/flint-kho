import { useEffect, useState, type ComponentProps } from 'react';
import type { PageProps } from '../../shared/ui';
import { message, useApi } from '../../shared/api';
import { dateRange, FilterBar, type DateRange } from '../../shared/filters';
import { fmtDate, fmtDateTime, fmtMoney, fmtQty, qtyStep, toLocalInput } from '../../shared/format';
import { Icon } from '../../shared/icons';
import { Link, navigate, useParam } from '../../shared/router';
import type { DocumentRow, DocumentType, Status } from '../../shared/types.gen';
import { Badge, Empty, Field, Modal, MoneyInput, Open, PageHead } from '../../shared/ui';
import { suppliers as suppliersQuery } from '../purchasing/api';
import { cancelDocument, completeDocument, deleteDocument, documents, documentView, saveDocument, warehouses as warehousesQuery } from './api';
import { ItemPicker } from './ItemPicker';
import { DOC_TYPES, reasonLabels, STATUS, statusTone } from './labels';

const hasMoney = (type: DocumentType) => type === 'receipt' || type === 'supplier_return';

function partyText(d: DocumentRow, reasons: Record<string, string>) {
  if (d.type === 'transfer') return `${d.warehouse_name} → ${d.to_warehouse_name}`;
  if (d.type === 'issue') return reasons[d.reason] ?? '';
  if (d.type === 'count') return d.warehouse_name;
  return d.supplier_name;
}

export function DocumentDetail({ id, config, onClose, onChanged, toast }: PageProps & { id: string; onClose: () => void; onChanged: () => void }) {
  const { data: doc, error, reload } = useApi(documentView(id));
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const reasons = reasonLabels(config);
  async function act(action: 'delete' | 'complete' | 'cancel', confirmText?: string) {
    if (confirmText && !window.confirm(confirmText)) return;
    setBusy(true); setErr('');
    try {
      if (action === 'delete') { await deleteDocument(id); onChanged(); onClose(); toast('Đã xóa phiếu tạm.'); return; }
      await (action === 'complete' ? completeDocument : cancelDocument)(id);
      reload(); onChanged(); toast(action === 'complete' ? 'Đã hoàn thành phiếu, tồn kho đã cập nhật.' : 'Đã hủy phiếu, tồn kho đã hoàn lại.');
    } catch (e) { setErr(message(e)); } finally { setBusy(false); }
  }
  const t = doc && DOC_TYPES[doc.type];
  return <Modal wide title={t ? `${t.label} ${doc.number}` : 'Đang tải…'} onClose={onClose}
    footer={t && <>
      <button className="button" onClick={() => window.print()}>In phiếu</button>
      {doc.status === 'draft' && <>
        <button className="button danger" disabled={busy} onClick={() => act('delete', 'Xóa phiếu tạm này?')}>Xóa</button>
        <button className="button" onClick={() => navigate(`${t.path}/${doc.id}/sua`)}>Sửa</button>
        <button className="button primary" disabled={busy} onClick={() => act('complete')}>Hoàn thành</button></>}
      {doc.status === 'completed' && <button className="button danger" disabled={busy}
        onClick={() => act('cancel', `Hủy ${doc.number}? Tồn kho sẽ được hoàn lại như trước khi lập phiếu.`)}>Hủy phiếu</button>}
    </>}>
    {error && <p className="form-error">{error}</p>}
    {t && <div className="printable">
      <div className="print-only print-head"><b>{config.brand.name}</b><h2>{t.label.toUpperCase()}</h2><p>Số: {doc.number} · Ngày {fmtDate(doc.occurred_at)}</p></div>
      <dl className="facts">
        <div><dt>Trạng thái</dt><dd><Badge tone={statusTone[doc.status]}>{STATUS[doc.status]}</Badge></dd></div>
        <div><dt>Thời gian</dt><dd>{fmtDateTime(doc.occurred_at)}</dd></div>
        <div><dt>{doc.type === 'transfer' ? 'Từ kho' : config.labels.warehouse}</dt><dd>{doc.warehouse_name}</dd></div>
        {doc.type === 'transfer' && <div><dt>Đến kho</dt><dd>{doc.to_warehouse_name}</dd></div>}
        {doc.supplier_name && <div><dt>{config.labels.supplier}</dt><dd><Link to={'/nha-cung-cap?open=' + doc.supplier_id}>{doc.supplier_code} · {doc.supplier_name}</Link></dd></div>}
        {doc.type === 'issue' && <div><dt>Lý do</dt><dd>{reasons[doc.reason]}</dd></div>}
        {doc.ref && <div><dt>Số chứng từ gốc</dt><dd>{doc.ref}</dd></div>}
        {doc.note && <div className="wide"><dt>Ghi chú</dt><dd>{doc.note}</dd></div>}
      </dl>
      <div className="table-wrap"><table className="table compact fold detail">
        <thead><tr><th>#</th><th>Mã</th><th>Tên</th><th>ĐVT</th>
          {doc.type === 'count' ? <><th className="num">Tồn sổ sách</th><th className="num">Thực tế</th><th className="num">Chênh lệch</th></>
            : <th className="num">Số lượng</th>}
          <th className="num">{hasMoney(doc.type) ? 'Đơn giá' : 'Giá vốn'}</th><th className="num">Thành tiền</th></tr></thead>
        <tbody>{doc.lines.map((l, i) => <tr key={l.id}><td className="muted desk">{i + 1}</td><td className="at-low"><b>{l.code}</b></td><td className="at-main">{l.name}</td><td className="desk">{l.unit}</td>
          {doc.type === 'count' ? <><td className="num desk">{l.book_qty == null ? <span className="muted">{fmtQty(l.stock)}*</span> : fmtQty(l.book_qty)}</td>
            <td className="num desk">{fmtQty(l.actual_qty)}</td>
            <td className={'num at-side ' + (l.qty > 0 ? 'text-green' : l.qty < 0 ? 'text-danger' : '')}>{l.book_qty == null ? '—' : (l.qty > 0 ? '+' : '') + fmtQty(l.qty)}</td></>
            : <td className="num at-side">{fmtQty(l.qty)}<span className="phone"> {l.unit}</span></td>}
          <td className="num desk">{fmtMoney(l.unit_cost)}</td><td className="num at-end">{fmtMoney(Math.round(l.qty * l.unit_cost))}</td></tr>)}</tbody>
      </table></div>
      {doc.type === 'count' && doc.status === 'draft' && <p className="muted small">* Tồn hiện tại, chênh lệch được chốt khi hoàn thành phiếu.</p>}
      <dl className="totals">
        {doc.type === 'receipt' && <><div><dt>Tổng tiền hàng</dt><dd>{fmtMoney(doc.subtotal)}</dd></div>
          <div><dt>Chiết khấu</dt><dd>{fmtMoney(doc.discount)}</dd></div></>}
        <div className="strong"><dt>{doc.type === 'count' ? 'Giá trị chênh lệch' : hasMoney(doc.type) ? 'Cần trả' : 'Giá trị hàng'}</dt><dd>{fmtMoney(doc.total)}</dd></div>
        {doc.type === 'receipt' && <div><dt>Đã trả NCC</dt><dd>{fmtMoney(doc.paid)}</dd></div>}
      </dl>
      <div className="print-only signatures"><div>Người lập</div><div>{doc.type === 'receipt' ? 'Người giao' : 'Người nhận'}</div><div>Thủ kho</div></div>
    </div>}
    {err && <p className="form-error" role="alert">{err}</p>}
  </Modal>;
}

export function DocumentList({ type, config, toast }: PageProps & { type: DocumentType }) {
  const t = DOC_TYPES[type];
  const openId = useParam('open');
  const [q, setQ] = useState('');
  const [f, setF] = useState({ status: '', time: null as DateRange | null, warehouse: '', supplier: '', reason: '' });
  const [open, setOpen] = useState(openId);
  useEffect(() => setOpen(openId), [openId]);
  const { data: warehouses } = useApi(warehousesQuery);
  const { data: suppliers } = useApi(hasMoney(type) ? suppliersQuery : null);
  const [from, to] = dateRange(f.time);
  const fields: ComponentProps<typeof FilterBar<typeof f>>['fields'] = [
    { key: 'time', label: 'Thời gian', type: 'daterange' },
    { key: 'status', label: 'Trạng thái', type: 'segmented', options: [['draft', 'Phiếu tạm'], ['completed', 'Hoàn thành'], ['cancelled', 'Đã hủy']] },
    { key: 'warehouse', label: config.labels.warehouse, type: 'select', options: (warehouses ?? []).map((w) => [w.id, w.name]) },
  ];
  if (hasMoney(type)) fields.push({ key: 'supplier', label: config.labels.supplier, type: 'select', options: (suppliers ?? []).map((s) => [s.id, s.name]) });
  if (type === 'issue') fields.push({ key: 'reason', label: 'Lý do xuất', type: 'select', options: config.issueReasons.map((r) => [r.id, r.label]) });
  const { data, error, reload } = useApi(documents({ type, status: f.status, warehouse: f.warehouse, supplier: f.supplier, reason: f.reason, from, to, q }));
  const reasons = reasonLabels(config);
  const partyLabel = type === 'transfer' ? 'Từ → đến' : type === 'issue' ? 'Lý do' : type === 'count' ? config.labels.warehouse : config.labels.supplier;
  return <>
    <PageHead title={t.short} sub={data ? `${data.length} phiếu · ${fmtMoney(data.filter((d) => d.status === 'completed').reduce((s, d) => s + d.total, 0))} ${config.currency.symbol} đã hoàn thành` : ''}>
      <Link className="button primary" to={t.path + '/moi'}><Icon name="plus" size={16} />Tạo {t.label.toLowerCase()}</Link>
    </PageHead>
    <FilterBar q={q} onQ={setQ} placeholder={'Tìm theo số phiếu, ghi chú' + (hasMoney(type) ? ', NCC' : '')} values={f} onChange={setF} fields={fields} />
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table fold">
      <thead><tr><th>Số phiếu</th><th>Thời gian</th><th>{partyLabel}</th>{type !== 'transfer' && type !== 'count' && <th>{config.labels.warehouse}</th>}
        <th className="num">Số dòng</th><th className="num">{type === 'count' ? 'Lệch (giá trị)' : 'Giá trị'}</th>{type === 'receipt' && <th className="num">Đã trả</th>}<th>Trạng thái</th></tr></thead>
      <tbody>{data?.map((d) => <tr key={d.id} className="clickable" onClick={() => setOpen(d.id)}>
        <td className="at-main"><Open>{d.number}</Open>{d.note && <div className="muted small clip">{d.note}</div>}</td><td className="at-low">{fmtDateTime(d.occurred_at)}</td>
        <td className="at-sub">{partyText(d, reasons)}</td>{type !== 'transfer' && type !== 'count' && <td className="desk">{d.warehouse_name}</td>}
        <td className="num desk">{d.line_count}</td><td className="num at-end">{fmtMoney(d.total)}</td>{type === 'receipt' && <td className="num desk">{fmtMoney(d.paid)}</td>}
        <td className="at-side"><Badge tone={statusTone[d.status]}>{STATUS[d.status]}</Badge></td>
      </tr>)}</tbody></table>
      {!data && !error && <Empty>Đang tải…</Empty>}{data && !data.length && <Empty>Chưa có phiếu nào. <Link to={t.path + '/moi'}>Tạo phiếu đầu tiên</Link></Empty>}
    </div>
    {open && <DocumentDetail id={open} config={config} toast={toast} onChanged={reload}
      onClose={() => { setOpen(null); if (openId) window.history.replaceState({}, '', t.path); }} />}
  </>;
}

interface FormLine { item_id: string; code: string; name: string; unit: string; stock: number; cost: number; qty: number | string; unit_cost: number; actual_qty: number | string | null }
interface FormDoc {
  number: string; status: Status; warehouse_id: string; to_warehouse_id: string; supplier_id: string; reason: string; note: string; ref: string;
  discount: number; paid: number; occurred_at: string; lines: FormLine[];
}

export function DocumentForm({ type, id, config, toast }: PageProps & { type: DocumentType; id?: string }) {
  const t = DOC_TYPES[type];
  const { data: warehouses } = useApi(warehousesQuery);
  const { data: suppliers } = useApi(hasMoney(type) ? suppliersQuery : null);
  const { data: existing } = useApi(id ? documentView(id) : null);
  const [doc, setDoc] = useState<FormDoc | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const active = (warehouses ?? []).filter((w) => w.active);

  useEffect(() => {
    if (id && existing) {
      setDoc({ ...existing, to_warehouse_id: existing.to_warehouse_id ?? '', supplier_id: existing.supplier_id ?? '', occurred_at: toLocalInput(existing.occurred_at),
        lines: existing.lines.map((l) => ({ item_id: l.item_id, code: l.code, name: l.name, unit: l.unit, stock: l.stock, qty: l.qty, unit_cost: l.unit_cost, actual_qty: l.actual_qty, cost: l.current_cost })) });
    } else if (!id && warehouses && !doc) {
      const fromQuery = new URLSearchParams(window.location.search);
      setDoc({ number: '', status: 'draft', warehouse_id: active[0]?.id ?? '', to_warehouse_id: active[1]?.id ?? '', supplier_id: fromQuery.get('supplier') ?? '',
        reason: config.issueReasons[0]?.id ?? '', note: '', ref: '', discount: 0, paid: 0, occurred_at: toLocalInput(), lines: [] });
    }
  }, [existing, warehouses]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'F3') { e.preventDefault(); document.getElementById('item-picker')?.focus(); } };
    window.addEventListener('keydown', onKey); return () => window.removeEventListener('keydown', onKey);
  }, []);

  if (!doc) return <p className="muted">Đang tải…</p>;
  if (doc.status !== 'draft') return <p className="form-error">Chỉ sửa được phiếu tạm.</p>;
  const change = (fn: (d: FormDoc) => Partial<FormDoc>) => setDoc((d) => d && { ...d, ...fn(d) });
  const set = <K extends keyof FormDoc>(k: K, v: FormDoc[K]) => change(() => ({ [k]: v }));
  const setLine = <K extends keyof FormLine>(i: number, k: K, v: FormLine[K]) => change((d) => ({ lines: d.lines.map((l, j) => j === i ? { ...l, [k]: v } : l) }));
  const subtotal = doc.lines.reduce((s, l) => s + Math.round((Number(l.qty) || 0) * (hasMoney(type) ? l.unit_cost : l.cost)), 0);
  const total = subtotal - (type === 'receipt' ? Math.min(doc.discount, subtotal) : 0);

  async function save(complete: boolean) {
    if (!doc) return;
    setBusy(true); setError('');
    try {
      const { warehouse_id, to_warehouse_id, supplier_id, reason, note, ref, discount, paid } = doc;
      const at = new Date(doc.occurred_at); // the field can be emptied: then it is now
      const out = await saveDocument(id, { type, warehouse_id, to_warehouse_id, supplier_id, reason, note, ref, discount, paid, complete, ...(!Number.isNaN(at.getTime()) && { occurred_at: at.toISOString() }),
        lines: doc.lines.map(({ item_id, qty, unit_cost, actual_qty }) => ({ item_id, qty, unit_cost, actual_qty })) });
      toast(complete ? `${out.number} đã hoàn thành, tồn kho đã cập nhật.` : `Đã lưu tạm ${out.number}.`);
      navigate(t.path + '?open=' + out.id);
    } catch (e) { setError(message(e)); } finally { setBusy(false); }
  }

  return <>
    <PageHead title={(id ? 'Sửa ' : '') + t.label + (doc.number ? ' ' + doc.number : '')}>
      <Link className="button" to={t.path}>Quay lại</Link>
    </PageHead>
    <div className="doc-form">
      <section className="card lines-card">
        <ItemPicker warehouseId={doc.warehouse_id} exclude={doc.lines.map((l) => l.item_id)} onPick={(item) => change((d) => ({ lines: [...d.lines, {
          item_id: item.id, code: item.code, name: item.name, unit: item.unit, stock: item.qty, cost: item.cost,
          qty: type === 'count' ? 0 : 1, unit_cost: item.cost, actual_qty: type === 'count' ? item.qty : null }] }))} />
        {doc.lines.length ? <div className="table-wrap"><table className="table lines fold">
          <thead><tr><th>#</th><th>Hàng</th><th className="num">Tồn kho</th>
            {type === 'count' ? <><th className="num">Thực tế</th><th className="num">Lệch</th></> : <th className="num">Số lượng</th>}
            {hasMoney(type) && <th className="num">Đơn giá</th>}<th className="num">Thành tiền</th><th /></tr></thead>
          <tbody>{doc.lines.map((l, i) => {
            const short = ['issue', 'transfer', 'supplier_return'].includes(type) && Number(l.qty) > l.stock;
            return <tr key={l.item_id}>
              <td className="muted desk">{i + 1}</td>
              <td className="at-main"><b>{l.code}</b> {l.name} <span className="muted">({l.unit})</span></td>
              <td className="num muted at-low"><span className="phone">Tồn </span>{fmtQty(l.stock)}</td>
              {type === 'count' ? <><td className="num at-qty"><input className="num-input" type="number" min="0" step={qtyStep()} value={l.actual_qty ?? ''} aria-label={'Thực tế ' + l.code}
                onChange={(e) => setLine(i, 'actual_qty', e.target.value)} /></td>
                <td className={'num desk ' + ((Number(l.actual_qty) - l.stock) > 0 ? 'text-green' : (Number(l.actual_qty) - l.stock) < 0 ? 'text-danger' : '')}>{fmtQty((Number(l.actual_qty) || 0) - l.stock)}</td></>
                : <td className="num at-qty"><input className={'num-input' + (short ? ' invalid' : '')} type="number" min="0" step={qtyStep()} value={l.qty} aria-label={'Số lượng ' + l.code}
                  onChange={(e) => setLine(i, 'qty', e.target.value)} />{short && <div className="text-danger small">Vượt tồn</div>}</td>}
              {hasMoney(type) && <td className="num at-price"><MoneyInput className="num-input wide" value={l.unit_cost} aria-label={'Đơn giá ' + l.code} onChange={(v) => setLine(i, 'unit_cost', v)} /></td>}
              <td className="num at-sum">{type === 'count' ? fmtMoney(Math.round(((Number(l.actual_qty) || 0) - l.stock) * l.cost)) : fmtMoney(Math.round((Number(l.qty) || 0) * (hasMoney(type) ? l.unit_cost : l.cost)))}</td>
              <td className="at-end"><button className="icon-btn" aria-label={'Bỏ ' + l.code} onClick={() => change((d) => ({ lines: d.lines.filter((_, j) => j !== i) }))}><Icon name="close" /></button></td>
            </tr>;
          })}</tbody></table></div> : <Empty>Tìm và chọn {config.labels.itemShort} ở ô phía trên để thêm vào phiếu.</Empty>}
      </section>
      <aside className="card side">
        <Field label="Thời gian"><input type="datetime-local" value={doc.occurred_at} onChange={(e) => set('occurred_at', e.target.value)} /></Field>
        <Field label={type === 'transfer' ? 'Từ kho' : config.labels.warehouse}><select value={doc.warehouse_id} onChange={(e) => set('warehouse_id', e.target.value)}>
          {active.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>
        {type === 'transfer' && <Field label="Đến kho"><select value={doc.to_warehouse_id ?? ''} onChange={(e) => set('to_warehouse_id', e.target.value)}>
          {active.filter((w) => w.id !== doc.warehouse_id).map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>}
        {hasMoney(type) && <Field label={config.labels.supplier}><select value={doc.supplier_id ?? ''} onChange={(e) => set('supplier_id', e.target.value)} required>
          <option value="">Chọn {config.labels.supplier.toLowerCase()}</option>
          {suppliers?.filter((s) => s.active || s.id === doc.supplier_id).map((s) => <option key={s.id} value={s.id}>{s.code} · {s.name}</option>)}</select></Field>}
        {type === 'issue' && <Field label="Lý do xuất"><select value={doc.reason} onChange={(e) => set('reason', e.target.value)}>
          {config.issueReasons.map((r) => <option key={r.id} value={r.id}>{r.label}</option>)}</select></Field>}
        {type !== 'count' && <Field label="Số chứng từ gốc" hint={type === 'receipt' ? 'Số hóa đơn của NCC' : ''}><input value={doc.ref} onChange={(e) => set('ref', e.target.value)} maxLength={80} /></Field>}
        <Field label="Ghi chú"><textarea rows={2} value={doc.note} onChange={(e) => set('note', e.target.value)} maxLength={1000} /></Field>
        <dl className="totals">
          <div><dt>Tổng số lượng</dt><dd>{fmtQty(doc.lines.reduce((s, l) => s + (Number(type === 'count' ? l.actual_qty : l.qty) || 0), 0))}</dd></div>
          {type !== 'count' && <div><dt>{hasMoney(type) ? 'Tổng tiền hàng' : 'Giá trị (giá vốn)'}</dt><dd>{fmtMoney(subtotal)}</dd></div>}
        </dl>
        {type === 'receipt' && <>
          <Field label="Chiết khấu"><MoneyInput value={doc.discount} onChange={(v) => set('discount', v)} /></Field>
          <dl className="totals"><div className="strong"><dt>Cần trả NCC</dt><dd>{fmtMoney(total)}</dd></div></dl>
          <Field label="Tiền trả NCC" hint={total > 0 && <button type="button" className="linkish" onClick={() => set('paid', total)}>Trả đủ {fmtMoney(total)}</button>}>
            <MoneyInput value={doc.paid} onChange={(v) => set('paid', v)} /></Field>
          {total - doc.paid > 0 && <p className="muted small">Ghi nợ NCC: <b>{fmtMoney(total - Math.min(doc.paid, total))}</b></p>}
        </>}
        {error && <p className="form-error" role="alert">{error}</p>}
        <div className="side-actions">
          <button className="button" disabled={busy} onClick={() => save(false)}>Lưu tạm</button>
          <button className="button primary" disabled={busy || !doc.lines.length} onClick={() => save(true)}>Hoàn thành</button>
        </div>
      </aside>
    </div>
  </>;
}
