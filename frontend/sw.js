const CACHE_NAME = "xiaopiao-static-v2";

function scopeBase() {
  return self.registration ? self.registration.scope : new URL("./", self.location.href).href;
}

self.addEventListener("install", (event) => {
  const base = scopeBase();
  const coreAssets = [base, new URL("manifest.json", base).href, new URL("icon.svg", base).href];
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(coreAssets)).then(() => self.skipWaiting())
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k)))
    ).then(() => self.clients.claim())
  );
});

self.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;

  const base = scopeBase();
  const apiPrefix = new URL("api/", base).pathname;

  // API requests: bypass SW cache (offline queue in app.js handles writes & cached reads)
  if (url.pathname.startsWith(apiPrefix)) {
    return;
  }

  // Static assets: network-first with cache fallback so updates apply immediately while offline still works
  event.respondWith(
    fetch(req)
      .then((res) => {
        if (res && res.status === 200) {
          const copy = res.clone();
          caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => {});
        }
        return res;
      })
      .catch(() => caches.match(req).then((cached) => cached || caches.match(base)))
  );
});
