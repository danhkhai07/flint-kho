import { useLayoutEffect, useSyncExternalStore, type AnchorHTMLAttributes } from 'react';
import { BASE } from './site';

const listeners = new Set<() => void>();
const here = () => (window.location.pathname.slice(BASE.length) || '/') + window.location.search;
/** Changes the address without a new page in the history; navigateSoft then shows what it names. */
export const replaceUrl = (to: string) => window.history.replaceState({}, '', BASE + to);
export const navigateSoft = () => listeners.forEach((fn) => fn());
export function navigate(to: string) {
  window.history.pushState({}, '', BASE + to);
  navigateSoft();
  window.scrollTo(0, 0);
}
function listen(update: () => void) {
  listeners.add(update); window.addEventListener('popstate', update);
  return () => { listeners.delete(update); window.removeEventListener('popstate', update); };
}
/** The address inside the app, also when it changed before the page was listening. */
export const useLocation = () => useSyncExternalStore(listen, here);
export const useParam = (name: string) => new URLSearchParams(useLocation().split('?')[1]).get(name);
/** Shows another address when it is drawn. */
export function Redirect({ to }: { to: string }) { useLayoutEffect(() => { replaceUrl(to); navigateSoft(); }, []); return null; }

export function Link({ to, children, ...rest }: { to: string } & AnchorHTMLAttributes<HTMLAnchorElement>) {
  return <a href={BASE + to} {...rest} onClick={(e) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault(); navigate(to);
  }}>{children}</a>;
}
