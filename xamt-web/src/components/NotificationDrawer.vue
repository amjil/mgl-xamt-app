<script setup lang="ts">
import { computed } from 'vue';
import type { NotificationItem } from '../api/notifications';
import type {
  EffectivePrefState,
  NotificationDrawerMode,
} from '../composables/useNotifications';

interface PrefTypeMeta {
  type: string;
  label: string;
  code: string;
}

const INBOX_APP_TABS = [
  { id: '', label: 'ᠪᠦᠭᠦᠳᠡ' },
  { id: 'xamt', label: 'Xamt' },
  { id: 'zuno', label: 'Zuno' },
  { id: 'nomio', label: 'Nomio' },
  { id: 'zangila', label: 'Zangila' },
  { id: 'amjil', label: 'Amjil' },
];

const PREF_APP_TABS = [
  { id: 'xamt', label: 'Xamt' },
  { id: 'zuno', label: 'Zuno' },
  { id: 'nomio', label: 'Nomio' },
  { id: 'zangila', label: 'Zangila' },
  { id: 'amjil', label: 'Amjil' },
];

const APP_NOTIFICATION_TYPES: Record<string, PrefTypeMeta[]> = {
  xamt: [
    { type: 'message.mention', label: '@ ᠳᠤᠷᠠᠳᠬᠤ', code: 'message.mention' },
    { type: 'message.reply', label: 'ᠬᠠᠷᠢᠭᠤᠯᠬᠤ', code: 'message.reply' },
    { type: 'conversation.invite', label: 'ᠤᠷᠢᠯᠭ᠎ᠠ', code: 'conversation.invite' },
  ],
  zuno: [
    { type: 'social.follow', label: 'ᠳᠠᠭᠠᠬᠤ', code: 'social.follow' },
    { type: 'social.like', label: 'ᠲᠠᠭᠠᠯᠠᠬᠤ', code: 'social.like' },
    { type: 'social.reply', label: 'ᠬᠠᠷᠢᠭᠤᠯᠬᠤ', code: 'social.reply' },
    { type: 'social.repost', label: 'ᠳᠠᠮᠵᠢᠭᠤᠯᠬᠤ', code: 'social.repost' },
    { type: 'social.mention', label: '@ ᠳᠤᠷᠠᠳᠬᠤ', code: 'social.mention' },
  ],
  nomio: [
    { type: 'content.published', label: 'ᠨᠡᠢᠲᠡᠯᠡᠭᠰᠡᠨ', code: 'content.published' },
    { type: 'content.reviewed', label: 'ᠬᠢᠨᠠᠯᠲᠠ', code: 'content.reviewed' },
  ],
  zangila: [
    { type: 'social.follow', label: 'ᠳᠠᠭᠠᠬᠤ', code: 'social.follow' },
    { type: 'social.like', label: 'ᠲᠠᠭᠠᠯᠠᠬᠤ', code: 'social.like' },
    { type: 'social.comment', label: 'ᠰᠡᠳᠬᠢᠭᠳᠡᠯ', code: 'social.comment' },
    { type: 'social.reply', label: 'ᠬᠠᠷᠢᠭᠤᠯᠬᠤ', code: 'social.reply' },
    { type: 'social.mention', label: '@ ᠳᠤᠷᠠᠳᠬᠤ', code: 'social.mention' },
  ],
  amjil: [
    { type: 'system.announcement', label: 'ᠰᠢᠰᠲ᠋ᠧᠮ ᠦᠨ ᠵᠠᠷ', code: 'system.announcement' },
    { type: 'security.alert', label: 'ᠠᠶᠤᠯᠭᠦᠢ ᠶᠢᠨ ᠰᠡᠷᠡᠮᠵᠢᠯᠡᠭᠦᠯᠭᠡ', code: 'security.alert' },
  ],
};

const props = defineProps<{
  mode: NotificationDrawerMode;
  items: NotificationItem[];
  appFilter: string;
  prefApp: string;
  totalUnread: number;
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
  prefsLoading: boolean;
  prefsError: string;
  savingPrefKeys: Record<string, boolean>;
  resolvePreference: (appId: string, notificationType: string) => EffectivePrefState;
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
  selectApp: [appId: string];
  selectPrefApp: [appId: string];
  openItem: [item: NotificationItem];
  deleteItem: [item: NotificationItem];
  markAllRead: [];
  loadMore: [];
  updatePreference: [
    payload: {
      appId: string;
      notificationType: string;
      inboxEnabled: boolean;
      pushEnabled: boolean;
    },
  ];
  togglePush: [];
  installApp: [];
}>();

const currentAppTypes = computed<PrefTypeMeta[]>(
  () => APP_NOTIFICATION_TYPES[props.prefApp] ?? [],
);

const appMasterState = computed(() => props.resolvePreference(props.prefApp, '*'));

