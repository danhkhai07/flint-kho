import { useEffect, useState } from 'react';
import { useApi } from '../../shared/api';
import { fmtMoney, fmtQty, normalize } from '../../shared/format';
import type { StockRow } from '../../shared/types.gen';
import { stock } from './api';

export function ItemPicker({ onPick, warehouseId, exclude }: { onPick: (item: StockRow) => void; warehouseId: string; exclude: string[] }) {
  const [q, setQ] = useState('');
  const [items, setItems] = useState<StockRow[]>([]);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const { data: all } = useApi(stock({ warehouse: warehouseId }));
  useEffect(() => {
    if (!all) return;
    const k = normalize(q.trim());
    setItems(all.filter((i) => !exclude.includes(i.id) && (!k || normalize(i.code + ' ' + i.name).includes(k))).slice(0, 12));
    setActive(0);
  }, [q, all, exclude.join()]);
  const pick = (item: StockRow) => { onPick(item); setQ(''); setOpen(false); };
  return <div className="picker">
    <input value={q} placeholder="Tìm hàng theo mã hoặc tên để thêm vào phiếu (F3)" aria-label="Thêm hàng vào phiếu" id="item-picker"
      onFocus={() => setOpen(true)} onBlur={() => setTimeout(() => setOpen(false), 150)}
      onChange={(e) => { setQ(e.target.value); setOpen(true); }}
      onKeyDown={(e) => {
        if (e.key === 'ArrowDown') { e.preventDefault(); setActive((a) => Math.min(a + 1, items.length - 1)); }
        if (e.key === 'ArrowUp') { e.preventDefault(); setActive((a) => Math.max(a - 1, 0)); }
        const chosen = items[active]; if (e.key === 'Enter' && chosen) { e.preventDefault(); pick(chosen); }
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
