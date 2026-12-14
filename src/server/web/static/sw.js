// Ar-Net Control Panel Service Worker
// Version: 1.0.0 - Update ARNET_SW_VERSION env var to bust cache
const CACHE_VERSION = 'v1.0.0';
const STATIC_CACHE = `arnet-static-${CACHE_VERSION}`;
const API_CACHE = `arnet-api-${CACHE_VERSION}`;
const SHELL_CACHE = `arnet-shell-${CACHE_VERSION}`;

// Files to cache on install (app shell)
const SHELL_ASSETS = [
  '/',
  '/index.html',
  '/manifest.json',
  '/app.js',
  '/app.css',
  '/favicon.svg',
  '/icons/icon-192x192.svg',
  '/icons/icon-512x512.svg'
];

// Static asset extensions for cache-first strategy
const STATIC_EXTENSIONS = ['.js', '.css', '.svg', '.png', '.jpg', '.jpeg', '.gif', '.webp', '.woff', '.woff2', '.ttf', '.eot', '.ico'];

// API paths for network-first with offline fallback
const API_PATHS = ['/api/v1/'];

// Background sync tag
const SYNC_TAG = 'arnet-api-sync';

// IndexedDB for offline queue
const DB_NAME = 'arnet-offline';
const DB_VERSION = 1;
const QUEUE_STORE = 'request-queue';
const RESPONSE_STORE = 'cached-responses';

// Install event - cache app shell
self.addEventListener('install', (event) => {
  console.log('[SW] Installing version:', CACHE_VERSION);
  event.waitUntil(
    caches.open(SHELL_CACHE)
      .then((cache) => {
        console.log('[SW] Caching app shell');
        return cache.addAll(SHELL_ASSETS.map(url => new Request(url, { credentials: 'same-origin' })));
      })
      .then(() => self.skipWaiting())
  );
});

// Activate event - clean old caches
self.addEventListener('activate', (event) => {
  console.log('[SW] Activating version:', CACHE_VERSION);
  event.waitUntil(
    caches.keys()
      .then((cacheNames) => {
        return Promise.all(
          cacheNames
            .filter((name) => name.startsWith('arnet-') && 
              name !== STATIC_CACHE && 
              name !== API_CACHE && 
              name !== SHELL_CACHE)
            .map((name) => {
              console.log('[SW] Deleting old cache:', name);
              return caches.delete(name);
            })
        );
      })
      .then(() => self.clients.claim())
  );
});

// Fetch event - routing based on request type
self.addEventListener('fetch', (event) => {
  const { request } = event;
  const url = new URL(request.url);
  
  // Skip non-GET for caching (but handle POST/PUT/DELETE for background sync)
  if (request.method !== 'GET') {
    // Queue mutating requests for background sync
    if (['POST', 'PUT', 'DELETE', 'PATCH'].includes(request.method) && isAPIRequest(url)) {
      event.respondWith(handleMutationRequest(request));
    }
    return;
  }

  // Static assets - cache first
  if (isStaticAsset(url)) {
    event.respondWith(cacheFirst(request, STATIC_CACHE));
    return;
  }

  // API requests - network first with stale-while-revalidate
  if (isAPIRequest(url)) {
    event.respondWith(networkFirstWithStale(request, API_CACHE));
    return;
  }

  // Navigation requests (HTML) - network first, fallback to shell
  if (request.mode === 'navigate' || (request.headers.get('accept') || '').includes('text/html')) {
    event.respondWith(networkFirstShell(request));
    return;
  }

  // Default - network first
  event.respondWith(networkFirst(request));
});

// Cache-first strategy for static assets
async function cacheFirst(request, cacheName) {
  const cache = await caches.open(cacheName);
  const cached = await cache.match(request);
  if (cached) {
    return cached;
  }
  try {
    const response = await fetch(request);
    if (response.ok) {
      cache.put(request, response.clone());
    }
    return response;
  } catch (error) {
    console.log('[SW] Cache-first fetch failed:', error);
    return new Response('Offline', { status: 503, statusText: 'Service Unavailable' });
  }
}

