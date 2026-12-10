const HTML_CACHE = "xamt-html-v5";
const ASSET_CACHE = "xamt-assets-v5";
const FONT_CACHE = "xamt-fonts-v1";

// Do not precache "/" — that response is the signed-in home page when the
// worker installs from an authenticated session.
const SHELL = ["/pwa/manifest.json", "/offline.html"];
const FONTS = ["/fonts/OyunQaganTig.ttf"];
const IMAGES = [
  "/images/logo.svg",
  "/images/pwa-icon-192.png",
  "/images/pwa-icon-512.png",
  "/images/apple-touch-icon.png",
  "/images/favicon-32.png",
  "/favicon.ico"
];

// Phoenix digests look like app-A1B2C3D4E5….css — those URLs change on every
// deploy, so Cache First is safe. Undigested /assets/css/app.css (dev) must
// not be Cache First or the PWA forever serves a stale stylesheet.
function isDigestedAsset(pathname) {
  return /-[a-fA-F0-9]{32}\.[a-z0-9]+$/i.test(pathname);
}

// 1. Install: pre-cache shell, fonts, and images. Asset URLs are digested
// in production, so they are filled in at runtime via Cache First.
self.addEventListener("install", (event) => {
  event.waitUntil(
    Promise.all([
      precache(HTML_CACHE, SHELL),
      precache(FONT_CACHE, FONTS),
      precache(ASSET_CACHE, IMAGES)
    ]).then(() => self.skipWaiting())
  );
});

// 2. Activate: drop caches from older versions (keep FONT_CACHE so the
// Mongolian typeface is never evicted just because the HTML/JS cache bumped).
self.addEventListener("activate", (event) => {
  const allowedCaches = [HTML_CACHE, ASSET_CACHE, FONT_CACHE];
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(
        keys.filter((k) => !allowedCaches.includes(k)).map((k) => caches.delete(k))
      )
    ).then(() => self.clients.claim())
  );
});

// 3. Fetch: pick a cache strategy per request type
self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.method !== "GET") return;

  // Skip LiveView WebSocket handshakes and long-lived connections
  if (request.url.includes("/live") || request.headers.get("upgrade") === "websocket") return;

  const url = new URL(request.url);

  // Do not cache the Background Sync HTTP endpoint (or any JSON API).
  if (url.pathname.startsWith("/api/")) return;

  // Private files are authorized per request. Never store the bytes.
  if (url.pathname.startsWith("/uploads/")) return;

  // Strategy A: fonts -> Cache First (never block Mongolian glyphs on the network)
  if (url.pathname.startsWith("/fonts/")) {
    event.respondWith(cacheFirst(request, FONT_CACHE));
    return;
  }

  // Strategy B: static assets
  // Digested CSS/JS/images -> Cache First (URL changes on deploy)
  // Undigested /assets/* (dev watchers) -> Network First so CSS/JS updates land
  if (url.pathname.startsWith("/assets/") || url.pathname.startsWith("/images/")) {
    if (isDigestedAsset(url.pathname) || url.pathname.startsWith("/images/")) {
      event.respondWith(cacheFirst(request, ASSET_CACHE));
    } else {
      event.respondWith(networkFirst(request, ASSET_CACHE));
    }
    return;
  }

  // Pages and other GETs: network only. Authenticated HTML (servers, settings,
  // admin) must not be written into Cache Storage, or the next offline session
  // on this browser can read the previous account.
  event.respondWith(networkOnly(request));
});

async function precache(cacheName, urls) {
  const cache = await caches.open(cacheName);
  await Promise.all(
    urls.map((url) =>
      cache.add(url).catch((err) => {
        console.warn("Precache skipped", url, err);
      })
    )
  );
}

function cacheFirst(request, cacheName) {
  return caches.match(request).then((cached) => {
    if (cached) return cached;

    return fetch(request).then((response) => {
      if (response && response.ok) {
        const copy = response.clone();
        caches.open(cacheName).then((cache) => cache.put(request, copy));
      }
      return response;
    });
  });
}

function networkFirst(request, cacheName) {
  return fetch(request)
    .then((response) => {
      if (response && response.ok && request.method === "GET") {
        const copy = response.clone();
        caches.open(cacheName).then((cache) => cache.put(request, copy));
      }
      return response;
    })
    .catch(async () => (await caches.match(request)) || Response.error());
}

function networkOnly(request) {
  const pending = fetch(request);
  if (request.mode !== "navigate") return pending;

  return pending.catch(async () => (await caches.match("/offline.html")) || Response.error());
}

// 4. Background Sync: replay IndexedDB-queued messages over Bearer HTTP.
// Keep DB constants in sync with frontend/src/utils/offline-store.ts.
const DB_NAME = "XamtOfflineDB";
const DB_VERSION = 4;
const PENDING_STORE = "pending_messages";
const META_STORE = "meta";
const AUTH_TOKEN_KEY = "auth_token";
const SYNC_TAG = "sync-messages";
const CLAIM_LEASE_MS = 60_000;

