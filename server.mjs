// Flint Kho: one-file API + static server. Node >= 22 (node:sqlite), no runtime dependencies.
import { createServer } from 'node:http';
import { readFileSync, existsSync, readdirSync } from 'node:fs';
import { createHash, randomBytes, scryptSync, timingSafeEqual } from 'node:crypto';
import { createEngine, HttpError } from './engine.js';
import { DatabaseSync } from 'node:sqlite';

const root = new URL('./', import.meta.url);
const config = JSON.parse(readFileSync(new URL(process.env.KHO_CONFIG ?? 'kho.config.json', root)));
const [salt, verifier] = (process.env.KHO_PASSWORD_VERIFIER ?? '').split(':');
const authEnabled = Boolean(salt && verifier);
const demoEnabled = Boolean(config.demo?.enabled) && process.env.KHO_DEMO !== '0';

const db = new DatabaseSync(process.env.KHO_DB ?? 'kho.sqlite');
const seed = config.demo?.seed ? JSON.parse(readFileSync(new URL(config.demo.seed, root))) : null;
const engine = createEngine({ db, config, seed, demoEnabled });
const { one, run } = engine;

// ---------- http ----------
const cookieName = 'flint_kho';
// People on plain http in a shop's own network must be able to sign in too: Secure only where the page came over https.
const isHttps = (req) => Boolean(req.socket.encrypted) || String(req.headers['x-forwarded-proto'] ?? '').split(',')[0].trim() === 'https';
const failures = { n: 0, until: 0 }; // one shared password, so wrong tries slow down everyone's next try
const digest = (t) => createHash('sha256').update(t).digest('hex');
function signedIn(req) {
  if (!authEnabled) return true;
  const token = (req.headers.cookie ?? '').split(';').map((p) => p.trim()).find((p) => p.startsWith(cookieName + '='))?.slice(cookieName.length + 1);
  return Boolean(token && one('SELECT 1 FROM sessions WHERE digest=? AND expires>?', digest(token), Date.now()));
}

function reply(res, status, body, type = 'application/json; charset=utf-8') {
  res.writeHead(status, { 'Content-Type': type });
  res.end(typeof body === 'string' || Buffer.isBuffer(body) ? body : JSON.stringify(body));
}
async function readBody(req) {
  const chunks = []; let size = 0;
  for await (const c of req) { size += c.length; if (size > 512_000) throw new HttpError(413, 'Nội dung quá lớn.'); chunks.push(c); }
  if (!size) return {};
  try { const v = JSON.parse(Buffer.concat(chunks)); if (v && typeof v === 'object' && !Array.isArray(v)) return v; } catch { /* fallthrough */ }
  throw new HttpError(400, 'Dữ liệu gửi lên không hợp lệ.');
}

async function api(req, res, path, params) {
  const method = req.method;
  if (path === '/api/config' && method === 'GET') {
    return reply(res, 200, { ...config, demo: { enabled: demoEnabled }, auth: { enabled: authEnabled, signedIn: signedIn(req) } });
  }
  if (path === '/api/login' && method === 'POST') {
    const { password } = await readBody(req);
    if (!authEnabled) return reply(res, 200, { ok: true });
    const wait = failures.until - Date.now();
    if (wait > 0) throw new HttpError(429, `Sai nhiều lần, thử lại sau ${Math.ceil(wait / 1000)} giây.`);
    const ok = typeof password === 'string' && password.length < 512 && timingSafeEqual(scryptSync(password, salt, 32), Buffer.from(verifier, 'hex'));
    if (!ok) {
      failures.n += 1; if (failures.n >= 5) failures.until = Date.now() + Math.min(60, 2 ** (failures.n - 5)) * 1000;
      throw new HttpError(401, 'Mật khẩu không đúng.');
    }
    failures.n = 0; failures.until = 0; run('DELETE FROM sessions WHERE expires<?', Date.now());
    const token = randomBytes(32).toString('hex');
    run('INSERT INTO sessions VALUES (?,?)', digest(token), Date.now() + 7 * 864e5);
    res.setHeader('Set-Cookie', `${cookieName}=${token}; Path=/; Max-Age=604800; HttpOnly; SameSite=Lax${isHttps(req) ? '; Secure' : ''}`);
    return reply(res, 200, { ok: true });
  }
  if (!signedIn(req)) throw new HttpError(401, 'Đăng nhập để tiếp tục.');
  if (method !== 'GET') {
    const origin = req.headers.origin;
    if (origin && (origin === 'null' || new URL(origin).host !== req.headers.host)) throw new HttpError(403, 'Yêu cầu không hợp lệ.');
  }
  const body = ['POST', 'PUT'].includes(method) ? await readBody(req) : null;
  const out = engine.handle(method, path, params, body);
  if (out.type?.startsWith('text/csv')) res.setHeader('Content-Disposition', 'attachment; filename="ton-kho.csv"');
  return reply(res, out.status, out.body, out.type);
}

// static
const dist = new URL('./dist/', root);
const types = { js: 'text/javascript', css: 'text/css', svg: 'image/svg+xml', woff2: 'font/woff2', woff: 'font/woff', png: 'image/png', ico: 'image/x-icon', webmanifest: 'application/manifest+json' };
const assets = new Map();
function loadAssets(dir = dist, prefix = '/') {
  if (!existsSync(dir)) return;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) loadAssets(new URL(entry.name + '/', dir), prefix + entry.name + '/');
    else if (types[entry.name.split('.').at(-1)]) assets.set(prefix + entry.name, { type: types[entry.name.split('.').at(-1)], body: readFileSync(new URL(entry.name, dir)) });
  }
}
loadAssets();
const html = existsSync(new URL('index.html', dist)) ? readFileSync(new URL('index.html', dist)) : 'Chạy npm run build trước.';
const csp = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors " + (process.env.KHO_FRAME_ANCESTORS ?? "'self'");

createServer(async (req, res) => {
  res.setHeader('X-Content-Type-Options', 'nosniff');
  res.setHeader('Referrer-Policy', 'same-origin');
  res.setHeader('Content-Security-Policy', csp);
  try {
    const url = new URL(req.url, 'http://localhost');
    if (url.pathname.startsWith('/api/')) {
      res.setHeader('Cache-Control', 'no-store');
      return await api(req, res, url.pathname, url.searchParams);
    }
    const asset = assets.get(url.pathname);
    if (asset && url.pathname !== '/index.html') {
      res.setHeader('Cache-Control', url.pathname.startsWith('/assets/') ? 'public, max-age=31536000, immutable' : 'no-cache');
      return reply(res, 200, asset.body, asset.type);
    }
    res.setHeader('Cache-Control', 'no-cache');
    return reply(res, 200, html, 'text/html; charset=utf-8');
  } catch (error) {
    if (error instanceof HttpError) return reply(res, error.status, { error: error.message });
    console.error(error);
    return reply(res, 500, { error: 'Có lỗi xảy ra, hãy thử lại.' });
  }
}).listen(Number(process.env.PORT ?? 5240), process.env.HOST ?? '127.0.0.1', () => {
  console.log(`Flint Kho on http://${process.env.HOST ?? '127.0.0.1'}:${process.env.PORT ?? 5240}`);
});
