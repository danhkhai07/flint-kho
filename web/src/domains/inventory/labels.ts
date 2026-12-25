import type { App, DocumentType, Status } from '../../shared/types.gen';

export const DOC_TYPES: Record<DocumentType, { label: string; short: string; path: string }> = {
  receipt: { label: 'Phiếu nhập', short: 'Nhập hàng', path: '/nhap-hang' },
  issue: { label: 'Phiếu xuất', short: 'Xuất kho', path: '/xuat-kho' },
  transfer: { label: 'Phiếu chuyển kho', short: 'Chuyển kho', path: '/chuyen-kho' },
  count: { label: 'Phiếu kiểm kho', short: 'Kiểm kho', path: '/kiem-kho' },
  supplier_return: { label: 'Phiếu trả hàng nhập', short: 'Trả hàng nhập', path: '/tra-hang-nhap' },
};
export const STATUS: Record<Status, string> = { draft: 'Phiếu tạm', completed: 'Hoàn thành', cancelled: 'Đã hủy' };
export const statusTone = { draft: 'amber', completed: 'green', cancelled: 'red' } as const;
export const reasonLabels = (config: App): Record<string, string> => Object.fromEntries(config.issueReasons.map((r) => [r.id, r.label]));
