import { useCallback, useEffect, useState } from 'react';
import { send } from '#transport';

export class ApiError extends Error {
  constructor(message: string, readonly status: number) { super(message); }
}
/** The address of something to read, which remembers what comes back. Domains list theirs in their api.ts. */
export type Query<T> = string & { readonly __result?: T };

/** A manager's name and password (approve), or nothing when a shift was opened: added to the request that is sent again. */
export type Extra = Record<string, unknown>;
/** The app registers what to do when the server asks for a manager or for an open shift, and when the session has ended. */
export const hooks: { need: ((need: string, reason: string, again: boolean) => Promise<Extra | null>) | null; signedOut: (() => void) | null } = { need: null, signedOut: null };

export const uid = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join(''); // randomUUID is missing on plain http in a shop's own network
const wait = (ms: number) => new Promise<void>((done) => { setTimeout(done, ms); });

/** Every write carries a key, so a request that is sent again after a lost connection is saved once. */
export async function api<T>(path: string, method = 'GET', data?: object, { key = method === 'GET' ? '' : uid() } = {}): Promise<T> {
  let payload: Extra | undefined = data && { ...data };
  for (let tries = 0; ;) {
    const { status, body } = await send(path, method, payload, key);
    if (status === 0 && tries < 2) { tries += 1; await wait(tries * 1200); continue; }
    if (method !== 'GET') forget();
    if (status >= 200 && status < 300) { if (method !== 'GET' && LIVE.test(path)) refresh(); return body as T; }
    const { error = 'Có lỗi xảy ra.', need = '' } = (body ?? {}) as { error?: string; need?: string };
    if (status === 401 && path !== '/api/login') hooks.signedOut?.();
    if (need && hooks.need) {
      const more = await hooks.need(need, error, Boolean(payload?.approve));
      if (more) { payload = { ...data, ...more }; continue; }
    }
    throw new ApiError(error, status);
  }
}
export const read = <T>(query: Query<T>) => api<T>(query);
/** POST for something new, PUT when it has an id. */
export const save = <T>(path: string, id: string | undefined, data: object) => api<T>(id ? `${path}/${id}` : path, id ? 'PUT' : 'POST', data);
export const message = (error: unknown) => error instanceof Error ? error.message : 'Có lỗi xảy ra.';

export function withParams<T>(path: string, params: Record<string, string | number | undefined | null | false>): Query<T> {
  const used = Object.entries(params).filter((p): p is [string, string | number] => Boolean(p[1])).map(([k, v]) => [k, String(v)]);
  return used.length ? `${path}?${new URLSearchParams(used)}` : path;
}

// Lists and overviews seen before show at once while the fresh copy loads. Single documents always load first, because forms start from them.
const kept = new Map<string, unknown>(); let version = 0;
const keeps = (path: string) => /^\/api\/(sales\/(overview|stock)|garage\/overview|(crm|hr)\/[\w-]+|(?!search)[\w-]+)(\?|$)/.test(path);
const forget = () => { kept.clear(); version += 1; };

// Every open list, board and sheet of the CRM and of the staff pages reads the same few tables, so one saved change refreshes them all, quietly and in place.
const LIVE = /^\/api\/(crm|hr|import)\//; const watchers = new Set<() => void>();
export const refresh = () => watchers.forEach((fn) => fn());

export function useApi<T>(query: Query<T> | null, deps: readonly unknown[] = []) {
  const [state, setState] = useState<{ data: T | null; error: string }>(() => ({ data: (kept.get(query ?? '') as T | undefined) ?? null, error: '' }));
  const [tick, setTick] = useState(0);
  useEffect(() => {
    if (!query) return undefined;
    let live = true; const asked = version;
    if (kept.has(query)) setState({ data: kept.get(query) as T, error: '' });
    read(query).then((data) => {
      if (keeps(query) && asked === version) { if (kept.size > 60) kept.clear(); kept.set(query, data); }
      if (live) setState({ data, error: '' });
    }).catch((e: unknown) => live && setState((s) => ({ data: s.data, error: message(e) })));
    return () => { live = false; };
  }, [query, tick, ...deps]);
  const reload = useCallback(() => setTick((t) => t + 1), []);
  useEffect(() => { if (!query || !LIVE.test(query)) return undefined; watchers.add(reload); return () => { watchers.delete(reload); }; }, [query]);
  return { ...state, reload };
}

export async function download(query: Query<string>, filename: string) {
  const text = await read(query);
  // Reading a reply as text drops the mark that tells Excel the file is UTF-8, so it is put back.
  const url = URL.createObjectURL(new Blob([text.startsWith('﻿') ? '' : '﻿', text], { type: 'text/csv;charset=utf-8' }));
  const a = Object.assign(document.createElement('a'), { href: url, download: filename });
  document.body.append(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
