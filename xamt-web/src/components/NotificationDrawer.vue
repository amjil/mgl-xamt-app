<script setup lang="ts">
import type { NotificationItem } from '../api/notifications';

const APP_TABS = [
  { id: '', label: 'ᠪᠦᠭᠦᠳᠡ' },
  { id: 'xamt', label: 'Xamt' },
  { id: 'nomio', label: 'Nomio' },
  { id: 'zangila', label: 'Zangila' },
];

defineProps<{
  items: NotificationItem[];
  appFilter: string;
  totalUnread: number;
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
}>();

const emit = defineEmits<{
  close: [];
  selectApp: [appId: string];
  openItem: [item: NotificationItem];
  deleteItem: [item: NotificationItem];
  markAllRead: [];
  loadMore: [];
}>();

function isMongolian(text: string): boolean {
  return /[\u1800-\u18AF]/.test(text);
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
    <header class="xamt-notif-header">
      <span class="xamt-notif-heading mn-text">ᠮᠡᠳᠡᠭᠳᠡᠯ</span>
      <span v-if="totalUnread > 0" class="xamt-member-count">
        {{ totalUnread > 99 ? '99+' : totalUnread }}
      </span>

      <div class="xamt-notif-header-actions">
        <button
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

        <button type="button" class="xamt-icon-btn" aria-label="Close" @click="emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
            <line x1="18" y1="6" x2="6" y2="18" />
            <line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
    </header>

    <div class="xamt-notif-tabs">
      <button
        v-for="tab in APP_TABS"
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
  </aside>
</template>
