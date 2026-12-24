/// <reference lib="webworker" />

import { clientsClaim } from 'workbox-core';
import {
  cleanupOutdatedCaches,
  createHandlerBoundToURL,
  precacheAndRoute,
} from 'workbox-precaching';
import { NavigationRoute, registerRoute } from 'workbox-routing';
import { CacheFirst, NetworkOnly, StaleWhileRevalidate } from 'workbox-strategies';
import { CacheableResponsePlugin } from 'workbox-cacheable-response';
import { ExpirationPlugin } from 'workbox-expiration';

declare let self: ServiceWorkerGlobalScope;

interface PushPayload {
  notification_id?: string;
  title?: string;
  body?: string;
  icon?: string;
  badge?: string;
  url?: string;
  deep_link?: string;
  tag?: string;
  badge_count?: number;
  data?: Record<string, unknown>;
}

cleanupOutdatedCaches();
precacheAndRoute(self.__WB_MANIFEST);
void self.skipWaiting();
clientsClaim();

function isSameOrigin(url: URL): boolean {
  return url.origin === self.location.origin;
}

// SPA navigation fallback (never intercept API, OAuth callbacks, WebSocket, or storage proxy)
registerRoute(
  new NavigationRoute(createHandlerBoundToURL('/index.html'), {
    denylist: [
      /^\/api\//,
      /^\/auth\//,
      /^\/health$/,
      /^\/ready$/,
      /^\/storage\//,
      /^\/ws(\/|$)/,
    ],
  }),
);

// Public images without ?grant= (same-origin only)
registerRoute(
  ({ url }) =>
    isSameOrigin(url) &&
    url.pathname.startsWith('/api/v1/images/') &&
    !url.searchParams.has('grant'),
  new StaleWhileRevalidate({
    cacheName: 'xamt-public-images',
    plugins: [
      new CacheableResponsePlugin({ statuses: [0, 200] }),
      new ExpirationPlugin({ maxEntries: 120, maxAgeSeconds: 7 * 24 * 60 * 60 }),
    ],
  }),
);

// Same-origin authenticated API / OAuth only. Cross-origin notification,
// messaging, and storage requests — especially SSE — must bypass the SW.
registerRoute(
  ({ url }) =>
    isSameOrigin(url) &&
    (url.pathname.startsWith('/api/') ||
      url.pathname.startsWith('/auth/') ||
      url.pathname.startsWith('/oauth/')),
  new NetworkOnly(),
);

// Traditional Mongolian fonts (OyunQaganTig)
registerRoute(
  ({ url }) => isSameOrigin(url) && /\.(?:woff2?|ttf|otf)$/i.test(url.pathname),
  new CacheFirst({
    cacheName: 'xamt-fonts',
    plugins: [
      new CacheableResponsePlugin({ statuses: [0, 200] }),
      new ExpirationPlugin({ maxEntries: 20, maxAgeSeconds: 365 * 24 * 60 * 60 }),
    ],
  }),
);

function sanitizeTargetURL(raw?: string): string {
  const s = (raw || '').trim();
  if (!s) return '/';
  if (s.startsWith('/') && !s.startsWith('//')) return s;
  try {
    const parsed = new URL(s);
    if (parsed.origin === self.location.origin) {
      return parsed.pathname + parsed.search + parsed.hash;
    }
  } catch {
    // Ignore malformed URL
  }
  return '/';
}

async function updateAppBadge(count: number): Promise<void> {
  const nav = self.navigator as Navigator & {
    setAppBadge?: (contents?: number) => Promise<void>;
    clearAppBadge?: () => Promise<void>;
  };
  try {
    if (count > 0 && typeof nav.setAppBadge === 'function') {
      await nav.setAppBadge(count);
    } else if (count <= 0 && typeof nav.clearAppBadge === 'function') {
      await nav.clearAppBadge();
    }
  } catch {
    // Ignore unsupported platform
  }
}

self.addEventListener('message', (event: ExtendableMessageEvent) => {
  const data = event.data as { type?: string; count?: number } | undefined;
  if (!data?.type) return;

  if (data.type === 'SKIP_WAITING') {
    void self.skipWaiting();
  } else if (data.type === 'SET_BADGE') {
    event.waitUntil(updateAppBadge(Math.max(0, Number(data.count || 0))));
  } else if (data.type === 'CLEAR_BADGE') {
    event.waitUntil(updateAppBadge(0));
  }
});

self.addEventListener('push', (event: PushEvent) => {
  if (!event.data) return;

  let payload: PushPayload = {};
  try {
    payload = event.data.json() as PushPayload;
  } catch {
    payload = { title: 'Xamt', body: event.data.text() };
  }

  const title = (payload.title || 'Xamt — ᠬᠠᠮᠲᠤ').trim();
  const body = (payload.body || '').trim();
  const targetPath = sanitizeTargetURL(payload.url || payload.deep_link);
  const targetPathname = targetPath.split('?')[0];
  const tag = payload.tag || payload.notification_id || `xamt:${targetPathname}`;

  event.waitUntil(
    (async () => {
      if (typeof payload.badge_count === 'number') {
        await updateAppBadge(payload.badge_count);
      }

      // Suppress OS banner when user is actively viewing the exact channel in a focused Xamt tab
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      const viewingTarget = windows.some((client) => {
        if (!client.focused || client.visibilityState !== 'visible') return false;
        try {
          return new URL(client.url).pathname === targetPathname;
        } catch {
          return false;
        }
      });
      if (viewingTarget) return;

      await self.registration.showNotification(title, {
        body,
        icon: payload.icon || '/pwa-192x192.png',
        badge: payload.badge || '/pwa-192x192.png',
        tag,
        data: {
          ...(payload.data || {}),
          url: targetPath,
          notificationId: payload.notification_id || '',
        },
      });
    })(),
  );
});

self.addEventListener('notificationclick', (event: NotificationEvent) => {
  event.notification.close();

  const data = (event.notification.data || {}) as { url?: string; notificationId?: string };
  const targetPath = sanitizeTargetURL(data.url);
  const targetFullUrl = new URL(targetPath, self.location.origin).href;

  event.waitUntil(
    (async () => {
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      const existing = windows.find((c) => c.url.startsWith(self.location.origin));
      if (existing) {
        await existing.focus();
        existing.postMessage({
          type: 'XAMT_NAVIGATE',
          url: targetPath,
          notificationId: data.notificationId || '',
        });
        return;
      }
      if (self.clients.openWindow) {
        await self.clients.openWindow(targetFullUrl);
      }
    })(),
  );
});

self.addEventListener('pushsubscriptionchange', (event: Event) => {
  const pushEvent = event as ExtendableEvent & {
    oldSubscription?: PushSubscription | null;
    newSubscription?: PushSubscription | null;
  };
  pushEvent.waitUntil(
    (async () => {
      let nextSub = pushEvent.newSubscription ?? null;
      if (!nextSub && pushEvent.oldSubscription?.options) {
        try {
          nextSub = await self.registration.pushManager.subscribe(
            pushEvent.oldSubscription.options,
          );
        } catch {
          return;
        }
      }
      if (!nextSub) return;

      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      for (const client of windows) {
        client.postMessage({
          type: 'XAMT_PUSH_RESUBSCRIBE',
          subscription: nextSub.toJSON(),
        });
      }
    })(),
  );
});