function isMongolian(text: string): boolean {
  return /[\u1800-\u18AF]/.test(text);
}

function isSaving(appId: string, notifType: string): boolean {
  return Boolean(props.savingPrefKeys[`${appId}:${notifType}`]);
}

function onToggleInbox(notifType: string, cur: EffectivePrefState): void {
  if (cur.mandatory || isSaving(props.prefApp, notifType)) return;
  emit('updatePreference', {
    appId: props.prefApp,
    notificationType: notifType,
    inboxEnabled: !cur.inboxEnabled,
    pushEnabled: cur.pushEnabled,
  });
}

function onTogglePush(notifType: string, cur: EffectivePrefState): void {
  if (cur.pushMandatory || !cur.inboxEnabled || isSaving(props.prefApp, notifType)) return;
  emit('updatePreference', {
    appId: props.prefApp,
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
  <aside class="xamt-notif-drawer" aria-label="Notifications">
    <!-- Column 1: Vertical header -->
    <header class="xamt-notif-header">
      <span class="xamt-notif-heading mn-text">
        {{ mode === 'preferences' ? 'ᠲᠣᠬᠢᠷᠠᠭᠤᠯᠭ᠎ᠠ' : 'ᠮᠡᠳᠡᠭᠳᠡᠯ' }}
      </span>
      <span v-if="mode === 'inbox' && totalUnread > 0" class="xamt-member-count">
        {{ totalUnread > 99 ? '99+' : totalUnread }}
      </span>

      <div class="xamt-notif-header-actions">
        <button
          v-if="mode === 'inbox'"
          type="button"
          class="xamt-icon-btn"
          title="Mark all as read"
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
          :title="mode === 'preferences' ? 'Back to inbox' : 'Notification preferences'"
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

        <button type="button" class="xamt-icon-btn" aria-label="Close" @click="emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
    </header>

    <!-- Mode A: Notification Inbox -->
    <template v-if="mode === 'inbox'">
      <div class="xamt-notif-tabs">
        <button
          v-for="tab in INBOX_APP_TABS"
          :key="tab.id || 'all'"
          type="button"
          class="xamt-notif-tab"
          :class="[
            { active: appFilter === tab.id },
            isMongolian(tab.label) ? 'mn-text' : 'is-latin',
          ]"
          @click="emit('selectApp', tab.id)"
        >
          {{ tab.label }}
        </button>
      </div>

      <div class="xamt-notif-list" data-mn-scroll-x>
        <div v-if="loading" class="xamt-notif-empty mn-text">ᠠᠴᠢᠶᠠᠯᠠᠵᠤ ᠪᠠᠢᠨ᠎ᠠ…</div>
        <div v-else-if="items.length === 0" class="xamt-notif-empty mn-text">ᠮᠡᠳᠡᠭᠳᠡᠯ ᠦᠭᠡᠢ</div>

        <article
          v-for="item in items"
          :key="item.notification_id"
          class="xamt-notif-card"
          :class="{ 'is-unread': !item.is_read }"
          @click="emit('openItem', item)"
        >
          <div class="xamt-notif-meta">
            <span v-if="!item.is_read" class="xamt-notif-dot" aria-hidden="true" />
            <span class="xamt-notif-app">{{ item.app_id }}</span>
            <span class="xamt-notif-time">{{ formatShortTime(item.created_at) }}</span>
            <button
              type="button"
              class="xamt-notif-del"
              title="Delete"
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
          {{ loadingMore ? '…' : 'ᠨᠡᠮᠡᠵᠦ ᠦᠵᠡᠬᠦ' }}
        </button>
      </div>
    </template>

    <!-- Mode B: Application & Type Notification Preferences -->
    <template v-else>
      <div class="xamt-notif-tabs">
        <button
          v-for="tab in PREF_APP_TABS"
          :key="tab.id"
          type="button"
          class="xamt-notif-tab is-latin"
          :class="{ active: prefApp === tab.id }"
          @click="emit('selectPrefApp', tab.id)"
        >
          {{ tab.label }}
        </button>
      </div>

      <div class="xamt-notif-list xamt-pref-list" data-mn-scroll-x>
        <p v-if="prefsError" class="xamt-sheet-error" role="alert">
          {{ prefsError }}
        </p>

        <div v-if="prefsLoading" class="xamt-notif-empty mn-text">
          ᠠᠴᠢᠶᠠᠯᠠᠵᠤ ᠪᠠᠢᠨ᠎ᠠ…
        </div>

        <template v-else>
          <section class="xamt-pref-card is-device-push">
            <div class="xamt-pref-card-head">
              <span class="xamt-pref-badge">WEB PUSH</span>
              <h4 class="xamt-pref-title mn-text">ᠲᠥᠬᠥᠭᠡᠷᠦᠮᠵᠢ ᠶᠢᠨ ᠲᠦᠯᠬᠢᠯᠲᠡ</h4>
            </div>

            <div class="xamt-pref-switches">
              <p v-if="isIosSafari && !isStandalone" class="xamt-pref-note">
                iOS: Share → Add to Home Screen
              </p>
              <p v-else-if="!pushSupported" class="xamt-pref-note">
                Push unsupported
              </p>
              <p v-else-if="!pushServerEnabled" class="xamt-pref-note">
                mgl-push not configured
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
                  {{ pushSubscribed ? 'ᠨᠡᠭᠡᠭᠡᠯᠲᠡᠲᠡᠢ' : 'ᠬᠠᠭᠠᠯᠲᠠᠲᠠᠢ' }}
                </span>
                <span class="xamt-switch" :class="{ 'is-on': pushSubscribed }">
                  <span class="xamt-switch-thumb" />
                </span>
              </button>

              <p v-if="pushPermission === 'denied'" class="xamt-sheet-error">
                Permission blocked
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
                ᠠᠫᠫ ᠰᠠᠭᠤᠯᠭᠠᠬᠤ
              </button>
            </div>
          </section>

          <!-- App-level wildcard '*' master toggle card -->
          <section class="xamt-pref-card is-master">
            <div class="xamt-pref-card-head">
              <span class="xamt-pref-badge">{{ prefApp.toUpperCase() }} · *</span>
              <h4 class="xamt-pref-title mn-text">ᠪᠦᠬᠦ ᠮᠡᠳᠡᠭᠳᠡᠯ</h4>
            </div>

            <div class="xamt-pref-switches">
              <button
                type="button"
                role="switch"
                class="xamt-pref-row"
                :aria-checked="appMasterState.inboxEnabled"
                :disabled="isSaving(prefApp, '*')"
                @click="onToggleInbox('*', appMasterState)"
              >
                <span class="xamt-pref-row-label mn-text">ᠬᠠᠢᠷᠴᠠᠭ</span>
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
                :disabled="!appMasterState.inboxEnabled || isSaving(prefApp, '*')"
                @click="onTogglePush('*', appMasterState)"
              >
                <span class="xamt-pref-row-label mn-text">ᠲᠦᠯᠬᠢᠯᠲᠡ</span>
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
            v-for="meta in currentAppTypes"
            :key="`${prefApp}:${meta.type}`"
            class="xamt-pref-card"
            :class="{
              'is-mandatory': resolvePreference(prefApp, meta.type).mandatory,
              'is-inherited': resolvePreference(prefApp, meta.type).inherited,
            }"
          >
            <div class="xamt-pref-card-head">
              <span class="xamt-pref-code">{{ meta.code }}</span>
              <h4 class="xamt-pref-title mn-text">{{ meta.label }}</h4>
              <span
                v-if="resolvePreference(prefApp, meta.type).mandatory"
                class="xamt-pref-lock mn-text"
              >
                ᠬᠠᠭᠠᠵᠤ ᠪᠣᠯᠬᠤ ᠦᠭᠡᠢ
              </span>
              <span
                v-else-if="resolvePreference(prefApp, meta.type).inherited"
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
                :aria-checked="resolvePreference(prefApp, meta.type).inboxEnabled"
                :disabled="
                  resolvePreference(prefApp, meta.type).mandatory ||
                  isSaving(prefApp, meta.type)
                "
                @click="onToggleInbox(meta.type, resolvePreference(prefApp, meta.type))"
              >
                <span class="xamt-pref-row-label mn-text">ᠬᠠᠢᠷᠴᠠᠭ</span>
                <span
                  class="xamt-switch"
                  :class="{
                    'is-on': resolvePreference(prefApp, meta.type).inboxEnabled,
                    'is-locked': resolvePreference(prefApp, meta.type).mandatory,
                  }"
                >
                  <span class="xamt-switch-thumb" />
                </span>
              </button>

              <button
                type="button"
                role="switch"
                class="xamt-pref-row"
                :class="{ 'is-dim': !resolvePreference(prefApp, meta.type).inboxEnabled }"
                :aria-checked="
                  resolvePreference(prefApp, meta.type).inboxEnabled &&
                  resolvePreference(prefApp, meta.type).pushEnabled
                "
                :disabled="
                  resolvePreference(prefApp, meta.type).pushMandatory ||
                  !resolvePreference(prefApp, meta.type).inboxEnabled ||
                  isSaving(prefApp, meta.type)
                "
                @click="onTogglePush(meta.type, resolvePreference(prefApp, meta.type))"
              >
                <span class="xamt-pref-row-label mn-text">ᠲᠦᠯᠬᠢᠯᠲᠡ</span>
                <span
                  class="xamt-switch"
                  :class="{
                    'is-on':
                      resolvePreference(prefApp, meta.type).inboxEnabled &&
                      resolvePreference(prefApp, meta.type).pushEnabled,
                    'is-locked': resolvePreference(prefApp, meta.type).pushMandatory,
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
