import { useEffect, useState, type FormEvent } from 'react';
import type { PageProps } from '../../shared/ui';
import { message, useApi } from '../../shared/api';
import { dateRange, FilterBar, type DateRange } from '../../shared/filters';
import { fmtDate, fmtMoney, normalize } from '../../shared/format';
import { Icon } from '../../shared/icons';
import { Link, navigate, useParam } from '../../shared/router';
import type { App, PaymentView, SupplierView } from '../../shared/types.gen';
import { Badge, Empty, Field, Modal, MoneyInput, Open, PageHead } from '../../shared/ui';
import { DOC_TYPES, STATUS, statusTone } from '../inventory/labels';
import { cancelPayment, paySupplier, saveSupplier, supplier as supplierQuery, suppliers } from './api';

type SupplierFields = Pick<SupplierView, 'code' | 'name' | 'contact' | 'phone' | 'email' | 'tax_code' | 'address' | 'note' | 'opening_payable' | 'active'>;
const areaOf = (s: SupplierView) => (s.address.split(',').at(-1) ?? '').trim();

function SupplierForm({ supplier, config, onClose, onSaved }: { supplier: SupplierView | null; config: App; onClose: () => void; onSaved: () => void }) {
  const [form, setForm] = useState<SupplierFields>(supplier ?? { code: '', name: '', contact: '', phone: '', email: '', tax_code: '', address: '', note: '', opening_payable: 0, active: true });
  const [error, setError] = useState('');
  const set = <K extends keyof SupplierFields>(k: K, v: SupplierFields[K]) => setForm((f) => ({ ...f, [k]: v }));
  async function save(e: FormEvent) {
    e.preventDefault(); setError('');
    try { await saveSupplier(supplier?.id, form); onSaved(); }
    catch (err) { setError(message(err)); }
  }
  return <Modal title={(supplier ? 'Sửa ' : 'Thêm ') + config.labels.supplier.toLowerCase()} onClose={onClose}
    footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="supplier-form">Lưu</button></>}>
    <form id="supplier-form" className="form-grid" onSubmit={save}>
      <Field label="Mã" hint={supplier ? '' : 'Bỏ trống để tự sinh'}><input value={form.code} onChange={(e) => set('code', e.target.value)} maxLength={40} /></Field>
      <Field label="Tên"><input value={form.name} onChange={(e) => set('name', e.target.value)} required maxLength={200} autoFocus /></Field>
      <Field label="Người liên hệ"><input value={form.contact} onChange={(e) => set('contact', e.target.value)} maxLength={120} /></Field>
      <Field label="Điện thoại"><input value={form.phone} onChange={(e) => set('phone', e.target.value)} maxLength={60} inputMode="tel" /></Field>
      <Field label="Email"><input type="email" value={form.email} onChange={(e) => set('email', e.target.value)} maxLength={160} /></Field>
      <Field label="Mã số thuế"><input value={form.tax_code} onChange={(e) => set('tax_code', e.target.value)} maxLength={40} /></Field>
      <Field label="Địa chỉ" wide><input value={form.address} onChange={(e) => set('address', e.target.value)} maxLength={300} /></Field>
      <Field label="Nợ đầu kỳ" hint="Số đang nợ NCC trước khi dùng phần mềm"><MoneyInput value={form.opening_payable} onChange={(v) => set('opening_payable', v)} /></Field>
      <Field label="Ghi chú" wide><textarea rows={2} value={form.note} onChange={(e) => set('note', e.target.value)} maxLength={1000} /></Field>
      {supplier && <label className="check wide"><input type="checkbox" checked={form.active} onChange={(e) => set('active', e.target.checked)} /> Đang giao dịch</label>}
      {error && <p className="form-error wide" role="alert">{error}</p>}
    </form>
  </Modal>;
}

