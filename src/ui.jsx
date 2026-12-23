import React, { useEffect, useRef, useState } from 'react';
import { Icon } from './icons.jsx';
import { api, navigate, fmtQty, fmtMoney, normalize } from './lib.js';

export function Link({ to, children, className, ...rest }) {
  return <a href={to} className={className} {...rest} onClick={(e) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault(); navigate(to);
  }}>{children}</a>;
}

export function PageHead({ title, children, sub }) {
  return <div className="page-head">
    <div><h1>{title}</h1>{sub && <p className="muted">{sub}</p>}</div>
    {children && <div className="page-actions">{children}</div>}
  </div>;
}

export function Modal({ title, onClose, children, wide, footer }) {
  const ref = useRef(null);
  useEffect(() => {
    const prev = document.activeElement;
    ref.current?.focus();
    const onKey = (e) => {
      if (e.key === 'Escape') return onClose();
      if (e.key !== 'Tab') return undefined; // the focus stays inside the window
      const all = [...ref.current.querySelectorAll('a[href], button:not(:disabled), input:not(:disabled), select, textarea')]; const to = e.shiftKey ? all.at(-1) : all[0]; const edge = e.shiftKey ? all[0] : all.at(-1);
      if (to && (document.activeElement === edge || document.activeElement === ref.current && e.shiftKey || !ref.current.contains(document.activeElement))) { e.preventDefault(); to.focus(); }
      return undefined;
    };
    window.addEventListener('keydown', onKey);
    document.body.classList.add('modal-open');
    return () => { window.removeEventListener('keydown', onKey); document.body.classList.remove('modal-open'); prev?.focus?.(); };
  }, []);
  return <div className="overlay" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
    <div className={'modal' + (wide ? ' wide' : '')} role="dialog" aria-modal="true" aria-label={title} tabIndex={-1} ref={ref}>
      <div className="modal-head"><h2>{title}</h2><button className="icon-btn" aria-label="Đóng" onClick={onClose}><Icon name="close" /></button></div>
      <div className="modal-body">{children}</div>
      {footer && <div className="modal-foot">{footer}</div>}
    </div>
  </div>;
}

// The first cell of a table row that opens something, so that the keyboard can reach it too.
export const Open = ({ children }) => <button type="button" className="row-open">{children}</button>;

export function Badge({ tone = 'gray', children }) {
  return <span className={'badge ' + tone}>{children}</span>;
}
export const statusTone = { draft: 'amber', completed: 'green', cancelled: 'red' };

export function Empty({ children }) {
  return <div className="empty">{children}</div>;
}

export function Field({ label, children, hint, wide }) {
  return <label className={'field' + (wide ? ' wide' : '')}><span>{label}</span>{children}{hint && <small className="muted">{hint}</small>}</label>;
}

export function Search({ value, onChange, placeholder = 'Tìm kiếm…' }) {
  return <label className="search"><span className="sr-only">{placeholder}</span>
    <input type="search" value={value} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} />
  </label>;
}

export function Stat({ label, value, tone, onClick }) {
  const Tag = onClick ? 'button' : 'div';
  return <Tag className={'stat ' + (tone ?? '')} onClick={onClick}><span>{label}</span><strong>{value}</strong></Tag>;
}

export function MoneyInput({ value, onChange, ...rest }) {
  const [text, setText] = useState(value ? fmtMoney(value) : '');
  useEffect(() => { if (Number(text.replace(/\D/g, '')) !== value) setText(value ? fmtMoney(value) : ''); }, [value]);
  return <input inputMode="numeric" {...rest} value={text} onChange={(e) => {
    const n = Number(e.target.value.replace(/\D/g, '')) || 0;
    setText(n ? fmtMoney(n) : ''); onChange(n);
  }} />;
}

