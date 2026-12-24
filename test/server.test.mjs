import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { scryptSync } from 'node:crypto';
import { createServer } from 'node:http';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const freePort = () => new Promise((resolve) => { const s = createServer().listen(0, '127.0.0.1', () => { const { port } = s.address(); s.close(() => resolve(port)); }); });
async function serve(t, env = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'kho-')); const port = await freePort();
  const child = spawn(process.execPath, ['server.mjs'], { cwd: new URL('..', import.meta.url), env: { ...process.env, PORT: port, HOST: '127.0.0.1', KHO_DB: join(dir, 'a.sqlite'), ...env }, stdio: ['ignore', 'pipe', 'ignore'] });
  t.after(async () => { const gone = new Promise((r) => { child.once('exit', r); }); child.kill(); await gone; rmSync(dir, { recursive: true }); });
  await new Promise((resolve, reject) => { child.stdout.once('data', resolve); child.once('exit', () => reject(Error('server did not start'))); });
  return async (method, path, body, headers = {}) => { const r = await fetch(`http://127.0.0.1:${port}${path}`, { method, headers: { 'content-type': 'application/json', ...headers }, ...(body && { body: JSON.stringify(body) }) }); return { status: r.status, cookie: r.headers.get('set-cookie'), body: await r.json().catch(() => null) }; };
}

test('with a password: sign in over http and https, wrong tries are slowed down', async (t) => {
  const call = await serve(t, { KHO_PASSWORD_VERIFIER: 'abcd:' + scryptSync('dung-roi', 'abcd', 32).toString('hex'), KHO_DEMO: '0' });
  assert.equal((await call('GET', '/api/stock')).status, 401); assert.equal((await call('GET', '/api/config')).body.auth.signedIn, false);
  const plain = await call('POST', '/api/login', { password: 'dung-roi' }); assert.equal(plain.status, 200); assert.doesNotMatch(plain.cookie, /Secure/); assert.match(plain.cookie, /HttpOnly/);
  assert.match((await call('POST', '/api/login', { password: 'dung-roi' }, { 'x-forwarded-proto': 'https' })).cookie, /Secure/);
  const cookie = plain.cookie.split(';')[0]; assert.equal((await call('GET', '/api/stock', null, { cookie })).status, 200);
  assert.equal((await call('POST', '/api/demo/reset', {}, { cookie })).status, 404);
  for (let i = 0; i < 5; i++) assert.equal((await call('POST', '/api/login', { password: 'sai' })).status, 401);
  assert.equal((await call('POST', '/api/login', { password: 'dung-roi' })).status, 429);
});
test('writes from another site are refused, broken requests get an answer', async (t) => {
  const call = await serve(t);
  for (const origin of ['null', 'http://evil.example']) assert.equal((await call('POST', '/api/warehouses', { name: 'x' }, { origin })).status, 403);
  assert.equal((await call('POST', '/api/warehouses', { name: 'Kho mới' })).status, 201); assert.equal((await call('POST', '/api/warehouses', { name: 'x', code: 'K01' })).status, 400); assert.equal((await call('GET', '/api/none')).status, 404);
});