function SupplierDetail({ id, config, onClose, onEdit, onChanged, toast }: PageProps & { id: string; onClose: () => void; onEdit: (s: SupplierView) => void; onChanged: () => void }) {
  const { data: s, error, reload } = useApi(supplierQuery(id));
  const [tab, setTab] = useState('docs');
  const [pay, setPay] = useState({ amount: 0, method: config.paymentMethods[0] ?? '', note: '' });
  const [err, setErr] = useState('');
  async function addPayment(e: FormEvent) {
    e.preventDefault(); setErr('');
    try { await paySupplier(id, pay); setPay({ ...pay, amount: 0, note: '' }); reload(); onChanged(); toast('Đã ghi nhận thanh toán.'); }
    catch (x) { setErr(message(x)); }
  }
  async function undoPayment(p: PaymentView) {
    if (!window.confirm(`Hủy khoản trả ${fmtMoney(p.amount)}? Nợ cần trả sẽ tăng lại.`)) return;
    setErr('');
    try { await cancelPayment(id, p.id); reload(); onChanged(); toast('Đã hủy khoản trả.'); } catch (x) { setErr(message(x)); }
  }
  return <Modal wide title={s ? `${s.code} · ${s.name}` : 'Đang tải…'} onClose={onClose}
    footer={s && <><button className="button" onClick={() => onEdit(s)}>Sửa thông tin</button>
      <button className="button" onClick={() => navigate('/tra-hang-nhap/moi?supplier=' + s.id)}>Trả hàng</button>
      <button className="button primary" onClick={() => navigate('/nhap-hang/moi?supplier=' + s.id)}>Nhập hàng</button></>}>
    {error && <p className="form-error">{error}</p>}
    {s && <>
      <div className="stats small">
        <div className="stat"><span>Nợ cần trả</span><strong className={s.payable > 0 ? 'text-danger' : ''}>{fmtMoney(s.payable)}</strong></div>
        <div className="stat"><span>Tổng đã nhập</span><strong>{fmtMoney(s.purchased)}</strong></div>
        <div className="stat"><span>Giao dịch gần nhất</span><strong>{fmtDate(s.last_activity) || '—'}</strong></div>
      </div>
      <dl className="facts">
        <div><dt>Liên hệ</dt><dd>{s.contact || '—'}</dd></div><div><dt>Điện thoại</dt><dd>{s.phone ? <a href={'tel:' + s.phone.replace(/\s/g, '')}>{s.phone}</a> : '—'}</dd></div>
        <div><dt>Mã số thuế</dt><dd>{s.tax_code || '—'}</dd></div><div><dt>Địa chỉ</dt><dd>{s.address || '—'}</dd></div>
      </dl>
      <div className="segmented" role="tablist">
        <button role="tab" aria-selected={tab === 'docs'} aria-pressed={tab === 'docs'} onClick={() => setTab('docs')}>Lịch sử nhập / trả</button>
        <button role="tab" aria-selected={tab === 'pay'} aria-pressed={tab === 'pay'} onClick={() => setTab('pay')}>Thanh toán & công nợ</button>
      </div>
      {tab === 'docs' ? (s.documents.length ? <div className="table-wrap"><table className="table compact fold detail">
        <thead><tr><th>Số phiếu</th><th>Loại</th><th>Thời gian</th><th className="num">Giá trị</th><th>Trạng thái</th></tr></thead>
        <tbody>{s.documents.map((d) => <tr key={d.id}><td className="at-main"><Link to={DOC_TYPES[d.type].path + '?open=' + d.id}>{d.number}</Link></td><td className="at-sub">{DOC_TYPES[d.type].short}</td>
          <td className="at-low">{fmtDate(d.occurred_at)}</td><td className="num at-end">{fmtMoney(d.total)}</td><td className="at-side"><Badge tone={statusTone[d.status]}>{STATUS[d.status]}</Badge></td></tr>)}</tbody>
      </table></div> : <Empty>Chưa có giao dịch.</Empty>) : <>
        <form className="pay-form" onSubmit={addPayment}>
          <Field label="Số tiền trả"><MoneyInput value={pay.amount} onChange={(v) => setPay({ ...pay, amount: v })} /></Field>
          <Field label="Hình thức"><select value={pay.method} onChange={(e) => setPay({ ...pay, method: e.target.value })}>
            {config.paymentMethods.map((m) => <option key={m}>{m}</option>)}</select></Field>
          <Field label="Ghi chú"><input value={pay.note} onChange={(e) => setPay({ ...pay, note: e.target.value })} maxLength={300} /></Field>
          <button className="button primary" disabled={!pay.amount}>Ghi nhận</button>
          {s.payable > 0 && <button type="button" className="linkish" onClick={() => setPay({ ...pay, amount: s.payable })}>Trả hết {fmtMoney(s.payable)}</button>}
        </form>
        {err && <p className="form-error">{err}</p>}
        {s.payments.length ? <table className="table compact fold detail"><thead><tr><th>Thời gian</th><th>Hình thức</th><th>Nội dung</th><th className="num">Số tiền</th></tr></thead>
          <tbody>{s.payments.map((p) => <tr key={p.id}><td className="at-low">{fmtDate(p.occurred_at)}</td><td className="at-main">{p.method}</td><td className="at-sub">{p.note}{!p.document_id && <> <button type="button" className="linkish" onClick={() => undoPayment(p)}>Hủy</button></>}</td><td className="num at-end">{fmtMoney(p.amount)}</td></tr>)}</tbody></table>
          : <Empty>Chưa có thanh toán.</Empty>}
      </>}
    </>}
  </Modal>;
}