// Network-first with stale-while-revalidate for API
async function networkFirstWithStale(request, cacheName) {
  const cache = await caches.open(cacheName);
  
  try {
    const response = await fetch(request);
    if (response.ok) {
      // Cache successful GET responses
      cache.put(request, response.clone());
      // Also store in IndexedDB for offline viewing
      await storeResponseInIDB(request, response.clone());
    }
    return response;
  } catch (error) {
    console.log('[SW] Network failed, trying cache:', error);
    const cached = await cache.match(request);
    if (cached) {
      // Add header to indicate stale response
      const staleResponse = cached.clone();
      staleResponse.headers.set('X-Served-By-SW', 'stale');
      return staleResponse;
    }
    // Try IndexedDB as last resort
    const idbResponse = await getResponseFromIDB(request);
    if (idbResponse) {
      return idbResponse;
    }
    return new Response(JSON.stringify({ error: 'offline', message: 'Brak połączenia z siecią' }), {
      status: 503,
      headers: { 'Content-Type': 'application/json' }
    });
  }
}

// Network-first for shell (index.html)
async function networkFirstShell(request) {
  try {
    const response = await fetch(request);
    const cache = await caches.open(SHELL_CACHE);
    cache.put(request, response.clone());
    return response;
  } catch (error) {
    const cache = await caches.open(SHELL_CACHE);
    const cached = await cache.match('/index.html');
    if (cached) return cached;
    return new Response('Offline', { status: 503 });
  }
}

// Generic network-first
async function networkFirst(request) {
  try {
    return await fetch(request);
  } catch (error) {
    const cache = await caches.open(STATIC_CACHE);
    const cached = await cache.match(request);
    return cached || new Response('Offline', { status: 503 });
  }
}

// Handle mutating requests (POST/PUT/DELETE) - queue for background sync
async function handleMutationRequest(request) {
  try {
    const response = await fetch(request);
    return response;
  } catch (error) {
    // Queue for background sync
    await queueRequestForSync(request);
    // Register background sync
    if ('serviceWorker' in navigator && 'sync' in registration) {
      await registration.sync.register(SYNC_TAG);
    }
    return new Response(JSON.stringify({ 
      queued: true, 
      message: 'Zapytanie dodano do kolejki synchronizacji' 
    }), {
      status: 202,
      headers: { 'Content-Type': 'application/json' }
    });
  }
}

// Check if request is for static asset
function isStaticAsset(url) {
  const pathname = url.pathname;
  return STATIC_EXTENSIONS.some(ext => pathname.endsWith(ext)) || 
         pathname.startsWith('/fonts/') ||
         pathname.startsWith('/icons/');
}

// Check if request is for API
function isAPIRequest(url) {
  return API_PATHS.some(path => url.pathname.startsWith(path));
}

// Background Sync event
self.addEventListener('sync', (event) => {
  if (event.tag === SYNC_TAG) {
    console.log('[SW] Background sync triggered');
    event.waitUntil(processSyncQueue());
  }
});

// Process queued requests
async function processSyncQueue() {
  const queue = await getQueuedRequests();
  console.log('[SW] Processing sync queue:', queue.length, 'items');
  
  for (const queued of queue) {
    try {
      const request = await reconstructRequest(queued);
      const response = await fetch(request);
      
      if (response.ok) {
        await removeQueuedRequest(queued.id);
        console.log('[SW] Synced request:', queued.url);
        
        // Notify clients
        const clients = await self.clients.matchAll();
        clients.forEach(client => {
          client.postMessage({
            type: 'SYNC_SUCCESS',
            url: queued.url,
            method: queued.method
          });
        });
      }
    } catch (error) {
      console.log('[SW] Sync failed for:', queued.url, error);
      // Keep in queue for next sync attempt
    }
  }
}

