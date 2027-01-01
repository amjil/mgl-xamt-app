<script setup lang="ts">
import { computed } from 'vue';
import type { NotificationItem } from '../api/notifications';
import type {
  EffectivePrefState,
  NotificationDrawerMode,
} from '../composables/useNotifications';
import { t } from '../i18n/mn';

interface PrefTypeMeta {
  type: string;
  label: string;
}

const XAMT_NOTIFICATION_TYPES: PrefTypeMeta[] = [
  { type: 'message.new', label: t('notifNewMessage') },
  { type: 'message.mention', label: t('mentionHeading') },
  { type: 'message.reply', label: t('reply') },
  { type: 'channel.notice', label: t('notifChannelNotice') },
  { type: 'conversation.invite', label: t('invite') },
];

const props = defineProps<{
  mode: NotificationDrawerMode;
  items: NotificationItem[];
  totalUnread: number;
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
  prefsLoading: boolean;
  prefsError: string;
  savingPrefKeys: Record<string, boolean>;
  resolvePreference: (notificationType: string) => EffectivePrefState;
  pushSupported?: boolean;
  pushServerEnabled?: boolean;
  pushPermission?: NotificationPermission;
  pushSubscribed?: boolean;
  pushBusy?: boolean;
  pushError?: string;
  isIosSafari?: boolean;
  isStandalone?: boolean;
  canInstallPwa?: boolean;
}>();

const emit = defineEmits<{
  close: [];
  setMode: [mode: NotificationDrawerMode];
  openItem: [item: NotificationItem];
  deleteItem: [item: NotificationItem];
  markAllRead: [];
  loadMore: [];
  updatePreference: [
    payload: {
      notificationType: string;
      inboxEnabled: boolean;
      pushEnabled: boolean;
    },
  ];
  togglePush: [];
  installApp: [];
}>();

const appMasterState = computed(() => props.resolvePreference('*'));

function isMongolian(text: string): boolean {
  return /[\u1800-\u18AF]/.test(text);
}

function isSaving(notifType: string): boolean {
  return Boolean(props.savingPrefKeys[`xamt:${notifType}`]);
}

function onToggleInbox(notifType: string, cur: EffectivePrefState): void {
  if (cur.mandatory || isSaving(notifType)) return;
  emit('updatePreference', {
    notificationType: notifType,
    inboxEnabled: !cur.inboxEnabled,
    pushEnabled: cur.pushEnabled,
  });
}

function onTogglePush(notifType: string, cur: EffectivePrefState): void {
  if (cur.pushMandatory || !cur.inboxEnabled || isSaving(notifType)) return;
  emit('updatePreference', {
    notificationType: notifType,
    inboxEnabled: cur.inboxEnabled,
    pushEnabled: !cur.pushEnabled,
  });
}

function formatShortTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const today = new Date();
  if (d.toDateString() === today.toDateString()) return `${hh}:${mm}`;
  return `${d.getMonth() + 1}/${d.getDate()} ${hh}:${mm}`;
}
</script>

