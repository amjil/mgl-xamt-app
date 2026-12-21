import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue';
import {
  NotificationApiClient,
  type NotificationItem,
  type NotificationPreference,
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

export type NotificationDrawerMode = 'inbox' | 'preferences';

export interface EffectivePrefState {
  inboxEnabled: boolean;
  pushEnabled: boolean;
  inherited: boolean;
  mandatory: boolean;
  pushMandatory: boolean;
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

  const drawerMode = ref<NotificationDrawerMode>('inbox');
  const prefApp = ref('xamt');
  const preferences = ref<NotificationPreference[]>([]);
  const mandatoryTypes = ref<string[]>(['security.alert']);
  const prefsLoading = ref(false);
  const prefsLoaded = ref(false);
  const prefsError = ref('');
  const savingPrefKeys = ref<Record<string, boolean>>({});

  function prefKey(appId: string, notificationType: string): string {
    return `${appId}:${notificationType}`;
  }

  async function loadPreferences(force = false): Promise<void> {
    if (prefsLoading.value || (prefsLoaded.value && !force)) return;
    prefsLoading.value = true;
    prefsError.value = '';
    try {
      const res = await api.listPreferences();
      preferences.value = res.items ?? [];
      if (res.mandatory_types?.length) {
        mandatoryTypes.value = res.mandatory_types;
      }
      prefsLoaded.value = true;
    } catch (err) {
      prefsError.value = err instanceof Error ? err.message : 'Failed to load preferences';
    } finally {
      prefsLoading.value = false;
    }
  }

  function setDrawerMode(mode: NotificationDrawerMode): void {
    drawerMode.value = mode;
    if (mode === 'preferences') {
      if (appFilter.value) {
        prefApp.value = appFilter.value;
      }
      void loadPreferences();
    } else {
      void loadInbox(true);
    }
  }

  function setPrefApp(appId: string): void {
    prefApp.value = appId;
    if (!prefsLoaded.value) {
      void loadPreferences();
    }
  }

  /**
   * Mirrors backend ResolveEffectivePreference:
   * exact type > app wildcard '*' > server default (true/true), with mandatory lock.
   */
  function resolvePreference(appId: string, notificationType: string): EffectivePrefState {
    const wildcard = preferences.value.find(
      (p) => p.app_id === appId && p.notification_type === '*',
    );
    const exact =
      notificationType === '*'
        ? wildcard
        : preferences.value.find(
            (p) => p.app_id === appId && p.notification_type === notificationType,
          );

    const isMandatory =
      notificationType !== '*' && mandatoryTypes.value.includes(notificationType);
    const isPushMandatory = notificationType === 'security.alert';

    let inboxEnabled = true;
    let pushEnabled = true;
    if (wildcard) {
      inboxEnabled = wildcard.inbox_enabled;
      pushEnabled = wildcard.push_enabled;
    }
    if (exact) {
      inboxEnabled = exact.inbox_enabled;
      pushEnabled = exact.push_enabled;
    }
    if (isMandatory) {
      inboxEnabled = true;
      if (isPushMandatory) pushEnabled = true;
    }

    return {
      inboxEnabled,
      pushEnabled,
      inherited: notificationType !== '*' && !exact,
      mandatory: isMandatory,
      pushMandatory: isPushMandatory,
    };
  }

  async function updatePreference(input: {
    appId: string;
    notificationType: string;
    inboxEnabled: boolean;
    pushEnabled: boolean;
  }): Promise<void> {
    const key = prefKey(input.appId, input.notificationType);
    if (savingPrefKeys.value[key]) return;

    prefsError.value = '';
    const prevList = preferences.value.map((p) => ({ ...p }));
    const optimistic: NotificationPreference = {
      user_id: prevList[0]?.user_id ?? '',
      app_id: input.appId,
      notification_type: input.notificationType,
      inbox_enabled: input.inboxEnabled,
      push_enabled: input.pushEnabled,
      updated_at: new Date().toISOString(),
    };

    const idx = preferences.value.findIndex(
      (p) => p.app_id === input.appId && p.notification_type === input.notificationType,
    );
    if (idx >= 0) {
      preferences.value = [
        ...preferences.value.slice(0, idx),
        optimistic,
        ...preferences.value.slice(idx + 1),
      ];
    } else {
      preferences.value = [...preferences.value, optimistic];
    }

    savingPrefKeys.value = { ...savingPrefKeys.value, [key]: true };
    try {
      const saved = await api.upsertPreference(input.appId, input.notificationType, {
        inbox_enabled: input.inboxEnabled,
        push_enabled: input.pushEnabled,
      });
      const savedIdx = preferences.value.findIndex(
        (p) => p.app_id === saved.app_id && p.notification_type === saved.notification_type,
      );
      if (savedIdx >= 0) {
        preferences.value = [
          ...preferences.value.slice(0, savedIdx),
          saved,
          ...preferences.value.slice(savedIdx + 1),
        ];
      }
    } catch (err) {
      preferences.value = prevList;
      prefsError.value = err instanceof Error ? err.message : 'Failed to save preference';
    } finally {
      const nextSaving = { ...savingPrefKeys.value };
      delete nextSaving[key];
      savingPrefKeys.value = nextSaving;
    }
  }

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
    if (drawerMode.value === 'preferences') {
      await Promise.all([loadPreferences(true), refreshUnreadCount()]);
    } else {
      await Promise.all([loadInbox(true), refreshUnreadCount()]);
    }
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
      onDeleted: (evt) => {
        if (evt?.notification_id) {
          items.value = items.value.filter((n) => n.notification_id !== evt.notification_id);
        }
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
    drawerMode,
    prefApp,
    preferences,
    mandatoryTypes,
    prefsLoading,
    prefsError,
    savingPrefKeys,
    setDrawerMode,
    setPrefApp,
    loadPreferences,
    resolvePreference,
    updatePreference,
  };
}
