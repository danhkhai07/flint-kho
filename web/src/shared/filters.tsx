import { useEffect, useRef, useState } from 'react';
import { Icon } from './icons';

export type Choice = [value: string, label: string];
export interface DateRange { preset: string; from?: string; to?: string } // from and to as yyyy-mm-dd
type FilterValue = string | DateRange | null;
type FilterField = { key: string; label: string } & ({ type: 'daterange' } | { type: 'select' | 'segmented'; options: Choice[]; all?: string });
const empty = (f: FilterField) => f.type === 'daterange' ? null : '';

export const DATE_PRESETS: Choice[] = [
  ['today', 'Hôm nay'], ['yesterday', 'Hôm qua'], ['7d', '7 ngày qua'], ['30d', '30 ngày qua'],
  ['month', 'Tháng này'], ['lastmonth', 'Tháng trước'], ['custom', 'Tùy chọn'],
];
// Returns [fromIso, toIso) for a daterange value { preset, from, to } (from/to as yyyy-mm-dd).
export function dateRange(v: DateRange | null): [from?: string, to?: string] {
  if (!v?.preset) return [];
  const t = new Date(); t.setHours(0, 0, 0, 0);
  const day = (n: number) => new Date(t.getTime() + n * 864e5);
  const map: Record<string, [Date | null, Date | null]> = {
    today: [t, day(1)], yesterday: [day(-1), t], '7d': [day(-6), day(1)], '30d': [day(-29), day(1)],
    month: [new Date(t.getFullYear(), t.getMonth(), 1), day(1)],
    lastmonth: [new Date(t.getFullYear(), t.getMonth() - 1, 1), new Date(t.getFullYear(), t.getMonth(), 1)],
    custom: [v.from ? new Date(v.from + 'T00:00') : null, v.to ? new Date(new Date(v.to + 'T00:00').getTime() + 864e5) : null],
  };
  const [from, to] = map[v.preset] ?? [null, null];
  return [from?.toISOString(), to?.toISOString()];
}
const asRange = (v: FilterValue | undefined) => typeof v === 'object' ? v : null;
const isSet = (v: FilterValue | undefined) => typeof v === 'object' ? Boolean(v?.preset && (v.preset !== 'custom' || v.from || v.to)) : Boolean(v);
function display(f: FilterField, value: FilterValue | undefined) {
  if (f.type === 'daterange') {
    const v = asRange(value); if (!v) return '';
    if (v.preset !== 'custom') return DATE_PRESETS.find(([k]) => k === v.preset)?.[1];
    const fmt = (s?: string) => s ? s.split('-').reverse().slice(0, 2).join('/') : '…';
    return `${fmt(v.from)} – ${fmt(v.to)}`;
  }
  return f.options.find(([k]) => k === value)?.[1] ?? String(value);
}

export function FilterBar<V extends Record<string, FilterValue>>({ q, onQ, placeholder = 'Tìm kiếm…', fields, values, onChange }: {
  q: string; onQ: (q: string) => void; placeholder?: string; fields: (FilterField & { key: keyof V & string })[]; values: V; onChange: (values: V) => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return undefined;
    const close = (e: MouseEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('mousedown', close); window.addEventListener('keydown', esc);
    return () => { document.removeEventListener('mousedown', close); window.removeEventListener('keydown', esc); };
  }, [open]);
  const set = (key: string, v: FilterValue) => onChange({ ...values, [key]: v });
  const active = fields.filter((f) => isSet(values[f.key]));
  const clearAll = () => onChange({ ...values, ...Object.fromEntries(fields.map((f) => [f.key, empty(f)])) });
  return <div className="filterbar" ref={ref}>
    <div className="searchbox">
      <input type="search" value={q} placeholder={placeholder} aria-label={placeholder} onChange={(e) => onQ(e.target.value)} />
      <button type="button" className={'filter-btn' + (active.length ? ' on' : '')} aria-expanded={open} aria-haspopup="dialog" onClick={() => setOpen(!open)}>
        <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M2 3h12l-4.6 5.4V13l-2.8 1V8.4z" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" /></svg>
        Bộ lọc{active.length > 0 && <span className="count">{active.length}</span>}
      </button>
      {open && <div className="filter-panel" role="dialog" aria-label="Bộ lọc">
        {fields.map((f) => <div key={f.key} className="filter-field">
          <span className="filter-label">{f.label}</span>
          {f.type === 'select' && <select value={String(values[f.key] ?? '')} onChange={(e) => set(f.key, e.target.value)}>
            <option value="">{f.all ?? 'Tất cả'}</option>{f.options.map(([k, l]) => <option key={k} value={k}>{l}</option>)}</select>}
          {f.type === 'segmented' && <div className="pills">
            {([['', f.all ?? 'Tất cả'], ...f.options] as Choice[]).map(([k, l]) => <button type="button" key={k} aria-pressed={(values[f.key] ?? '') === k} onClick={() => set(f.key, k)}>{l}</button>)}</div>}
          {f.type === 'daterange' && <>
            <div className="pills">{DATE_PRESETS.map(([k, l]) => <button type="button" key={k} aria-pressed={asRange(values[f.key])?.preset === k}
              onClick={() => set(f.key, asRange(values[f.key])?.preset === k ? null : { ...asRange(values[f.key]), preset: k })}>{l}</button>)}</div>
            {asRange(values[f.key])?.preset === 'custom' && <div className="date-pair">
              <input type="date" aria-label="Từ ngày" value={asRange(values[f.key])?.from ?? ''} onChange={(e) => set(f.key, { preset: 'custom', ...asRange(values[f.key]), from: e.target.value })} />
              <span>–</span>
              <input type="date" aria-label="Đến ngày" value={asRange(values[f.key])?.to ?? ''} onChange={(e) => set(f.key, { preset: 'custom', ...asRange(values[f.key]), to: e.target.value })} />
            </div>}
          </>}
        </div>)}
        <div className="filter-foot">
          <button type="button" className="button" disabled={!active.length} onClick={clearAll}>Xóa bộ lọc</button>
          <button type="button" className="button primary" onClick={() => setOpen(false)}>Xong</button>
        </div>
      </div>}
    </div>
    {active.length > 0 && <div className="filter-chips">
      {active.map((f) => <span key={f.key} className="filter-chip">{f.label}: <b>{display(f, values[f.key])}</b>
        <button type="button" aria-label={'Bỏ lọc ' + f.label} onClick={() => set(f.key, empty(f))}><Icon name="close" size={14} /></button></span>)}
      {active.length > 1 && <button type="button" className="linkish" onClick={clearAll}>Xóa tất cả</button>}
    </div>}
  </div>;
}