// IndexedDB helpers
function openDB() {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, DB_VERSION);
    request.onerror = () => reject(request.error);
    request.onsuccess = () => resolve(request.result);
    request.onupgradeneeded = (event) => {
      const db = event.target.result;
      if (!db.objectStoreNames.contains(QUEUE_STORE)) {
        const queueStore = db.createObjectStore(QUEUE_STORE, { keyPath: 'id', autoIncrement: true });
        queueStore.createIndex('timestamp', 'timestamp', { unique: false });
      }
      if (!db.objectStoreNames.contains(RESPONSE_STORE)) {
        const responseStore = db.createObjectStore(RESPONSE_STORE, { keyPath: 'url' });
        responseStore.createIndex('timestamp', 'timestamp', { unique: false });
      }
    };
  });
}

async function queueRequestForSync(request) {
  const db = await openDB();
  const body = await request.clone().text();
  const headers = {};
  request.headers.forEach((value, key) => { headers[key] = value; });
  
  return new Promise((resolve, reject) => {
    const tx = db.transaction(QUEUE_STORE, 'readwrite');
    tx.objectStore(QUEUE_STORE).add({
      method: request.method,
      url: request.url,
      body,
      headers,
      timestamp: Date.now()
    });
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

async function getQueuedRequests() {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(QUEUE_STORE, 'readonly');
    const request = tx.objectStore(QUEUE_STORE).getAll();
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function removeQueuedRequest(id) {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(QUEUE_STORE, 'readwrite');
    tx.objectStore(QUEUE_STORE).delete(id);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

async function reconstructRequest(queued) {
  const options = {
    method: queued.method,
    headers: queued.headers,
    credentials: 'same-origin'
  };
  if (queued.body) {
    options.body = queued.body;
  }
  return new Request(queued.url, options);
}

async function storeResponseInIDB(request, response) {
  if (request.method !== 'GET') return;
  const db = await openDB();
  const data = await response.clone().json().catch(() => null);
  if (!data) return;
  
  return new Promise((resolve, reject) => {
    const tx = db.transaction(RESPONSE_STORE, 'readwrite');
    tx.objectStore(RESPONSE_STORE).put({
      url: request.url,
      data,
      timestamp: Date.now()
    });
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

async function getResponseFromIDB(request) {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(RESPONSE_STORE, 'readonly');
    const req = tx.objectStore(RESPONSE_STORE).get(request.url);
    req.onsuccess = () => {
      if (req.result) {
        const response = new Response(JSON.stringify(req.result.data), {
          headers: { 'Content-Type': 'application/json', 'X-Served-By-SW': 'idb' }
        });
        resolve(response);
      } else {
        resolve(null);
      }
    };
    req.onerror = () => reject(req.error);
  });
}

// Push notification support (optional - VAPID keys for future)
self.addEventListener('push', (event) => {
  if (!event.data) return;
  
  const data = event.data.json();
  const options = {
    body: data.body || 'Nowe powiadomienie z Ar-Net',
    icon: '/icons/icon-192x192.svg',
    badge: '/icons/icon-72x72.svg',
    vibrate: [100, 50, 100],
    data: data.data || {},
    actions: data.actions || []
  };
  
  event.waitUntil(
    self.registration.showNotification(data.title || 'Ar-Net Control Panel', options)
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  if (event.action === 'open' || !event.action) {
    event.waitUntil(
      clients.matchAll({ type: 'window', includeUncontrolled: true })
        .then(clientList => {
          for (const client of clientList) {
            if (client.url.includes(self.location.origin) && 'focus' in client) {
              return client.focus();
            }
          }
          return clients.openWindow('/');
        })
    );
  }
});

// Message handling from clients
self.addEventListener('message', (event) => {
  if (event.data?.type === 'SKIP_WAITING') {
    self.skipWaiting();
  }
  if (event.data?.type === 'GET_VERSION') {
    event.ports[0].postMessage({ version: CACHE_VERSION });
  }
  if (event.data?.type === 'CLEAR_CACHE') {
    event.waitUntil(clearAllCaches());
  }
});

async function clearAllCaches() {
  const cacheNames = await caches.keys();
  await Promise.all(cacheNames.map(name => caches.delete(name)));
  console.log('[SW] All caches cleared');
}

console.log('[SW] Service Worker loaded:', CACHE_VERSION);