import { useEffect, useRef, useState, type InputHTMLAttributes, type ReactNode } from 'react';
import { fmtMoney } from './format';
import { Icon } from './icons';
import type { App } from './types.gen';

export function PageHead({ title, children, sub }: { title: string; children?: ReactNode; sub?: string }) {
  return <div className="page-head">
    <div><h1>{title}</h1>{sub && <p className="muted">{sub}</p>}</div>
    {children && <div className="page-actions">{children}</div>}
  </div>;
}

export function Modal({ title, onClose, children, wide, footer }: { title: string; onClose: () => void; children: ReactNode; wide?: boolean; footer?: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const prev = document.activeElement; const box = ref.current!;
    box.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') return onClose();
      if (e.key !== 'Tab') return undefined; // the focus stays inside the window
      const all = [...box.querySelectorAll<HTMLElement>('a[href], button:not(:disabled), input:not(:disabled), select, textarea')]; const to = e.shiftKey ? all.at(-1) : all[0]; const edge = e.shiftKey ? all[0] : all.at(-1);
      if (to && (document.activeElement === edge || document.activeElement === box && e.shiftKey || !box.contains(document.activeElement))) { e.preventDefault(); to.focus(); }
      return undefined;
    };
    window.addEventListener('keydown', onKey);
    document.body.classList.add('modal-open');
    return () => { window.removeEventListener('keydown', onKey); document.body.classList.remove('modal-open'); if (prev instanceof HTMLElement) prev.focus(); };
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
export const Open = ({ children }: { children: ReactNode }) => <button type="button" className="row-open">{children}</button>;

export function Badge({ tone = 'gray', children }: { tone?: 'gray' | 'amber' | 'green' | 'red'; children: ReactNode }) {
  return <span className={'badge ' + tone}>{children}</span>;
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>;
}

export function Field({ label, children, hint, wide }: { label: string; children: ReactNode; hint?: ReactNode; wide?: boolean }) {
  return <label className={'field' + (wide ? ' wide' : '')}><span>{label}</span>{children}{hint && <small className="muted">{hint}</small>}</label>;
}

export function Stat({ label, value, tone, onClick }: { label: string; value: ReactNode; tone?: string; onClick?: () => void }) {
  const Tag = onClick ? 'button' : 'div';
  return <Tag className={'stat ' + (tone ?? '')} onClick={onClick}><span>{label}</span><strong>{value}</strong></Tag>;
}

export function MoneyInput({ value, onChange, ...rest }: { value: number; onChange: (v: number) => void } & Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'>) {
  const [text, setText] = useState(value ? fmtMoney(value) : '');
  useEffect(() => { if (Number(text.replace(/\D/g, '')) !== value) setText(value ? fmtMoney(value) : ''); }, [value]);
  return <input inputMode="numeric" {...rest} value={text} onChange={(e) => {
    const n = Number(e.target.value.replace(/\D/g, '')) || 0;
    setText(n ? fmtMoney(n) : ''); onChange(n);
  }} />;
}

export type Toast = (text: string, tone?: 'error') => void;
export interface PageProps { config: App; toast: Toast }
export function useToast(): [ReactNode, Toast] {
  const [toast, setToast] = useState<{ text: string; tone?: string } | null>(null);
  useEffect(() => { if (!toast) return undefined; const t = setTimeout(() => setToast(null), 3200); return () => clearTimeout(t); }, [toast]);
  return [toast && <div className={'toast ' + (toast.tone ?? '')} role="status">{toast.text}</div>, (text, tone) => setToast({ text, tone })];
}
