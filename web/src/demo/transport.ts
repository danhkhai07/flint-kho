// The demo runs the same Go program as the server, compiled to WebAssembly, on SQLite in the browser.
// Each visitor has their own copy of the sample data, kept on their device.
import initSqlJs, { type Database, type SqlValue, type Statement } from 'sql.js';
import sqlUrl from 'sql.js/dist/sql-wasm.wasm?url';
import flintUrl from './flint.wasm?url';
import './wasm_exec.js';
import { demoRole } from '../shared/session';
import { BASE } from '../shared/site';
import type { Reply } from '../shared/transport';

interface GoRuntime { importObject: WebAssembly.Imports; run(instance: WebAssembly.Instance): Promise<void> }
/** What the Go program needs of the database. Rows travel as one text, because each value handed over by itself costs time. */
interface Bridge { script(sql: string): number; change(sql: string, args: SqlValue[]): number; rows(sql: string, args: SqlValue[]): string }
interface Program { error?: string; handle(method: string, path: string, body: string, key: string, role: string): { status: number; type: string; body: string } }
declare global {
  var Go: new () => GoRuntime;
  var flintOpen: (db: Bridge, config: string, seed: string) => Program;
}

function idb<T>(store: string, mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open(store, 1);
    open.onupgradeneeded = () => open.result.createObjectStore('db');
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const tx = open.result.transaction('db', mode);
      const req = fn(tx.objectStore('db'));
      tx.oncomplete = () => { open.result.close(); resolve(req.result); };
      tx.onerror = () => reject(tx.error);
    };
  });
}

async function text(path: string) {
  const res = await fetch(BASE + path);
  if (!res.ok) throw Error(`${path}: ${res.status}`);
  return res.text();
}

/** Statements are prepared once and used again; forget() is for when the database closes them. */
function bridge(db: Database) {
  const known = new Map<string, Statement>();
  const prepared = (sql: string) => { let st = known.get(sql); if (!st) known.set(sql, st = db.prepare(sql)); return st; };
  return { forget: () => known.clear(), program: {
    script: (sql) => { db.exec(sql); return db.getRowsModified(); },
    change: (sql, args) => { prepared(sql).run(args); return db.getRowsModified(); },
    rows(sql, args) {
      const st = prepared(sql); const values: SqlValue[][] = [];
      try { st.bind(args); while (st.step()) values.push(st.get()); return JSON.stringify({ columns: st.getColumnNames(), values }); } finally { st.reset(); }
    } } satisfies Bridge };
}

const STORES: Record<string, string> = { kho: 'flint-kho:', banhang: 'flint-ban-hang:v4:', crm: 'flint-crm:v2:', gara: 'flint-gara:v3:' };

async function boot() {
  const go = new Go();
  const [SQL, wasm, config, seed] = await Promise.all([
    initSqlJs({ locateFile: () => sqlUrl }), WebAssembly.instantiateStreaming(fetch(flintUrl), go.importObject), text('/demo-config.json'), text('/demo-seed.json')]);
  void go.run(wasm.instance); // stays running, waiting for calls
  const { modules, brand } = JSON.parse(config) as { modules: string[]; brand: { name: string } };
  const store = (STORES[modules[0] ?? ''] ?? 'flint:') + brand.name; // a new number gives visitors the new sample data
  const saved = await idb<Uint8Array | undefined>(store, 'readonly', (s) => s.get('main')).catch(() => undefined);
  const open = (data?: Uint8Array) => {
    const db = new SQL.Database(data);
    db.exec('PRAGMA foreign_keys=ON');
    const { program, forget } = bridge(db);
    return { db, forget, program: flintOpen(program, config, seed) };
  };
  let { db, forget, program } = open(saved && new Uint8Array(saved));
  if (program.error && saved) { console.error(program.error); ({ db, forget, program } = open()); } // unreadable old data: start again
  if (program.error) throw Error(program.error);
  const persist = async () => {
    const copy = db.export(); forget();
    db.exec('PRAGMA foreign_keys=ON'); // export() reopens the database, which forgets this and every statement
    await idb(store, 'readwrite', (s) => s.put(copy, 'main')).catch(() => undefined); // private windows may refuse
  };
  await persist();
  return { program, persist };
}

let ready: ReturnType<typeof boot> | undefined;
// The garage in one tab and its booking page in another share the stored copy: when one saves, the others read it again.
const tabs = 'BroadcastChannel' in window ? new BroadcastChannel('flint-demo' + BASE) : null;
if (tabs) tabs.onmessage = () => { ready = undefined; window.dispatchEvent(new Event('flint-changed')); };
let last: Promise<void> = Promise.resolve();

export async function send(path: string, method: string, data: unknown, key: string): Promise<Reply> {
  try {
    const { program, persist } = await (ready ??= boot());
    const out = program.handle(method, path, data === undefined ? '' : JSON.stringify(data), key, demoRole());
    if (method !== 'GET') await (last = last.then(persist).then(() => tabs?.postMessage('saved'))); // one save at a time, the newest copy last
    return { status: out.status, body: out.type.includes('json') ? JSON.parse(out.body) : out.body };
  } catch (error) {
    console.error(error);
    return { status: 500, body: { error: 'Có lỗi xảy ra, hãy tải lại trang.' } };
  }
}