<template>
  <aside class="xamt-notif-drawer" :aria-label="t('notifications')">
    <!-- Column 1: Vertical header -->
    <header class="xamt-notif-header">
      <span class="xamt-notif-heading mn-text">
        {{ mode === 'preferences' ? t('settings') : t('notifications') }}
      </span>
      <span v-if="mode === 'inbox' && totalUnread > 0" class="xamt-member-count">
        {{ totalUnread > 99 ? '99+' : totalUnread }}
      </span>

      <div class="xamt-notif-header-actions">
        <button
          v-if="mode === 'inbox'"
          type="button"
          class="xamt-icon-btn"
          :title="t('markAllRead')"
          :disabled="totalUnread === 0"
          @click="emit('markAllRead')"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <polyline points="20 6 9 17 4 12" />
            <polyline points="22 10 13.5 18.5 11 16" />
          </svg>
        </button>

        <button
          type="button"
          class="xamt-icon-btn"
          :class="{ active: mode === 'preferences' }"
          :title="mode === 'preferences' ? t('notifications') : t('settings')"
          :aria-pressed="mode === 'preferences'"
          @click="emit('setMode', mode === 'preferences' ? 'inbox' : 'preferences')"
        >
          <svg v-if="mode === 'inbox'" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="3" />
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.85 1 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
          </svg>
          <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <polyline points="15 18 9 12 15 6" />
          </svg>
        </button>

        <button type="button" class="xamt-icon-btn" :aria-label="t('close')" @click="emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
    </header>

    <!-- Mode A: Xamt Notification Inbox -->
    <template v-if="mode === 'inbox'">
      <div class="xamt-notif-list" data-mn-scroll-x>
        <div v-if="loading" class="xamt-notif-empty mn-text">{{ t('loading') }}</div>
        <div v-else-if="items.length === 0" class="xamt-notif-empty mn-text">{{ t('noNotifications') }}</div>

        <article
          v-for="item in items"
          :key="item.notification_id"
          class="xamt-notif-card"
          :class="{ 'is-unread': !item.is_read }"
          @click="emit('openItem', item)"
        >
          <div class="xamt-notif-meta">
            <span v-if="!item.is_read" class="xamt-notif-dot" aria-hidden="true" />
            <span class="xamt-notif-time">{{ formatShortTime(item.created_at) }}</span>
            <button
              type="button"
              class="xamt-notif-del"
              :title="t('delete')"
              @click.stop="emit('deleteItem', item)"
            >
              ×
            </button>
          </div>

          <h4
            class="xamt-notif-title"
            :class="isMongolian(item.title) ? 'mn-text' : 'is-latin'"
          >
            {{ item.title }}
          </h4>

          <p
            v-if="item.body"
            class="xamt-notif-body"
            :class="isMongolian(item.body) ? 'mn-text' : 'is-latin'"
          >
            {{ item.body }}
          </p>
        </article>

        <button
          v-if="hasMore"
          type="button"
          class="xamt-vbtn xamt-notif-more mn-text"
          :disabled="loadingMore"
          @click="emit('loadMore')"
        >
          {{ loadingMore ? '…' : t('loadMore') }}
        </button>
      </div>
    </template>

    <!-- Mode B: Xamt Notification Preferences -->
    <template v-else>
      <div class="xamt-notif-list xamt-pref-list" data-mn-scroll-x>
        <section class="xamt-pref-card is-device-push">
          <div class="xamt-pref-card-head">
            <span class="xamt-pref-badge mn-text">{{ t('pushBadge') }}</span>
            <h4 class="xamt-pref-title mn-text">{{ t('devicePushTitle') }}</h4>
          </div>

          <div class="xamt-pref-switches">
            <p v-if="isIosSafari && !isStandalone" class="xamt-pref-note mn-text">
              {{ t('pushIosHint') }}
            </p>
            <p v-else-if="!pushSupported" class="xamt-pref-note mn-text">
              {{ t('pushUnsupported') }}
            </p>
            <p v-else-if="!pushServerEnabled" class="xamt-pref-note mn-text">
              {{ t('pushNotConfigured') }}
            </p>
            <button
              v-else
              type="button"
              role="switch"
              class="xamt-pref-row"
              :aria-checked="Boolean(pushSubscribed)"
              :disabled="pushBusy || pushPermission === 'denied'"
              @click="emit('togglePush')"
            >
              <span class="xamt-pref-row-label mn-text">
                {{ pushSubscribed ? t('switchOn') : t('switchOff') }}
              </span>
              <span class="xamt-switch" :class="{ 'is-on': pushSubscribed }">
                <span class="xamt-switch-thumb" />
              </span>
            </button>

            <p v-if="pushPermission === 'denied'" class="xamt-sheet-error mn-text">
              {{ t('pushBlocked') }}
            </p>
            <p v-if="pushError" class="xamt-sheet-error" role="alert">
              {{ pushError }}
            </p>

            <button
              v-if="canInstallPwa && !isStandalone"
              type="button"
              class="xamt-vbtn primary mn-text xamt-pwa-install-btn"
              @click="emit('installApp')"
            >
              {{ t('installApp') }}
            </button>
          </div>
        </section>

        <p v-if="prefsError" class="xamt-sheet-error" role="alert">
          {{ prefsError }}
        </p>

        <div v-if="prefsLoading" class="xamt-notif-empty mn-text">
          {{ t('loading') }}
        </div>

        <template v-else>
          <!-- Wildcard '*' master toggle card -->
          <section class="xamt-pref-card is-master">
            <div class="xamt-pref-card-head">
              <span class="xamt-pref-badge mn-text">{{ t('allNotificationsBadge') }}</span>
              <h4 class="xamt-pref-title mn-text">{{ t('allNotificationsTitle') }}</h4>
            </div>

            <div class="xamt-pref-switches">
              <button
                type="button"
                role="switch"
                class="xamt-pref-row"
                :aria-checked="appMasterState.inboxEnabled"
                :disabled="isSaving('*')"
                @click="onToggleInbox('*', appMasterState)"
              >
                <span class="xamt-pref-row-label mn-text">{{ t('prefInbox') }}</span>
                <span class="xamt-switch" :class="{ 'is-on': appMasterState.inboxEnabled }">
                  <span class="xamt-switch-thumb" />
                </span>
              </button>

              <button
                type="button"
                role="switch"
                class="xamt-pref-row"
                :class="{ 'is-dim': !appMasterState.inboxEnabled }"
                :aria-checked="appMasterState.inboxEnabled && appMasterState.pushEnabled"
                :disabled="!appMasterState.inboxEnabled || isSaving('*')"
                @click="onTogglePush('*', appMasterState)"
              >
                <span class="xamt-pref-row-label mn-text">{{ t('prefPush') }}</span>
                <span
                  class="xamt-switch"
                  :class="{ 'is-on': appMasterState.inboxEnabled && appMasterState.pushEnabled }"
                >
                  <span class="xamt-switch-thumb" />
                </span>
              </button>
            </div>
          </section>

          <!-- Per-type override cards -->
          <section
            v-for="meta in XAMT_NOTIFICATION_TYPES"
            :key="meta.type"
            class="xamt-pref-card"
            :class="{
              'is-mandatory': resolvePreference(meta.type).mandatory,
              'is-inherited': resolvePreference(meta.type).inherited,
            }"
          >
            <div class="xamt-pref-card-head">
              <h4 class="xamt-pref-title mn-text">{{ meta.label }}</h4>
              <span
                v-if="resolvePreference(meta.type).mandatory"
                class="xamt-pref-lock mn-text"
              >
                {{ t('prefMandatory') }}
              </span>
              <span
                v-else-if="resolvePreference(meta.type).inherited"
                class="xamt-pref-hint"
              >
                *
              </span>
            </div>

            <div class="xamt-pref-switches">
              <button
                type="button"
                role="switch"
                class="xamt-pref-row"
                :aria-checked="resolvePreference(meta.type).inboxEnabled"
                :disabled="resolvePreference(meta.type).mandatory || isSaving(meta.type)"
                @click="onToggleInbox(meta.type, resolvePreference(meta.type))"
              >
                <span class="xamt-pref-row-label mn-text">{{ t('prefInbox') }}</span>
                <span
                  class="xamt-switch"
                  :class="{
                    'is-on': resolvePreference(meta.type).inboxEnabled,
                    'is-locked': resolvePreference(meta.type).mandatory,
                  }"
                >
                  <span class="xamt-switch-thumb" />
                </span>
              </button>

              <button
                type="button"
                role="switch"
                class="xamt-pref-row"
                :class="{ 'is-dim': !resolvePreference(meta.type).inboxEnabled }"
                :aria-checked="
                  resolvePreference(meta.type).inboxEnabled &&
                  resolvePreference(meta.type).pushEnabled
                "
                :disabled="
                  resolvePreference(meta.type).pushMandatory ||
                  !resolvePreference(meta.type).inboxEnabled ||
                  isSaving(meta.type)
                "
                @click="onTogglePush(meta.type, resolvePreference(meta.type))"
              >
                <span class="xamt-pref-row-label mn-text">{{ t('prefPush') }}</span>
                <span
                  class="xamt-switch"
                  :class="{
                    'is-on':
                      resolvePreference(meta.type).inboxEnabled &&
                      resolvePreference(meta.type).pushEnabled,
                    'is-locked': resolvePreference(meta.type).pushMandatory,
                  }"
                >
                  <span class="xamt-switch-thumb" />
                </span>
              </button>
            </div>
          </section>
        </template>
      </div>
    </template>
  </aside>
</template>