function openDb() {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = (e) => {
      const db = e.target.result;
      if (!db.objectStoreNames.contains(PENDING_STORE)) {
        db.createObjectStore(PENDING_STORE, { keyPath: "id" });
      }
      if (!db.objectStoreNames.contains(META_STORE)) {
        db.createObjectStore(META_STORE, { keyPath: "key" });
      }
    };
    req.onsuccess = (e) => resolve(e.target.result);
    req.onerror = (e) => reject(e.target.error);
  });
}

async function readAuthToken(db) {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(META_STORE, "readonly");
    const req = tx.objectStore(META_STORE).get(AUTH_TOKEN_KEY);
    req.onsuccess = () => resolve(req.result?.value || null);
    req.onerror = () => reject(req.error);
  });
}

async function claimNext(db) {
  const now = Date.now();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(PENDING_STORE, "readwrite");
    const req = tx.objectStore(PENDING_STORE).openCursor();
    let claimed = null;

    req.onsuccess = (e) => {
      const cursor = e.target.result;
      if (!cursor) return;
      const value = cursor.value;
      const claimedAt = value.claimed_at || 0;
      if (value.status === "sending" && now - claimedAt < CLAIM_LEASE_MS) {
        cursor.continue();
        return;
      }
      claimed = { ...value, status: "sending", claimed_at: now };
      cursor.update(claimed);
    };

    req.onerror = () => reject(req.error);
    tx.oncomplete = () => resolve(claimed);
    tx.onerror = () => reject(tx.error);
  });
}

async function removeRecord(db, id) {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(PENDING_STORE, "readwrite");
    tx.objectStore(PENDING_STORE).delete(id);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

async function releaseRecord(db, record) {
  const reset = {
    id: record.id,
    user_id: record.user_id,
    channel_id: record.channel_id,
    payload: record.payload,
    timestamp: record.timestamp,
    status: "queued"
  };
  return new Promise((resolve, reject) => {
    const tx = db.transaction(PENDING_STORE, "readwrite");
    tx.objectStore(PENDING_STORE).put(reset);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

async function notifyClients(message) {
  const list = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
  for (const client of list) {
    client.postMessage(message);
  }
}

async function flushQueueInWorker() {
  const db = await openDb();
  const token = await readAuthToken(db);

  if (!token) {
    await notifyClients({ type: "xamt:offline-unauthorized" });
    return;
  }

  for (;;) {
    const msg = await claimNext(db);
    if (!msg) return;

    try {
      const payload = msg.payload || {};
      const resp = await fetch(`/api/v1/channels/${encodeURIComponent(msg.channel_id)}/messages`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
          Authorization: `Bearer ${token}`,
          "X-Idempotency-Key": msg.id
        },
        body: JSON.stringify({
          content_html: payload.content_html || "",
          content_json: payload.content_json,
          content_type: payload.content_type || "rich_text",
          reply_to_id: payload.reply_to_id || null
        })
      });

      if (resp.ok) {
        await removeRecord(db, msg.id);
        await notifyClients({ type: "xamt:offline-sent", id: msg.id, channel_id: msg.channel_id });
        continue;
      }

      if (resp.status === 401) {
        await releaseRecord(db, msg);
        await notifyClients({ type: "xamt:offline-unauthorized" });
        // Resolve without throwing so the browser does not loop 401s while logged out
        return;
      }

      if (resp.status === 408 || resp.status === 429 || resp.status >= 500) {
        await releaseRecord(db, msg);
        // Throw so the browser Background Sync manager schedules a retry
        throw new Error(`Retryable sync error: HTTP ${resp.status}`);
      }

      await removeRecord(db, msg.id);
      await notifyClients({
        type: "xamt:offline-rejected",
        id: msg.id,
        channel_id: msg.channel_id,
        content_html: payload.content_html || ""
      });
    } catch (err) {
      await releaseRecord(db, msg);
      throw err;
    }
  }
}

self.addEventListener("sync", (event) => {
  if (event.tag === SYNC_TAG) {
    event.waitUntil(flushQueueInWorker());
  }
});

// 5. Web Push: show a system notification and open the target URL on click.
self.addEventListener("push", (event) => {
  event.waitUntil(showPushNotification(event));
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const targetUrl = (event.notification.data && event.notification.data.url) || "/";

  event.waitUntil(
    clients.matchAll({ type: "window", includeUncontrolled: true }).then((windowClients) => {
      for (let i = 0; i < windowClients.length; i++) {
        const client = windowClients[i];
        if (client.url.includes(targetUrl) && "focus" in client) {
          return client.focus();
        }
      }
      if (clients.openWindow) {
        return clients.openWindow(targetUrl);
      }
    })
  );
});

async function showPushNotification(event) {
  if (!event.data) return;

  let payload;
  try {
    payload = event.data.json();
  } catch (_error) {
    payload = { title: "Xamt", body: event.data.text(), url: "/" };
  }

  const options = {
    body: payload.body,
    icon: "/images/pwa-icon-192.png",
    badge: "/images/pwa-icon-192.png",
    data: { url: payload.url || "/" },
    vibrate: [200, 100, 200]
  };

  await self.registration.showNotification(payload.title || "Xamt", options);
}
