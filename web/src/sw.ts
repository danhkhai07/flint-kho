export {}; // a module, so that "self" below is ours
// Service worker: makes the app installable and lets it open without a connection.
// Answers of the API are never kept: old stock figures would be worse than a message.
declare const self: ServiceWorkerGlobalScope;
declare const __BUILD__: string;

const HOME = new URL('./', self.location.href).pathname; // the app may live under a path of another site
const CACHE = 'flint-' + __BUILD__;

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.add(HOME)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', (e) => {
  e.waitUntil(caches.keys().then((names) => Promise.all(names.filter((n) => n.startsWith('flint-') && n !== CACHE).map((n) => caches.delete(n)))).then(() => self.clients.claim()));
});

/** Puts a copy aside while the page already gets its answer: a copy that cannot be kept must not cost the page. */
function keep(e: FetchEvent, key: Request | string, res: Response) {
  if (res.ok) {
    const copy = res.clone();
    // Whole, not as a stream: browsers fail to store a stream as large as the demo's program.
    e.waitUntil(copy.arrayBuffer().then(async (body) => (await caches.open(CACHE)).put(key, new Response(body, { headers: copy.headers }))).catch(() => undefined));
  }
  return res;
}
// In the minutes of a release a static host may answer a new file with the page itself, and tell browsers to keep that.
const missing = (res: Response) => !res.ok || (res.headers.get('Content-Type') ?? '').includes('text/html');
async function asset(e: FetchEvent) { // these names change with their content
  const hit = await caches.match(e.request);
  if (hit) return hit;
  let res = await fetch(e.request);
  if (missing(res)) res = await fetch(e.request, { cache: 'reload' });
  return missing(res) ? new Response(null, { status: 404 }) : keep(e, e.request, res);
}
async function fresh(e: FetchEvent, key: Request | string) {
  try { return keep(e, key, await fetch(e.request)); } catch (error) {
    const old = await caches.match(key);
    if (old) return old;
    throw error;
  }
}

self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url); const path = url.pathname.slice(HOME.length);
  if (e.request.method !== 'GET' || url.origin !== self.location.origin || path.startsWith('api/') || path === 'healthz') return;
  if (e.request.mode === 'navigate') e.respondWith(fresh(e, HOME)); // every address is the same page
  else if (path.startsWith('assets/')) e.respondWith(asset(e));
  else e.respondWith(fresh(e, e.request));
});
