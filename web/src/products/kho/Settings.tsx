import { useState } from 'react';
import type { PageProps } from '../../shared/ui';
import { DOC_TYPES } from '../../domains/inventory/labels';
import { api, message } from '../../shared/api';
import { PageHead } from '../../shared/ui';

export default function Settings({ config, toast }: PageProps) {
  const [busy, setBusy] = useState(false);
  async function reset() {
    if (!window.confirm('Xóa toàn bộ dữ liệu hiện tại và nạp lại dữ liệu mẫu?')) return;
    setBusy(true);
    try { await api('/api/demo/reset', 'POST'); toast('Đã nạp lại dữ liệu mẫu.'); } catch (e) { toast(message(e), 'error'); } finally { setBusy(false); }
  }
  const numbered = [...Object.entries(DOC_TYPES).map(([k, t]) => [k, t.label] as const), ['item', config.labels.item], ['supplier', config.labels.supplier], ['warehouse', config.labels.warehouse]] as const;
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
