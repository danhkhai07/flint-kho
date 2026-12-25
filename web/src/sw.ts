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

async function keep(key: Request | string, res: Response) {
  if (res.ok) await (await caches.open(CACHE)).put(key, res.clone());
  return res;
}
async function fresh(req: Request, key: Request | string) {
  try { return await keep(key, await fetch(req)); } catch (error) {
    const old = await caches.match(key);
    if (old) return old;
    throw error;
  }
}

self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url); const path = url.pathname.slice(HOME.length);
  if (e.request.method !== 'GET' || url.origin !== self.location.origin || path.startsWith('api/') || path === 'healthz') return;
  if (e.request.mode === 'navigate') e.respondWith(fresh(e.request, HOME)); // every address is the same page
  else if (path.startsWith('assets/')) e.respondWith(caches.match(e.request).then((hit) => hit ?? fetch(e.request).then((res) => keep(e.request, res))));
  else e.respondWith(fresh(e.request, e.request));
});
