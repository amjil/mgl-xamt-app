import { onBeforeUnmount, onMounted, ref } from 'vue';
import type { XamtApiClient } from '../api/xamt';

const PENDING_UNSUB_KEY = 'xamt_pending_unsub_endpoint';

function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = window.atob(base64);
  const buffer = new ArrayBuffer(raw.length);
  const output = new Uint8Array(buffer);
  for (let i = 0; i < raw.length; i++) output[i] = raw.charCodeAt(i);
  return output;
}

function extractSubscription(sub: PushSubscription | PushSubscriptionJSON): {
  endpoint: string;
  expiration_time: number | null;
  p256dh: string;
  auth: string;
} | null {
  const json =
    typeof (sub as PushSubscription).toJSON === 'function'
      ? (sub as PushSubscription).toJSON()
      : (sub as PushSubscriptionJSON);
  const endpoint = json.endpoint || '';
  const p256dh = json.keys?.p256dh || '';
  const auth = json.keys?.auth || '';
  if (!endpoint || !p256dh || !auth) return null;
  return {
    endpoint,
    expiration_time: json.expirationTime ?? null,
    p256dh,
    auth,
  };
}

function formatError(stage: string, err: unknown): string {
  const msg = err instanceof Error ? err.message : String(err);
  if (/failed to fetch/i.test(msg)) {
    return `${stage}: network error (${msg})`;
  }
  return msg;
}

export function useWebPush(api: XamtApiClient) {
  const supported = ref(
    typeof window !== 'undefined' &&
      'serviceWorker' in navigator &&
      'PushManager' in window &&
      'Notification' in window,
  );
  const serverEnabled = ref(false);
  const permission = ref<NotificationPermission>(
    typeof Notification !== 'undefined' ? Notification.permission : 'default',
  );
  const subscribed = ref(false);
  const busy = ref(false);
  const error = ref('');

  let vapidPublicKey = '';

  async function getRegistration(): Promise<ServiceWorkerRegistration | null> {
    if (!supported.value) return null;
    try {
      return await navigator.serviceWorker.ready;
    } catch {
      return null;
    }
  }

  async function flushPendingUnsubscribe(skipEndpoint = ''): Promise<void> {
    let pending = '';
    try {
      pending = localStorage.getItem(PENDING_UNSUB_KEY) || '';
    } catch {
      return;
    }
    if (!pending) return;
    if (skipEndpoint && pending === skipEndpoint) {
      try {
        localStorage.removeItem(PENDING_UNSUB_KEY);
      } catch {
        // Ignore
      }
      return;
    }
    try {
      await api.deletePushSubscription(pending);
      localStorage.removeItem(PENDING_UNSUB_KEY);
    } catch {
      // Retry on next online/refresh cycle
    }
  }

  async function refreshState(): Promise<void> {
    error.value = '';
    if (!supported.value) return;
    permission.value = Notification.permission;

    try {
      const cfg = await api.getVapidKey();
      serverEnabled.value = Boolean(cfg.enabled && cfg.public_key);
      vapidPublicKey = cfg.public_key || '';
    } catch {
      serverEnabled.value = false;
      vapidPublicKey = '';
    }

    const reg = await getRegistration();
    if (!reg) return;

    const existing = await reg.pushManager.getSubscription();
    await flushPendingUnsubscribe(existing?.endpoint || '');

    if (!existing) {
      subscribed.value = false;
      return;
    }

    if (serverEnabled.value) {
      const payload = extractSubscription(existing);
      if (payload) {
        try {
          await api.savePushSubscription(payload);
          subscribed.value = true;
        } catch {
          subscribed.value = false;
        }
        return;
      }
    }
    subscribed.value = true;
  }

  async function enablePush(): Promise<boolean> {
    if (!supported.value || busy.value) return false;
    busy.value = true;
    error.value = '';
    let createdNewSub: PushSubscription | null = null;

    try {
      if (!vapidPublicKey) {
        try {
          const cfg = await api.getVapidKey();
          serverEnabled.value = Boolean(cfg.enabled && cfg.public_key);
          vapidPublicKey = cfg.public_key || '';
        } catch (err) {
          throw new Error(formatError('vapid-key', err));
        }
      }
      if (!serverEnabled.value || !vapidPublicKey) {
        throw new Error('Server Web Push is not enabled');
      }

      const perm = await Notification.requestPermission();
      permission.value = perm;
      if (perm !== 'granted') {
        throw new Error('Notification permission denied');
      }

      const reg = await getRegistration();
      if (!reg) throw new Error('Service Worker not ready');

      let sub = await reg.pushManager.getSubscription();
      if (!sub) {
        try {
          sub = await reg.pushManager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: urlBase64ToUint8Array(vapidPublicKey),
          });
          createdNewSub = sub;
        } catch (err) {
          throw new Error(formatError('pushManager.subscribe', err));
        }
      }

      const payload = extractSubscription(sub);
      if (!payload) throw new Error('Failed to extract browser push keys');

      try {
        await api.savePushSubscription(payload);
      } catch (err) {
        // Roll back newly minted browser subscription so next retry starts cleanly
        if (createdNewSub) {
          await createdNewSub.unsubscribe().catch(() => {});
        }
        throw new Error(formatError('save-subscription', err));
      }

      try {
        localStorage.removeItem(PENDING_UNSUB_KEY);
      } catch {
        // Ignore
      }
      subscribed.value = true;
      return true;
    } catch (err) {
      subscribed.value = false;
      error.value = err instanceof Error ? err.message : String(err);
      return false;
    } finally {
      busy.value = false;
    }
  }

  async function disablePush(silent = false): Promise<void> {
    if (!supported.value || (busy.value && !silent)) return;
    if (!silent) {
      busy.value = true;
      error.value = '';
    }
    try {
      const reg = await getRegistration();
      const sub = await reg?.pushManager.getSubscription();
      if (sub) {
        const endpoint = sub.endpoint;
        try {
          await api.deletePushSubscription(endpoint);
          localStorage.removeItem(PENDING_UNSUB_KEY);
        } catch {
          try {
            localStorage.setItem(PENDING_UNSUB_KEY, endpoint);
          } catch {
            // Ignore
          }
        }
        await sub.unsubscribe().catch(() => {});
      }
      subscribed.value = false;
    } catch (err) {
      if (!silent) error.value = err instanceof Error ? err.message : String(err);
    } finally {
      if (!silent) busy.value = false;
    }
  }

  async function togglePush(): Promise<void> {
    if (subscribed.value) await disablePush(false);
    else await enablePush();
  }

  function onSwMessage(event: MessageEvent): void {
    const data = event.data as { type?: string; subscription?: PushSubscriptionJSON } | undefined;
    if (data?.type === 'XAMT_PUSH_RESUBSCRIBE' && data.subscription) {
      const payload = extractSubscription(data.subscription);
      if (payload) void api.savePushSubscription(payload).catch(() => {});
    }
  }

  function onOnline(): void {
    void flushPendingUnsubscribe();
  }

  onMounted(() => {
    void refreshState();
    window.addEventListener('online', onOnline);
    if (supported.value) {
      navigator.serviceWorker.addEventListener('message', onSwMessage);
    }
  });

  onBeforeUnmount(() => {
    window.removeEventListener('online', onOnline);
    if (supported.value) {
      navigator.serviceWorker.removeEventListener('message', onSwMessage);
    }
  });

  return {
    supported,
    serverEnabled,
    permission,
    subscribed,
    busy,
    error,
    refreshState,
    enablePush,
    disablePush,
    togglePush,
  };
}
