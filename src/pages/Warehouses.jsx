import React, { useState } from 'react';
import { api, useApi, fmtMoney, DOC_TYPES } from '../lib.js';
import { Icon } from '../icons.jsx';
import { Open, PageHead, Modal, Field, Badge } from '../ui.jsx';

function WarehouseForm({ wh, config, onClose, onSaved }) {
  const [form, setForm] = useState(wh ?? { code: '', name: '', address: '', active: true });
  const [error, setError] = useState('');
  async function save(e) {
    e.preventDefault(); setError('');
    try { await api('/api/warehouses' + (wh ? '/' + wh.id : ''), wh ? 'PUT' : 'POST', { ...form, active: Boolean(form.active) }); onSaved(); }
    catch (x) { setError(x.message); }
  }
  return <Modal title={(wh ? 'Sửa ' : 'Thêm ') + config.labels.warehouse.toLowerCase()} onClose={onClose}
    footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="wh-form">Lưu</button></>}>
    <form id="wh-form" className="form-grid" onSubmit={save}>
      <Field label="Mã" hint={wh ? '' : 'Bỏ trống để tự sinh'}><input value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} maxLength={30} /></Field>
      <Field label="Tên"><input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required maxLength={200} autoFocus /></Field>
      <Field label="Địa chỉ" wide><input value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} maxLength={300} /></Field>
      {wh && <label className="check wide"><input type="checkbox" checked={Boolean(form.active)} onChange={(e) => setForm({ ...form, active: e.target.checked })} /> Đang sử dụng</label>}
      {error && <p className="form-error wide" role="alert">{error}</p>}
    </form>
  </Modal>;
}

export default function Warehouses({ config, toast }) {
  const { data, reload } = useApi('/api/warehouses');
  const [editing, setEditing] = useState(null);
  return <>
    <PageHead title={'Danh sách ' + config.labels.warehouse.toLowerCase()} sub="Mỗi kho có tồn riêng; chuyển hàng giữa các kho bằng phiếu chuyển kho.">
      <button className="button primary" onClick={() => setEditing('new')}><Icon name="plus" size={16} />Thêm {config.labels.warehouse.toLowerCase()}</button>
    </PageHead>
    <div className="table-wrap card flush"><table className="table fold">
      <thead><tr><th>Mã</th><th>Tên</th><th>Địa chỉ</th><th className="num">Mã có tồn</th><th className="num">Giá trị tồn</th><th>Trạng thái</th></tr></thead>
      <tbody>{data?.map((w) => <tr key={w.id} className="clickable" onClick={() => setEditing(w)}>
        <td className="desk"><Open>{w.code}</Open></td><td className="at-main"><b>{w.name}</b></td><td className="at-low">{w.address}</td><td className="num desk">{w.sku_count}</td><td className="num at-end">{fmtMoney(w.stock_value)}</td>
        <td className="at-side">{w.active ? <Badge tone="green">Đang dùng</Badge> : <Badge>Ngừng</Badge>}</td></tr>)}</tbody></table></div>
    {editing && <WarehouseForm wh={editing === 'new' ? null : editing} config={config} onClose={() => setEditing(null)}
      onSaved={() => { setEditing(null); reload(); toast('Đã lưu kho.'); }} />}
  </>;
}

export function Settings({ config, toast }) {
  const [busy, setBusy] = useState(false);
  async function reset() {
    if (!window.confirm('Xóa toàn bộ dữ liệu hiện tại và nạp lại dữ liệu mẫu?')) return;
    setBusy(true);
    try { await api('/api/demo/reset', 'POST'); toast('Đã nạp lại dữ liệu mẫu.'); } catch (e) { toast(e.message, 'error'); } finally { setBusy(false); }
  }
  return <>
    <PageHead title="Cấu hình module" sub="Mọi tham số dưới đây nằm trong một file kho.config.json, đổi là nhân bản cho khách khác." />
    <div className="grid-2">
      <section className="card"><h2>Nhận diện và cách gọi</h2><dl className="facts">
        <div><dt>Tên ứng dụng</dt><dd>{config.brand.name}</dd></div>
        <div><dt>Màu nhấn</dt><dd><span className="swatch" style={{ background: config.brand.accent }} /> {config.brand.accent}</dd></div>
        <div><dt>Đối tượng quản lý</dt><dd>{config.labels.item}</dd></div>
        <div><dt>Nơi lưu</dt><dd>{config.labels.warehouse}</dd></div>
        <div><dt>Bên cung cấp</dt><dd>{config.labels.supplier}</dd></div>
        <div><dt>Tiền tệ</dt><dd>{config.currency.code}</dd></div>
        <div><dt>Số lẻ số lượng</dt><dd>{config.quantityDecimals}</dd></div>
        <div><dt>Cho phép âm kho</dt><dd>{config.allowNegativeStock ? 'Có' : 'Không'}</dd></div>
      </dl></section>
      <section className="card"><h2>Danh mục cấu hình</h2><dl className="facts">
        <div className="wide"><dt>Đơn vị tính</dt><dd>{config.units.join(', ')}</dd></div>
        <div className="wide"><dt>Lý do xuất</dt><dd>{config.issueReasons.map((r) => r.label).join(', ')}</dd></div>
        <div className="wide"><dt>Trường riêng của hàng</dt><dd>{config.itemFields.map((f) => f.label).join(', ') || '—'}</dd></div>
        <div className="wide"><dt>Tiền tố số phiếu</dt><dd>{Object.entries(config.numbering).map(([k, v]) => `${DOC_TYPES[k]?.label ?? { item: config.labels.item, supplier: config.labels.supplier, warehouse: config.labels.warehouse }[k] ?? k} ${v}`).join(' · ')}</dd></div>
        <div className="wide"><dt>Hình thức thanh toán</dt><dd>{config.paymentMethods.join(', ')}</dd></div>
      </dl></section>
    </div>
    {config.demo.enabled && <section className="card"><h2>Dữ liệu mẫu</h2>
      <p className="muted">{config.demo.local && 'Dữ liệu demo được lưu riêng trên trình duyệt của bạn. '}Bản demo có sẵn 2 kho, 14 mã hàng, 4 nhà cung cấp và lịch sử nhập xuất 4 tuần. Nạp lại để trả về trạng thái ban đầu.</p>
      <button className="button danger" disabled={busy} onClick={reset}>{busy ? 'Đang nạp…' : 'Nạp lại dữ liệu mẫu'}</button></section>}
  </>;
}
