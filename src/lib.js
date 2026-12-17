import { useEffect, useState, useCallback } from 'react';

export async function apiRaw(path, method = 'GET', data) {
  if (import.meta.env.VITE_STATIC) {
    const { localCall } = await import('./localApi.js');
    const out = await localCall(path, method, data);
    return { ok: out.status < 400, status: out.status, body: out.body };
  }
  const res = await fetch(path, { method, headers: data ? { 'Content-Type': 'application/json' } : undefined, body: data ? JSON.stringify(data) : undefined });
  const isJson = res.headers.get('content-type')?.includes('json');
  return { ok: res.ok, status: res.status, body: isJson ? await res.json().catch(() => ({})) : await res.text() };
}

export async function api(path, method = 'GET', data) {
  if (import.meta.env.VITE_STATIC) {
    const out = await apiRaw(path, method, data);
    if (!out.ok) throw Object.assign(Error(out.body.error ?? 'Có lỗi xảy ra.'), { status: out.status });
    return out.body;
  }
  const res = await fetch(path, {
    method,
    headers: data ? { 'Content-Type': 'application/json' } : undefined,
    body: data ? JSON.stringify(data) : undefined,
  });
  const out = await res.json().catch(() => ({}));
  if (!res.ok) throw Object.assign(Error(out.error ?? 'Có lỗi xảy ra.'), { status: res.status });
  return out;
}

export function useApi(path, deps = []) {
  const [state, setState] = useState({ data: null, error: '' });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    if (!path) return undefined;
    let live = true;
    api(path).then((data) => live && setState({ data, error: '' }))
      .catch((e) => live && setState((s) => ({ data: s.data, error: e.message })));
    return () => { live = false; };
  }, [path, tick, ...deps]);
  const reload = useCallback(() => setTick((t) => t + 1), []);
  return { ...state, reload };
}

let currency = { symbol: '₫', decimals: 0 };
let qtyDecimals = 2;
export function setFormats(config) {
  currency = config.currency ?? currency;
  qtyDecimals = config.quantityDecimals ?? 0;
}
export const fmtMoney = (n) => (n ?? 0).toLocaleString('vi-VN', { maximumFractionDigits: currency.decimals ?? 0 });
export const fmtQty = (n) => (n ?? 0).toLocaleString('vi-VN', { maximumFractionDigits: qtyDecimals });
export const qtyStep = () => (qtyDecimals ? 1 / 10 ** qtyDecimals : 1);
export const fmtDate = (iso) => iso ? new Date(iso).toLocaleDateString('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric' }) : '';
export const fmtDateTime = (iso) => iso ? new Date(iso).toLocaleString('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }) : '';
export const normalize = (v) => (v ?? '').toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replaceAll('đ', 'd');
export const toLocalInput = (iso) => {
  const d = iso ? new Date(iso) : new Date();
  const pad = (x) => String(x).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

// tiny router
const listeners = new Set();
export function navigate(to) {
  window.history.pushState({}, '', to);
  listeners.forEach((fn) => fn());
  window.scrollTo(0, 0);
}
export function useLocation() {
  const [loc, setLoc] = useState(window.location.pathname + window.location.search);
  useEffect(() => {
    const update = () => setLoc(window.location.pathname + window.location.search);
    listeners.add(update);
    window.addEventListener('popstate', update);
    return () => { listeners.delete(update); window.removeEventListener('popstate', update); };
  }, []);
  return loc;
}

export const DOC_TYPES = {
  receipt: { label: 'Phiếu nhập', short: 'Nhập hàng', path: '/nhap-hang', verb: 'Nhập hàng' },
  issue: { label: 'Phiếu xuất', short: 'Xuất kho', path: '/xuat-kho', verb: 'Xuất kho' },
  transfer: { label: 'Phiếu chuyển kho', short: 'Chuyển kho', path: '/chuyen-kho', verb: 'Chuyển kho' },
  count: { label: 'Phiếu kiểm kho', short: 'Kiểm kho', path: '/kiem-kho', verb: 'Kiểm kho' },
  supplier_return: { label: 'Phiếu trả hàng nhập', short: 'Trả hàng nhập', path: '/tra-hang-nhap', verb: 'Trả hàng nhập' },
};
export const STATUS = { draft: 'Phiếu tạm', completed: 'Hoàn thành', cancelled: 'Đã hủy' };

export async function downloadCsv(path, filename) {
  const out = await apiRaw(path);
  const url = URL.createObjectURL(new Blob([out.body], { type: 'text/csv;charset=utf-8' }));
  const a = Object.assign(document.createElement('a'), { href: url, download: filename });
  document.body.append(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