export default function Suppliers({ config, toast }: PageProps) {
  const openId = useParam('open');
  const { data, error, reload } = useApi(suppliers);
  const [q, setQ] = useState('');
  const [f, setF] = useState({ debt: '', active: '', activity: null as DateRange | null, area: '' });
  const [editing, setEditing] = useState<SupplierView | 'new' | null>(null);
  const [viewing, setViewing] = useState(openId);
  useEffect(() => setViewing(openId), [openId]);
  const [from, to] = dateRange(f.activity);
  const areas = [...new Set((data ?? []).map((s) => areaOf(s)).filter(Boolean))].sort();
  const rows = (data ?? []).filter((s) => (!f.debt || (f.debt === 'yes' ? s.payable > 0 : s.payable <= 0))
    && (!f.active || String(s.active) === f.active) && (!f.area || areaOf(s) === f.area)
    && (!from || (s.last_activity && s.last_activity >= from)) && (!to || (s.last_activity && s.last_activity < to))
    && normalize(`${s.code} ${s.name} ${s.phone} ${s.tax_code}`).includes(normalize(q)));
  return <>
    <PageHead title={config.labels.supplier} sub={`Tổng nợ cần trả ${fmtMoney(rows.reduce((t, s) => t + s.payable, 0))} ${config.currency.symbol}`}>
      <button className="button primary" onClick={() => setEditing('new')}><Icon name="plus" size={16} />Thêm {config.labels.supplier.toLowerCase()}</button>
    </PageHead>
    <FilterBar q={q} onQ={setQ} placeholder="Tìm theo mã, tên, SĐT, MST" values={f} onChange={setF} fields={[
      { key: 'debt', label: 'Công nợ', type: 'segmented', options: [['yes', 'Còn nợ'], ['no', 'Hết nợ']] },
      { key: 'activity', label: 'Giao dịch gần nhất', type: 'daterange' },
      { key: 'active', label: 'Trạng thái', type: 'segmented', options: [['true', 'Đang giao dịch'], ['false', 'Ngừng']] },
      { key: 'area', label: 'Khu vực', type: 'select', options: areas.map((a) => [a, a]) },
    ]} />
    {error && <p className="form-error">{error}</p>}
    <div className="table-wrap card flush"><table className="table fold">
      <thead><tr><th>Mã</th><th>Tên</th><th>Điện thoại</th><th className="num">Tổng mua</th><th className="num">Nợ cần trả</th><th>Gần nhất</th></tr></thead>
      <tbody>{rows.map((s) => <tr key={s.id} className="clickable" onClick={() => setViewing(s.id)}>
        <td className="at-low"><Open>{s.code}</Open></td><td className="at-main">{s.name} {!s.active && <Badge>Ngừng</Badge>}</td><td className="desk">{s.phone}</td>
        <td className="num desk">{fmtMoney(s.purchased)}</td><td className={'num at-end ' + (s.payable > 0 ? 'text-danger' : '')}>{fmtMoney(s.payable)}</td><td className="at-side muted">{fmtDate(s.last_activity)}</td>
      </tr>)}</tbody></table>{!data && !error && <Empty>Đang tải…</Empty>}{data && !rows.length && <Empty>Không có nhà cung cấp phù hợp.</Empty>}</div>
    {viewing && <SupplierDetail id={viewing} config={config} toast={toast} onChanged={reload}
      onClose={() => { setViewing(null); if (openId) window.history.replaceState({}, '', '/nha-cung-cap'); }}
      onEdit={(s) => { setViewing(null); setEditing(s); }} />}
    {editing && <SupplierForm supplier={editing === 'new' ? null : editing} config={config} onClose={() => setEditing(null)}
      onSaved={() => { setEditing(null); reload(); toast('Đã lưu nhà cung cấp.'); }} />}
  </>;
}
