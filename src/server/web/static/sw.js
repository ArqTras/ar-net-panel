// Kill-switch for older PWA builds that cache-first served a broken app.js.
// Clears every arnet-* cache, unregisters this worker, and reloads open clients.
self.addEventListener("install", (event) => {
  event.waitUntil(self.skipWaiting());
});

self.addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    const keys = await caches.keys();
    await Promise.all(keys.map((k) => caches.delete(k)));
    await self.registration.unregister();
    const clients = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    for (const client of clients) {
      if (typeof client.navigate === "function") {
        try { await client.navigate(client.url); } catch (_) { /* ignore */ }
      } else if (typeof client.postMessage === "function") {
        client.postMessage({ type: "FORCE_RELOAD" });
      }
    }
  })());
});

// Do not intercept fetches while tearing down.
self.addEventListener("fetch", () => {});
