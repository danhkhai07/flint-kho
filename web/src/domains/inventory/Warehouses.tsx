import { useState, type FormEvent } from 'react';
import type { PageProps } from '../../shared/ui';
import { message, useApi } from '../../shared/api';
import { fmtMoney } from '../../shared/format';
import { Icon } from '../../shared/icons';
import type { App, WarehouseView } from '../../shared/types.gen';
import { Badge, Field, Modal, Open, PageHead } from '../../shared/ui';
import { saveWarehouse, warehouses } from './api';

function WarehouseForm({ wh, config, onClose, onSaved }: { wh: WarehouseView | null; config: App; onClose: () => void; onSaved: () => void }) {
  const [form, setForm] = useState(wh ?? { code: '', name: '', address: '', active: true });
  const [error, setError] = useState('');
  async function save(e: FormEvent) {
    e.preventDefault(); setError('');
    try { await saveWarehouse(wh?.id, form); onSaved(); }
    catch (x) { setError(message(x)); }
  }
  return <Modal title={(wh ? 'Sửa ' : 'Thêm ') + config.labels.warehouse.toLowerCase()} onClose={onClose}
    footer={<><button className="button" onClick={onClose}>Bỏ qua</button><button className="button primary" form="wh-form">Lưu</button></>}>
    <form id="wh-form" className="form-grid" onSubmit={save}>
      <Field label="Mã" hint={wh ? '' : 'Bỏ trống để tự sinh'}><input value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} maxLength={30} /></Field>
      <Field label="Tên"><input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required maxLength={200} autoFocus /></Field>
      <Field label="Địa chỉ" wide><input value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} maxLength={300} /></Field>
      {wh && <label className="check wide"><input type="checkbox" checked={form.active} onChange={(e) => setForm({ ...form, active: e.target.checked })} /> Đang sử dụng</label>}
      {error && <p className="form-error wide" role="alert">{error}</p>}
    </form>
  </Modal>;
}

export default function Warehouses({ config, toast }: PageProps) {
  const { data, reload } = useApi(warehouses);
  const [editing, setEditing] = useState<WarehouseView | 'new' | null>(null);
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