export function ItemPicker({ onPick, warehouseId, exclude = [] }) {
  const [q, setQ] = useState('');
  const [items, setItems] = useState([]);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const [all, setAll] = useState(null);
  useEffect(() => { api('/api/stock' + (warehouseId ? '?warehouse=' + warehouseId : '')).then(setAll).catch(() => setAll([])); }, [warehouseId]);
  useEffect(() => {
    if (!all) return;
    const k = normalize(q.trim());
    setItems(all.filter((i) => !exclude.includes(i.id) && (!k || normalize(i.code + ' ' + i.name).includes(k))).slice(0, 12));
    setActive(0);
  }, [q, all, exclude.join()]);
  const pick = (item) => { onPick(item); setQ(''); setOpen(false); };
  return <div className="picker">
    <input value={q} placeholder="Tìm hàng theo mã hoặc tên để thêm vào phiếu (F3)" aria-label="Thêm hàng vào phiếu" id="item-picker"
      onFocus={() => setOpen(true)} onBlur={() => setTimeout(() => setOpen(false), 150)}
      onChange={(e) => { setQ(e.target.value); setOpen(true); }}
      onKeyDown={(e) => {
        if (e.key === 'ArrowDown') { e.preventDefault(); setActive((a) => Math.min(a + 1, items.length - 1)); }
        if (e.key === 'ArrowUp') { e.preventDefault(); setActive((a) => Math.max(a - 1, 0)); }
        if (e.key === 'Enter' && items[active]) { e.preventDefault(); pick(items[active]); }
      }} />
    {open && items.length > 0 && <ul className="picker-list" role="listbox">
      {items.map((i, idx) => <li key={i.id} role="option" aria-selected={idx === active} className={idx === active ? 'active' : ''}
        onMouseDown={(e) => { e.preventDefault(); pick(i); }}>
        <span><b>{i.code}</b> {i.name}</span>
        <span className="muted">Tồn {fmtQty(i.qty)} {i.unit} · Vốn {fmtMoney(i.cost)}</span>
      </li>)}
    </ul>}
  </div>;
}

export function useToast() {
  const [toast, setToast] = useState(null);
  useEffect(() => { if (!toast) return undefined; const t = setTimeout(() => setToast(null), 3200); return () => clearTimeout(t); }, [toast]);
  return [toast && <div className={'toast ' + (toast.tone ?? '')} role="status">{toast.text}</div>, (text, tone) => setToast({ text, tone })];
}

// ---------- filters ----------
const pad = (n) => String(n).padStart(2, '0');
const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
export const DATE_PRESETS = [
  ['today', 'Hôm nay'], ['yesterday', 'Hôm qua'], ['7d', '7 ngày qua'], ['30d', '30 ngày qua'],
  ['month', 'Tháng này'], ['lastmonth', 'Tháng trước'], ['custom', 'Tùy chọn'],
];
// Returns [fromIso, toIso) for a daterange value { preset, from, to } (from/to as yyyy-mm-dd).
export function dateRange(v) {
  if (!v?.preset) return [];
  const t = new Date(); t.setHours(0, 0, 0, 0);
  const day = (n) => new Date(t.getTime() + n * 864e5);
  const map = {
    today: [t, day(1)], yesterday: [day(-1), t], '7d': [day(-6), day(1)], '30d': [day(-29), day(1)],
    month: [new Date(t.getFullYear(), t.getMonth(), 1), day(1)],
    lastmonth: [new Date(t.getFullYear(), t.getMonth() - 1, 1), new Date(t.getFullYear(), t.getMonth(), 1)],
    custom: [v.from ? new Date(v.from + 'T00:00') : null, v.to ? new Date(new Date(v.to + 'T00:00').getTime() + 864e5) : null],
  };
  return (map[v.preset] ?? []).map((d) => d?.toISOString());
}
const isSet = (f, v) => f.type === 'daterange' ? Boolean(v?.preset && (v.preset !== 'custom' || v.from || v.to)) : f.type === 'check' ? Boolean(v) : v !== undefined && v !== '';
function display(f, v) {
  if (f.type === 'check') return f.label;
  if (f.type === 'daterange') {
    if (v.preset !== 'custom') return DATE_PRESETS.find(([k]) => k === v.preset)?.[1];
    const fmt = (s) => s ? s.split('-').reverse().slice(0, 2).join('/') : '…';
    return `${fmt(v.from)} – ${fmt(v.to)}`;
  }
  return f.options.find(([k]) => k === v)?.[1] ?? v;
}

