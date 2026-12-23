import React, { useEffect, useState } from 'react';
import { api, useApi, fmtMoney, fmtQty, fmtDate, fmtDateTime, DOC_TYPES, STATUS, navigate, useLocation, toLocalInput, qtyStep } from '../lib.js';
import { Icon } from '../icons.jsx';
import { Open, PageHead, Modal, Field, Badge, statusTone, Empty, MoneyInput, ItemPicker, Link, FilterBar, dateRange } from '../ui.jsx';

const hasMoney = (type) => type === 'receipt' || type === 'supplier_return';

function partyText(d, reasons) {
  if (d.type === 'transfer') return `${d.warehouse_name} → ${d.to_warehouse_name}`;
  if (d.type === 'issue') return reasons[d.reason] ?? '';
  if (d.type === 'count') return d.warehouse_name;
  return d.supplier_name;
}

export function DocumentDetail({ id, config, onClose, onChanged, toast }) {
  const { data: doc, error, reload } = useApi('/api/documents/' + id);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const reasons = Object.fromEntries(config.issueReasons.map((r) => [r.id, r.label]));
  async function act(action, confirmText) {
    if (confirmText && !window.confirm(confirmText)) return;
    setBusy(true); setErr('');
    try {
      if (action === 'delete') { await api('/api/documents/' + id, 'DELETE'); onChanged(); onClose(); toast('Đã xóa phiếu tạm.'); return; }
      await api(`/api/documents/${id}/${action}`, 'POST');
      reload(); onChanged(); toast(action === 'complete' ? 'Đã hoàn thành phiếu, tồn kho đã cập nhật.' : 'Đã hủy phiếu, tồn kho đã hoàn lại.');
    } catch (e) { setErr(e.message); } finally { setBusy(false); }
  }
  const t = doc && DOC_TYPES[doc.type];
  return <Modal wide title={doc ? `${t.label} ${doc.number}` : 'Đang tải…'} onClose={onClose}
    footer={doc && <>
      <button className="button" onClick={() => window.print()}>In phiếu</button>
      {doc.status === 'draft' && <>
        <button className="button danger" disabled={busy} onClick={() => act('delete', 'Xóa phiếu tạm này?')}>Xóa</button>
        <button className="button" onClick={() => navigate(`${t.path}/${doc.id}/sua`)}>Sửa</button>
        <button className="button primary" disabled={busy} onClick={() => act('complete')}>Hoàn thành</button></>}
      {doc.status === 'completed' && <button className="button danger" disabled={busy}
        onClick={() => act('cancel', `Hủy ${doc.number}? Tồn kho sẽ được hoàn lại như trước khi lập phiếu.`)}>Hủy phiếu</button>}
    </>}>
    {error && <p className="form-error">{error}</p>}
    {doc && <div className="printable">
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

export function DocumentList({ type, config, toast }) {
  const t = DOC_TYPES[type];
  const loc = useLocation();
  const openId = new URLSearchParams(loc.split('?')[1]).get('open');
  const [q, setQ] = useState('');
  const [f, setF] = useState({ status: '', time: null, warehouse: '', supplier: '', reason: '' });
  const [open, setOpen] = useState(openId);
  useEffect(() => setOpen(openId), [openId]);
  const { data: warehouses } = useApi('/api/warehouses');
  const { data: suppliers } = useApi(hasMoney(type) ? '/api/suppliers' : null);
  const [from, to] = dateRange(f.time);
  const params = new URLSearchParams({ type, ...Object.fromEntries(['status', 'warehouse', 'supplier', 'reason'].filter((k) => f[k]).map((k) => [k, f[k]])),
    ...(from && { from }), ...(to && { to }), ...(q && { q }) });
  const fields = [
    { key: 'time', label: 'Thời gian', type: 'daterange' },
    { key: 'status', label: 'Trạng thái', type: 'segmented', options: [['draft', 'Phiếu tạm'], ['completed', 'Hoàn thành'], ['cancelled', 'Đã hủy']] },
    { key: 'warehouse', label: config.labels.warehouse, type: 'select', options: (warehouses ?? []).map((w) => [w.id, w.name]) },
    ...(hasMoney(type) ? [{ key: 'supplier', label: config.labels.supplier, type: 'select', options: (suppliers ?? []).map((s) => [s.id, s.name]) }] : []),
    ...(type === 'issue' ? [{ key: 'reason', label: 'Lý do xuất', type: 'select', options: config.issueReasons.map((r) => [r.id, r.label]) }] : []),
  ];
  const { data, error, reload } = useApi('/api/documents?' + params);
  const reasons = Object.fromEntries(config.issueReasons.map((r) => [r.id, r.label]));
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

export function DocumentForm({ type, id, config, toast }) {
  const t = DOC_TYPES[type];
  const { data: warehouses } = useApi('/api/warehouses');
  const { data: suppliers } = useApi(hasMoney(type) ? '/api/suppliers' : null);
  const { data: existing } = useApi(id ? '/api/documents/' + id : null);
  const [doc, setDoc] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const active = (warehouses ?? []).filter((w) => w.active);

  useEffect(() => {
    if (id && existing) {
      setDoc({ ...existing, occurred_at: toLocalInput(existing.occurred_at),
        lines: existing.lines.map((l) => ({ item_id: l.item_id, code: l.code, name: l.name, unit: l.unit, stock: l.stock, qty: l.qty, unit_cost: l.unit_cost, actual_qty: l.actual_qty, cost: l.current_cost })) });
    } else if (!id && warehouses && !doc) {
      const fromQuery = new URLSearchParams(window.location.search);
      setDoc({ type, warehouse_id: active[0]?.id ?? '', to_warehouse_id: active[1]?.id ?? '', supplier_id: fromQuery.get('supplier') ?? '',
        reason: config.issueReasons[0]?.id ?? '', note: '', ref: '', discount: 0, paid: 0, occurred_at: toLocalInput(), lines: [] });
    }
  }, [existing, warehouses]);

  useEffect(() => {
    const onKey = (e) => { if (e.key === 'F3') { e.preventDefault(); document.getElementById('item-picker')?.focus(); } };
    window.addEventListener('keydown', onKey); return () => window.removeEventListener('keydown', onKey);
  }, []);

  if (!doc) return <p className="muted">Đang tải…</p>;
  if (id && doc.status && doc.status !== 'draft') return <p className="form-error">Chỉ sửa được phiếu tạm.</p>;
  const set = (k, v) => setDoc((d) => ({ ...d, [k]: v }));
  const setLine = (i, k, v) => setDoc((d) => ({ ...d, lines: d.lines.map((l, j) => j === i ? { ...l, [k]: v } : l) }));
  const subtotal = doc.lines.reduce((s, l) => s + Math.round((Number(l.qty) || 0) * (hasMoney(type) ? l.unit_cost : l.cost)), 0);
  const total = subtotal - (type === 'receipt' ? Math.min(doc.discount, subtotal) : 0);

  async function save(complete) {
    setBusy(true); setError('');
    try {
      const payload = { ...doc, occurred_at: new Date(doc.occurred_at).toISOString(), complete };
      const out = await api('/api/documents' + (id ? '/' + id : ''), id ? 'PUT' : 'POST', payload);
      toast(complete ? `${out.number} đã hoàn thành, tồn kho đã cập nhật.` : `Đã lưu tạm ${out.number}.`);
      navigate(t.path + '?open=' + out.id);
    } catch (e) { setError(e.message); } finally { setBusy(false); }
  }

  return <>
    <PageHead title={(id ? 'Sửa ' : '') + t.label + (doc.number ? ' ' + doc.number : '')}>
      <Link className="button" to={t.path}>Quay lại</Link>
    </PageHead>
    <div className="doc-form">
      <section className="card lines-card">
        <ItemPicker warehouseId={doc.warehouse_id} exclude={doc.lines.map((l) => l.item_id)} onPick={(item) => setDoc((d) => ({ ...d, lines: [...d.lines, {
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
                <td className={'num desk ' + ((l.actual_qty - l.stock) > 0 ? 'text-green' : (l.actual_qty - l.stock) < 0 ? 'text-danger' : '')}>{fmtQty((Number(l.actual_qty) || 0) - l.stock)}</td></>
                : <td className="num at-qty"><input className={'num-input' + (short ? ' invalid' : '')} type="number" min="0" step={qtyStep()} value={l.qty} aria-label={'Số lượng ' + l.code}
                  onChange={(e) => setLine(i, 'qty', e.target.value)} />{short && <div className="text-danger small">Vượt tồn</div>}</td>}
              {hasMoney(type) && <td className="num at-price"><MoneyInput className="num-input wide" value={l.unit_cost} aria-label={'Đơn giá ' + l.code} onChange={(v) => setLine(i, 'unit_cost', v)} /></td>}
              <td className="num at-sum">{type === 'count' ? fmtMoney(Math.round(((Number(l.actual_qty) || 0) - l.stock) * l.cost)) : fmtMoney(Math.round((Number(l.qty) || 0) * (hasMoney(type) ? l.unit_cost : l.cost)))}</td>
              <td className="at-end"><button className="icon-btn" aria-label={'Bỏ ' + l.code} onClick={() => setDoc((d) => ({ ...d, lines: d.lines.filter((_, j) => j !== i) }))}><Icon name="close" /></button></td>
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
