import { useState, type FormEvent } from 'react';
import type { PageProps } from '../../shared/ui';
import { DOC_TYPES } from '../../domains/inventory/labels';
import { saveSettings } from '../../domains/access/api';
import { logoFile } from '../../domains/access/logo';
import { api, message } from '../../shared/api';
import { asset } from '../../shared/site';
import { Field, PageHead } from '../../shared/ui';
import { Backups } from './Accounts';

/** What the owner changes without touching a file. */
function Shop({ config, toast, reloadConfig }: PageProps & { reloadConfig: () => Promise<void> }) {
  const start = () => ({ name: config.brand.name, accent: config.brand.accent, logo: config.brand.logo, units: config.units.join(', '), methods: config.paymentMethods.join(', '), negative: config.allowNegativeStock });
  const [form, setForm] = useState(start); const [busy, setBusy] = useState(false); const [error, setError] = useState('');
  const set = (more: Partial<typeof form>) => setForm((f) => ({ ...f, ...more }));
  const words = (text: string) => text.split(',').map((x) => x.trim()).filter(Boolean);
  async function save(e: FormEvent) {
    e.preventDefault(); setBusy(true); setError('');
    try { await saveSettings({ brand: { ...config.brand, name: form.name, accent: form.accent, logo: form.logo }, units: words(form.units), paymentMethods: words(form.methods), allowNegativeStock: form.negative }); await reloadConfig(); toast('Đã lưu cấu hình.'); } catch (x) { setError(message(x)); } finally { setBusy(false); }
  }
  return <section className="card"><h2>Nhận diện và danh mục</h2><form className="form-grid" onSubmit={save}>
    <Field label="Tên hiện trên phần mềm"><input value={form.name} required maxLength={60} onChange={(e) => set({ name: e.target.value })} /></Field>
    <Field label="Màu chính"><input type="color" value={form.accent} onChange={(e) => set({ accent: e.target.value })} /></Field>
    <div className="wide logo-field">{form.logo && <img src={asset(form.logo)} alt="Logo" />}<label className="button">{form.logo ? 'Đổi logo' : 'Chọn logo'}<input type="file" className="sr-only" accept="image/png,image/jpeg,image/webp,image/svg+xml" onChange={async (e) => { const file = e.target.files?.[0]; if (!file) return; try { set({ logo: await logoFile(file) }); } catch { toast('Không đọc được ảnh này.', 'error'); } }} /></label></div>
    <Field label="Đơn vị tính" hint="Cách nhau bằng dấu phẩy" wide><input value={form.units} required onChange={(e) => set({ units: e.target.value })} /></Field>
    <Field label="Hình thức thanh toán" hint="Cách nhau bằng dấu phẩy" wide><input value={form.methods} required onChange={(e) => set({ methods: e.target.value })} /></Field>
    <label className="check wide"><input type="checkbox" checked={form.negative} onChange={(e) => set({ negative: e.target.checked })} /> Cho xuất khi tồn kho không đủ</label>
    {error && <p className="form-error wide" role="alert">{error}</p>}
    <div className="page-actions wide"><button className="button primary" disabled={busy}>Lưu</button></div></form></section>;
}

export default function Settings({ config, toast, reloadConfig }: PageProps & { reloadConfig: () => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  async function reset() {
    if (!window.confirm('Xóa toàn bộ dữ liệu hiện tại và nạp lại dữ liệu mẫu?')) return;
    setBusy(true);
    try { await api('/api/demo/reset', 'POST'); toast('Đã nạp lại dữ liệu mẫu.'); } catch (e) { toast(message(e), 'error'); } finally { setBusy(false); }
  }
  const numbered = [...Object.entries(DOC_TYPES).map(([k, t]) => [k, t.label] as const), ['item', config.labels.item], ['supplier', config.labels.supplier], ['warehouse', config.labels.warehouse]] as const;
  if (config.user) return <>
    <PageHead title="Cấu hình" />
    <div className="grid-2 tops"><Shop config={config} toast={toast} reloadConfig={reloadConfig} />{config.backups && config.user.role === 'owner' && <Backups toast={toast} />}</div>
  </>;
  return <>
    <PageHead title="Cấu hình module" sub="Mọi tham số dưới đây nằm trong một file config.json, đổi là nhân bản cho khách khác." />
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
        <div className="wide"><dt>Tiền tố số phiếu</dt><dd>{numbered.map(([key, label]) => `${label} ${config.numbering[key] ?? ''}`).join(' · ')}</dd></div>
        <div className="wide"><dt>Hình thức thanh toán</dt><dd>{config.paymentMethods.join(', ')}</dd></div>
      </dl></section>
    </div>
    {config.demo.enabled && <section className="card"><h2>Dữ liệu mẫu</h2>
      <p className="muted">{config.demo.local && 'Dữ liệu demo được lưu riêng trên trình duyệt của bạn. '}Bản demo có sẵn 2 kho, 14 mã hàng, 4 nhà cung cấp và lịch sử nhập xuất 4 tuần. Nạp lại để trả về trạng thái ban đầu.</p>
      <button className="button danger" disabled={busy} onClick={reset}>{busy ? 'Đang nạp…' : 'Nạp lại dữ liệu mẫu'}</button></section>}
  </>;
}
