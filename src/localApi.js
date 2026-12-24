// Static build (Cloudflare Pages…): runs the same engine in the browser on SQLite WASM.
// Each visitor gets their own copy of the demo data, kept in IndexedDB on their device.
import initSqlJs from 'sql.js';
import wasmUrl from 'sql.js/dist/sql-wasm.wasm?url';
import config from '../kho.config.json';
import seed from '../seed/demo.json';
import { createEngine, HttpError } from '../engine.js';

const STORE = 'flint-kho:' + config.brand.name;

function idb(mode, fn) {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(STORE, 1);
    open.onupgradeneeded = () => open.result.createObjectStore('db');
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const tx = open.result.transaction('db', mode);
      const req = fn(tx.objectStore('db'));
      tx.oncomplete = () => resolve(req?.result);
      tx.onerror = () => reject(tx.error);
    };
  });
}

// node:sqlite-like facade over sql.js
function wrap(raw) {
  const prepare = (sql) => ({
    get(...args) { const st = raw.prepare(sql); try { st.bind(args); return st.step() ? st.getAsObject() : undefined; } finally { st.free(); } },
    all(...args) { const st = raw.prepare(sql); const rows = []; try { st.bind(args); while (st.step()) rows.push(st.getAsObject()); return rows; } finally { st.free(); } },
    run(...args) { raw.run(sql, args.map((a) => a === undefined ? null : a)); return { changes: raw.getRowsModified() }; },
  });
  return { exec: (sql) => raw.exec(sql), prepare };
}

let ready; let last = Promise.resolve();
function boot() {
  ready ??= (async () => {
    const SQL = await initSqlJs({ locateFile: () => wasmUrl });
    const saved = await idb('readonly', (s) => s.get('main')).catch(() => null);
    const raw = saved ? new SQL.Database(new Uint8Array(saved)) : new SQL.Database();
    const engine = createEngine({ db: wrap(raw), config, seed, demoEnabled: Boolean(config.demo?.enabled) });
    const persist = () => idb('readwrite', (s) => s.put(raw.export(), 'main')).catch(() => {});
    if (!saved) await persist();
    return { engine, persist };
  })();
  return ready;
}

export async function localCall(url, method = 'GET', data) {
  const { pathname, searchParams } = new URL(url, 'http://local');
  if (pathname === '/api/config') return { status: 200, body: { ...config, demo: { enabled: Boolean(config.demo?.enabled), local: true }, auth: { enabled: false, signedIn: true } } };
  const { engine, persist } = await boot();
  try {
    const out = engine.handle(method, pathname, searchParams, data ?? {});
    if (method !== 'GET') await (last = last.then(persist)); // one save at a time, the newest copy last
    return out;
  } catch (error) {
    if (error instanceof HttpError) return { status: error.status, body: { error: error.message } };
    console.error(error);
    return { status: 500, body: { error: 'Có lỗi xảy ra, hãy thử lại.' } };
  }
}
