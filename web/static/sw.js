/* Service worker: makes the site installable and readable offline.
   - static assets and cached photos: cache first
   - pages: network first (by navigation preload: the request reaches the
     site as the browser sent it, its Sec-Fetch-Site "none" for an address
     typed, so the front pages know a reader coming in: domain.Entering),
     falling back to the last cached copy when offline
   - admin, API and anything non-GET is never cached
   - nor a page sent "Cache-Control: no-store": the question which
     categories to show (topics.go), which cannot be answered offline */
const VERSION = 'ds-v4';
const STATIC = VERSION + '-static';
const PAGES = VERSION + '-pages';
const PRECACHE = ['/static/ds/swallow.css?v=1', '/static/ds/logo.css?v=1', '/static/ds/extra.css?v=13', '/static/ds/logo.png', '/manifest.webmanifest'];
const PREPAGES = ['/', '/saved']; // kept unless they ask now (a first visit)

// keeps tells whether a response may be kept for offline reading.
const keeps = (res) => res.ok && !/no-store/i.test(res.headers.get('Cache-Control') || '');

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(STATIC)
      .then((c) => c.addAll(PRECACHE))
      .then(() => caches.open(PAGES))
      .then((p) => Promise.all(PREPAGES.map((u) => fetch(u).then((res) => keeps(res) ? p.put(u, res) : null).catch(() => null))))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => !k.startsWith(VERSION)).map((k) => caches.delete(k))))
      .then(() => self.registration.navigationPreload && self.registration.navigationPreload.enable())
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/admin') || url.pathname.startsWith('/api') || url.pathname === '/sw.js') return;

  if (url.pathname.startsWith('/static/') || url.pathname.startsWith('/img/')) {
    event.respondWith(
      caches.match(req).then((hit) => hit || fetch(req).then((res) => {
        if (res.ok) { const copy = res.clone(); caches.open(STATIC).then((c) => c.put(req, copy)); }
        return res;
      }))
    );
    return;
  }

  if (req.mode === 'navigate') {
    event.respondWith(
      Promise.resolve(event.preloadResponse).then((pre) => pre || fetch(req)).then((res) => {
        if (keeps(res)) { const copy = res.clone(); caches.open(PAGES).then((c) => c.put(req, copy)); }
        return res;
      }).catch(() => caches.match(req, { ignoreVary: true }).then((hit) => hit || caches.match('/', { ignoreVary: true })))
    );
  }
});
