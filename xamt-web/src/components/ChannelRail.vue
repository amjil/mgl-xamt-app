<script setup lang="ts">
import type { XamtChannel, XamtServer } from '../api/xamt';
import { t } from '../i18n/mn';

defineProps<{
  server: XamtServer | null;
  channels: XamtChannel[];
  activeChannelId: string;
  unreadByChannel: Record<string, number>;
  notifyByChannel?: Record<string, number>;
}>();

const emit = defineEmits<{
  select: [channelId: string];
  createChannel: [];
  editChannel: [channel: XamtChannel];
  editServer: [];
  editNickname: [];
  leaveServer: [];
  createInvite: [];
  manageIntegrations: [];
}>();
</script>

<template>
  <aside class="xamt-channel-rail" aria-label="Channels">
    <div class="xamt-channel-body">
      <header class="xamt-server-spine">
        <h2 class="xamt-server-name mn-text" :title="server?.name">{{ server?.name || t('appName') }}</h2>

        <div v-if="server" class="xamt-spine-actions">
          <button
            type="button"
            class="xamt-icon-btn"
            :title="t('editNickname')"
            @click="emit('editNickname')"
          >
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2" />
              <circle cx="12" cy="7" r="4" />
            </svg>
          </button>

          <template v-if="server.my_role === 'owner' || server.my_role === 'admin'">
            <button type="button" class="xamt-icon-btn" :title="t('addChannel')" @click="emit('createChannel')">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
                <path d="M12 5v14M5 12h14" />
              </svg>
            </button>
            <button type="button" class="xamt-icon-btn" :title="t('invite')" @click="emit('createInvite')">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
                <circle cx="9" cy="7" r="4" />
                <line x1="19" y1="8" x2="19" y2="14" />
                <line x1="22" y1="11" x2="16" y2="11" />
              </svg>
            </button>
            <button type="button" class="xamt-icon-btn" :title="t('editCommunity')" @click="emit('editServer')">
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="3" />
                <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.85 1 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
              </svg>
            </button>
          </template>
          <button
            v-else
            type="button"
            class="xamt-icon-btn danger"
            :title="t('leaveCommunity')"
            @click="emit('leaveServer')"
          >
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
              <polyline points="16 17 21 12 16 7" />
              <line x1="21" y1="12" x2="9" y2="12" />
            </svg>
          </button>
        </div>
      </header>

      <div class="xamt-channel-scroll" data-mn-scroll-x>
        <div
          v-for="ch in channels"
          :key="ch.channel_id"
          class="xamt-channel-wrap"
          :class="{ 'is-active': ch.channel_id === activeChannelId }"
        >
          <button
            type="button"
            class="xamt-channel-item"
            :class="{
              active: ch.channel_id === activeChannelId,
              unread: ((notifyByChannel?.[ch.channel_id] ?? 0) + (unreadByChannel[ch.channel_id] ?? 0)) > 0,
            }"
            @click="emit('select', ch.channel_id)"
          >
            <span class="xamt-channel-hash">#</span>
            <span class="xamt-channel-label">{{ ch.name }}</span>
            <span
              v-if="((notifyByChannel?.[ch.channel_id] ?? 0) + (unreadByChannel[ch.channel_id] ?? 0)) > 0"
              class="xamt-unread-dot"
              :class="{ 'is-alert': (notifyByChannel?.[ch.channel_id] ?? 0) > 0 }"
            >
              {{
                (notifyByChannel?.[ch.channel_id] ?? 0) > 0
                  ? (notifyByChannel![ch.channel_id] > 9 ? '9+' : notifyByChannel![ch.channel_id])
                  : (unreadByChannel[ch.channel_id] > 9 ? '9+' : unreadByChannel[ch.channel_id])
              }}
            </span>
          </button>

          <div
            v-if="server && (server.my_role === 'owner' || server.my_role === 'admin') && ch.channel_id === activeChannelId"
            class="xamt-channel-item-actions"
          >
            <button
              type="button"
              class="xamt-channel-edit-btn"
              :title="t('editChannel')"
              @click.stop="emit('editChannel', ch)"
            >
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 20h9" />
                <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
              </svg>
            </button>
            <button
              type="button"
              class="xamt-channel-edit-btn"
              :title="t('eventRoutes')"
              @click.stop="emit('manageIntegrations')"
            >
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" />
              </svg>
            </button>
          </div>
        </div>
      </div>
    </div>
  </aside>
</template>
