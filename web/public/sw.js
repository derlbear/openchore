// Only the generic offline page is cached. Profiles, API data and uploads
// always go straight to the server.
const cacheName = 'openchore-offline-v1';
const offlinePage = '/offline.html';

async function openPage(request) {
  try {
    const response = await fetch(request);
    if (![502, 503, 504].includes(response.status)) return response;
  } catch {
    // The host is unreachable. Use the static help page.
  }
  return (await caches.match(offlinePage, { cacheName })) ?? Response.error();
}

self.addEventListener('install', event => {
  event.waitUntil(caches.open(cacheName).then(cache => cache.add(offlinePage)));
});

self.addEventListener('activate', event => {
  event.waitUntil(caches.keys().then(keys => Promise.all(keys
    .filter(key => key.startsWith('openchore-offline-') && key !== cacheName)
    .map(key => caches.delete(key)))));
});

self.addEventListener('fetch', event => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== 'GET' || request.mode !== 'navigate' || url.origin !== self.location.origin ||
      /^\/(api|uploads|tts)(\/|$)/.test(url.pathname)) {
    return;
  }
  event.respondWith(openPage(request));
});
