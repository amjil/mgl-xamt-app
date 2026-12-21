import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue';
import {
  NotificationApiClient,
  type NotificationItem,
} from '../api/notifications';
import type { ChannelIndexItem } from '../api/xamt';

export interface IncomingAlert {
  notificationId: string;
  appId: string;
  title: string;
  body: string;
  deepLink: string;
  scopeKey: string;
}

export function useNotifications(options: {
  getAccessToken: () => Promise<string | null>;
  activeChannelId: Ref<string>;
  allChannels: Ref<ChannelIndexItem[]>;
  onIncomingAlert?: (alert: IncomingAlert) => void;
}) {
  const api = new NotificationApiClient(options.getAccessToken);

  const drawerOpen = ref(false);
  const appFilter = ref('');
  const items = ref<NotificationItem[]>([]);
  const nextCursor = ref('');
  const loading = ref(false);
  const loadingMore = ref(false);

  const totalUnread = ref(0);
  const unreadByApp = ref<Record<string, number>>({});
  const unreadByScope = ref<Record<string, number>>({});
  const isPageVisible = ref(typeof document !== 'undefined' ? document.visibilityState === 'visible' : true);

  let stopStream: (() => void) | null = null;

  function activeScopeIfFocused(): string {
    if (!isPageVisible.value || !options.activeChannelId.value) return '';
    return `ch:${options.activeChannelId.value}`;
  }

  /** Unread notification counts keyed by channel_id (excluding active visible channel). */
  const notifyByChannel = computed<Record<string, number>>(() => {
    const out: Record<string, number> = {};
    const focused = activeScopeIfFocused();
    for (const [scope, count] of Object.entries(unreadByScope.value)) {
      if (count <= 0 || scope === focused || !scope.startsWith('ch:')) continue;
      out[scope.slice(3)] = count;
    }
    return out;
  });

  /** Unread notification counts summed per server_id using the full multi-server channel index. */
  const notifyByServer = computed<Record<string, number>>(() => {
    const out: Record<string, number> = {};
    const byCh = notifyByChannel.value;
    for (const ch of options.allChannels.value) {
      const cnt = byCh[ch.channel_id] ?? 0;
      if (cnt > 0) {
        out[ch.server_id] = (out[ch.server_id] ?? 0) + cnt;
      }
    }
    return out;
  });

  async function refreshUnreadCount(): Promise<void> {
    try {
      const focused = activeScopeIfFocused();
      const res = await api.unreadCount({
        excludeScope: focused || undefined,
        excludeApp: focused ? 'xamt' : undefined,
      });
      totalUnread.value = res.total ?? 0;
      unreadByApp.value = res.by_app ?? {};
      unreadByScope.value = res.by_scope ?? {};
    } catch {
      // Keep UI resilient if notification service is temporarily unreachable
    }
  }

  async function clearActiveChannelScope(): Promise<void> {
    const chId = options.activeChannelId.value;
    if (!chId || !isPageVisible.value) return;
    const scope = `ch:${chId}`;
    const prev = unreadByScope.value[scope] ?? 0;
    if (prev > 0) {
      const next = { ...unreadByScope.value };
      delete next[scope];
      unreadByScope.value = next;
      totalUnread.value = Math.max(0, totalUnread.value - prev);
    }
    try {
      await api.markReadByScope('xamt', scope);
    } catch {
      // Non-fatal
    }
  }

  async function loadInbox(reset = true): Promise<void> {
    if (reset) {
      loading.value = true;
    } else {
      if (!nextCursor.value || loadingMore.value) return;
      loadingMore.value = true;
    }
    try {
      const res = await api.list({
        appId: appFilter.value || undefined,
        limit: 25,
        cursor: reset ? undefined : nextCursor.value,
      });
      items.value = reset ? res.items : [...items.value, ...res.items];
      nextCursor.value = res.next_cursor ?? '';
    } finally {
      loading.value = false;
      loadingMore.value = false;
    }
  }

  async function openDrawer(): Promise<void> {
    drawerOpen.value = true;
    await Promise.all([loadInbox(true), refreshUnreadCount()]);
  }

  async function setAppFilter(appId: string): Promise<void> {
    appFilter.value = appId;
    await loadInbox(true);
  }

  async function markItemRead(item: NotificationItem): Promise<void> {
    if (item.is_read) return;
    item.is_read = true;
    await api.markRead(item.notification_id).catch(() => {});
    await refreshUnreadCount();
  }

  async function markAllRead(): Promise<void> {
    await api.markReadAll(appFilter.value);
    for (const item of items.value) {
      if (!appFilter.value || item.app_id === appFilter.value) {
        item.is_read = true;
      }
    }
    await refreshUnreadCount();
  }

  async function deleteItem(item: NotificationItem): Promise<void> {
    items.value = items.value.filter((n) => n.notification_id !== item.notification_id);
    await api.softDelete(item.notification_id).catch(() => {});
    await refreshUnreadCount();
  }

  function onVisibilityChange(): void {
    isPageVisible.value = document.visibilityState === 'visible';
    if (isPageVisible.value) {
      void clearActiveChannelScope().then(() => refreshUnreadCount());
    }
  }

  watch(
    () => options.activeChannelId.value,
    (chId) => {
      if (chId && isPageVisible.value) {
        void clearActiveChannelScope().then(() => refreshUnreadCount());
      } else {
        void refreshUnreadCount();
      }
    },
  );

  onMounted(() => {
    document.addEventListener('visibilitychange', onVisibilityChange);
    void clearActiveChannelScope().then(() => refreshUnreadCount());

    stopStream = api.connectStream({
      onConnected: () => {
        void refreshUnreadCount();
      },
      onCreated: (evt) => {
        const focused = activeScopeIfFocused();
        // Suppress & immediately mark read when the user is actively viewing this channel in the foreground
        if (evt.app_id === 'xamt' && evt.scope_key && evt.scope_key === focused) {
          void api.markRead(evt.notification_id).catch(() => {});
          return;
        }

        totalUnread.value += 1;
        unreadByApp.value = {
          ...unreadByApp.value,
          [evt.app_id]: (unreadByApp.value[evt.app_id] ?? 0) + 1,
        };
        if (evt.scope_key) {
          unreadByScope.value = {
            ...unreadByScope.value,
            [evt.scope_key]: (unreadByScope.value[evt.scope_key] ?? 0) + 1,
          };
        }

        if (drawerOpen.value && (!appFilter.value || appFilter.value === evt.app_id)) {
          items.value = [
            {
              notification_id: evt.notification_id,
              user_id: evt.user_id,
              app_id: evt.app_id,
              type: evt.notification_type,
              scope_key: evt.scope_key,
              title: evt.title,
              body: evt.body,
              deep_link: evt.deep_link,
              is_read: false,
              created_at: evt.created_at,
            },
            ...items.value,
          ];
        }

        options.onIncomingAlert?.({
          notificationId: evt.notification_id,
          appId: evt.app_id,
          title: evt.title,
          body: evt.body || '',
          deepLink: evt.deep_link || '',
          scopeKey: evt.scope_key || '',
        });
      },
      onRead: () => {
        void refreshUnreadCount();
      },
    });
  });

  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibilityChange);
    stopStream?.();
    stopStream = null;
  });

  return {
    drawerOpen,
    appFilter,
    items,
    nextCursor,
    loading,
    loadingMore,
    totalUnread,
    unreadByApp,
    notifyByChannel,
    notifyByServer,
    openDrawer,
    setAppFilter,
    loadInbox,
    markItemRead,
    markAllRead,
    deleteItem,
    refreshUnreadCount,
  };
}
