import type { App } from './types.gen';

let moneyDecimals = 0;
let qtyDecimals = 2;
export function setFormats(config: App) { moneyDecimals = config.currency.decimals; qtyDecimals = config.quantityDecimals; }

type Maybe<T> = T | null | undefined;
export const fmtMoney = (n: Maybe<number>) => (n ?? 0).toLocaleString('vi-VN', { maximumFractionDigits: moneyDecimals });
export const fmtQty = (n: Maybe<number>) => (n ?? 0).toLocaleString('vi-VN', { maximumFractionDigits: qtyDecimals });
export const qtyStep = () => (qtyDecimals ? 1 / 10 ** qtyDecimals : 1);
export const fmtDate = (iso: Maybe<string>) => iso ? new Date(iso).toLocaleDateString('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric' }) : '';
export const fmtDateTime = (iso: Maybe<string>) => iso ? new Date(iso).toLocaleString('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }) : '';
export const normalize = (v: Maybe<string>) => (v ?? '').toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').replaceAll('đ', 'd');
const pad = (x: number) => String(x).padStart(2, '0');
export function toLocalInput(iso?: string) {
  const d = iso ? new Date(iso) : new Date();
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
/** 2026-12-24 -> 24/12/2026, for days that have no time. */
export const fmtDay = (day: Maybe<string>) => day ? day.split('-').reverse().join('/') : '';

/** 1250000 -> "Một triệu hai trăm năm mươi nghìn đồng" (for printed receipts) */
export function moneyWords(n: number) {
  const digits = ['không', 'một', 'hai', 'ba', 'bốn', 'năm', 'sáu', 'bảy', 'tám', 'chín'];
  const d = (i: number) => digits[i] ?? '';
  const triple = (v: number, full: boolean) => {
    const h = Math.floor(v / 100); const t = Math.floor(v / 10) % 10; const u = v % 10; const out: string[] = [];
    if (h || full) out.push(d(h), 'trăm');
    if (t > 1) out.push(d(t), 'mươi'); else if (t === 1) out.push('mười'); else if (u && (h || full)) out.push('lẻ');
    if (u) out.push(u === 1 && t > 1 ? 'mốt' : u === 5 && t ? 'lăm' : d(u));
    return out;
  };
  const say = (v: number): string[] => {
    const out: string[] = [];
    const billions = Math.floor(v / 1e9); if (billions) out.push(...say(billions), 'tỷ');
    for (const [unit, name] of [[1e6, 'triệu'], [1e3, 'nghìn'], [1, '']] as const) {
      const part = Math.floor(v / unit) % 1000;
      if (part) out.push(...triple(part, out.length > 0), name);
    }
    return out;
  };
  const text = (n ? say(Math.round(n)) : ['không']).filter(Boolean).join(' ');
  return text.charAt(0).toUpperCase() + text.slice(1) + ' đồng';
}
