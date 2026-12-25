import { lazy, Suspense, type ComponentType } from 'react';
import { createRoot } from 'react-dom/client';
import { appConfig } from '../domains/access/api';
import { message, read } from '../shared/api';
import Safe from '../shared/Safe';
import { BASE } from '../shared/site';
import type { App } from '../shared/types.gen';

type Shell = ComponentType<{ first: App }>;
// The first name in "modules" of config.json picks the product. Only its own pages and styles are loaded.
const PRODUCTS: Record<string, () => Promise<{ default: Shell }>> = {
  kho: () => import('../products/kho/Shell'),
};

const root = createRoot(document.getElementById('root')!);
const waiting = <p className="empty">Đang mở…</p>;
const installable = () => { if (import.meta.env.PROD && 'serviceWorker' in navigator) navigator.serviceWorker.register(BASE + '/sw.js').catch(() => undefined); };
async function open() {
  try {
    const first = await read(appConfig);
    installable();
    const load = PRODUCTS[first.modules[0] ?? ''];
    if (!load) throw Error('Cấu hình chưa chọn sản phẩm nào có giao diện.');
    const Shell = lazy(load);
    root.render(<Safe><Suspense fallback={waiting}><Shell first={first} /></Suspense></Safe>);
  } catch (error) {
    root.render(<div className="empty crash" role="alert"><p>{message(error)}</p><div><button className="button primary" onClick={() => window.location.reload()}>Thử lại</button></div></div>);
  }
}
void open();