export function FilterBar({ q, onQ, placeholder = 'Tìm kiếm…', fields, values, onChange }) {
  const [open, setOpen] = useState(false);
  const ref = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const close = (e) => { if (!ref.current?.contains(e.target)) setOpen(false); };
    const esc = (e) => e.key === 'Escape' && setOpen(false);
    document.addEventListener('mousedown', close); window.addEventListener('keydown', esc);
    return () => { document.removeEventListener('mousedown', close); window.removeEventListener('keydown', esc); };
  }, [open]);
  const set = (key, v) => onChange({ ...values, [key]: v });
  const active = fields.filter((f) => isSet(f, values[f.key]));
  const clearAll = () => onChange(Object.fromEntries(fields.map((f) => [f.key, f.type === 'daterange' ? null : f.type === 'check' ? false : ''])));
  return <div className="filterbar" ref={ref}>
    <div className="searchbox">
      <input type="search" value={q} placeholder={placeholder} aria-label={placeholder} onChange={(e) => onQ(e.target.value)} />
      <button type="button" className={'filter-btn' + (active.length ? ' on' : '')} aria-expanded={open} aria-haspopup="dialog" onClick={() => setOpen(!open)}>
        <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><path d="M2 3h12l-4.6 5.4V13l-2.8 1V8.4z" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" /></svg>
        Bộ lọc{active.length > 0 && <span className="count">{active.length}</span>}
      </button>
      {open && <div className="filter-panel" role="dialog" aria-label="Bộ lọc">
        {fields.map((f) => <div key={f.key} className="filter-field">
          {f.type !== 'check' && <span className="filter-label">{f.label}</span>}
          {f.type === 'select' && <select value={values[f.key] ?? ''} onChange={(e) => set(f.key, e.target.value)}>
            <option value="">{f.all ?? 'Tất cả'}</option>{f.options.map(([k, l]) => <option key={k} value={k}>{l}</option>)}</select>}
          {f.type === 'segmented' && <div className="pills">
            {[['', f.all ?? 'Tất cả'], ...f.options].map(([k, l]) => <button type="button" key={k} aria-pressed={(values[f.key] ?? '') === k} onClick={() => set(f.key, k)}>{l}</button>)}</div>}
          {f.type === 'check' && <label className="check"><input type="checkbox" checked={Boolean(values[f.key])} onChange={(e) => set(f.key, e.target.checked)} /> {f.label}</label>}
          {f.type === 'daterange' && <>
            <div className="pills">{DATE_PRESETS.map(([k, l]) => <button type="button" key={k} aria-pressed={values[f.key]?.preset === k}
              onClick={() => set(f.key, values[f.key]?.preset === k ? null : { ...values[f.key], preset: k })}>{l}</button>)}</div>
            {values[f.key]?.preset === 'custom' && <div className="date-pair">
              <input type="date" aria-label="Từ ngày" value={values[f.key].from ?? ''} onChange={(e) => set(f.key, { ...values[f.key], from: e.target.value })} />
              <span>–</span>
              <input type="date" aria-label="Đến ngày" value={values[f.key].to ?? ''} onChange={(e) => set(f.key, { ...values[f.key], to: e.target.value })} />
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
      {active.map((f) => <span key={f.key} className="filter-chip">{f.type === 'check' ? '' : f.label + ': '}<b>{display(f, values[f.key])}</b>
        <button type="button" aria-label={'Bỏ lọc ' + f.label} onClick={() => set(f.key, f.type === 'daterange' ? null : f.type === 'check' ? false : '')}><Icon name="close" size={14} /></button></span>)}
      {active.length > 1 && <button type="button" className="linkish" onClick={clearAll}>Xóa tất cả</button>}
    </div>}
  </div>;
}
export { ymd };
