// Caches the page itself so the app opens quickly. Never the API or the chat.
const CACHE = "meetmate-v1";

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) =>
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  ),
);

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (e.request.method !== "GET" || url.origin !== location.origin || url.pathname.startsWith("/api/")) return;

  const save = (res) => {
    if (res.ok) {
      const copy = res.clone();
      caches.open(CACHE).then((c) => c.put(e.request, copy));
    }
    return res;
  };
  e.respondWith(
    url.pathname.startsWith("/assets/")
      ? caches.match(e.request).then((hit) => hit || fetch(e.request).then(save)) // names carry a hash
      : fetch(e.request).then(save).catch(() => caches.match(e.request).then((hit) => hit || caches.match("/"))),
  );
});
