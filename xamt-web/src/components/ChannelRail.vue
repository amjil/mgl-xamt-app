<script setup lang="ts">
import type { UserProfile, XamtChannel, XamtServer } from '../api/xamt';
import type { ConnectionState } from '@mgl-messaging';

defineProps<{
  server: XamtServer | null;
  channels: XamtChannel[];
  activeChannelId: string;
  user: UserProfile | null;
  connectionState: ConnectionState;
}>();

const emit = defineEmits<{
  select: [channelId: string];
  createChannel: [];
  createInvite: [];
  manageIntegrations: [];
  logout: [];
}>();

function userInitial(u: UserProfile | null): string {
  const s = (u?.display_name || u?.username || 'U').trim();
  return Array.from(s)[0]?.toUpperCase() || 'U';
}
</script>

<template>
  <aside class="xamt-channel-rail" aria-label="Channels">
    <header class="xamt-server-header">
      <h2 class="xamt-server-name mn-text">{{ server?.name || 'ᠬᠠᠮᠲᠤ' }}</h2>

      <div
        v-if="server && (server.my_role === 'owner' || server.my_role === 'admin')"
        class="xamt-header-actions"
      >
        <button type="button" class="xamt-icon-btn" title="New Channel" @click="emit('createChannel')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
            <path d="M12 5v14M5 12h14" />
          </svg>
        </button>
        <button type="button" class="xamt-icon-btn" title="Copy Invite Code" @click="emit('createInvite')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
            <circle cx="9" cy="7" r="4" />
            <line x1="19" y1="8" x2="19" y2="14" />
            <line x1="22" y1="11" x2="16" y2="11" />
          </svg>
        </button>
        <button type="button" class="xamt-icon-btn" title="Event Routes" @click="emit('manageIntegrations')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" />
          </svg>
        </button>
      </div>
    </header>

    <div class="xamt-channel-scroll" data-mn-scroll-x>
      <button
        v-for="ch in channels"
        :key="ch.channel_id"
        type="button"
        class="xamt-channel-item"
        :class="{ active: ch.channel_id === activeChannelId }"
        @click="emit('select', ch.channel_id)"
      >
        <span class="xamt-channel-hash">#</span>
        <span>{{ ch.name }}</span>
      </button>
    </div>

    <footer class="xamt-user-dock">
      <div class="xamt-avatar" style="background: linear-gradient(135deg, #2563eb, #4f46e5);">
        {{ userInitial(user) }}
        <span class="xamt-avatar-dot" :class="connectionState" />
      </div>

      <div class="xamt-user-meta">
        <span class="xamt-user-handle">{{ user?.username || 'user' }}</span>
        <span class="xamt-user-state">{{ connectionState }}</span>
      </div>

      <button type="button" class="xamt-icon-btn danger" title="Sign out" @click="emit('logout')">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
          <polyline points="16 17 21 12 16 7" />
          <line x1="21" y1="12" x2="9" y2="12" />
        </svg>
      </button>
    </footer>
  </aside>
</template>
