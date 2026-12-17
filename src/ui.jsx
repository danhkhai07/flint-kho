import React, { useEffect, useRef, useState } from 'react';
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
    const onKey = (e) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    document.body.classList.add('modal-open');
    return () => { window.removeEventListener('keydown', onKey); document.body.classList.remove('modal-open'); prev?.focus?.(); };
  }, []);
  return <div className="overlay" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
    <div className={'modal' + (wide ? ' wide' : '')} role="dialog" aria-modal="true" aria-label={title} tabIndex={-1} ref={ref}>
      <div className="modal-head"><h2>{title}</h2><button className="icon-btn" aria-label="Đóng" onClick={onClose}>✕</button></div>
      <div className="modal-body">{children}</div>
      {footer && <div className="modal-foot">{footer}</div>}
    </div>
  </div>;
}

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
