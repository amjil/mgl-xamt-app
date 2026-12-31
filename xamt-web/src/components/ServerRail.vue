<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { enhanceSelect, type MnSelectApi } from 'mgl-common-ui';
import type { ConnectionState } from '@mgl-messaging';
import type { UserProfile, XamtServer } from '../api/xamt';
import { t } from '../i18n/mn';

const props = defineProps<{
  servers: XamtServer[];
  activeServerId: string;
  user: UserProfile | null;
  connectionState: ConnectionState;
  notifyByServer?: Record<string, number>;
  unreadByServer?: Record<string, number>;
  totalUnread?: number;
}>();

const emit = defineEmits<{
  select: [serverId: string];
  create: [];
  join: [];
  logout: [];
  openNotifications: [];
}>();

const accountSelectRef = ref<HTMLSelectElement | null>(null);
let selectApi: MnSelectApi | null = null;

function serverInitial(name: string): string {
  return Array.from(name.trim())[0] || 'X';
}

const userInitial = computed(() => {
  const s = (props.user?.display_name || props.user?.username || 'U').trim();
  return Array.from(s)[0]?.toUpperCase() || 'U';
});

const userLabel = computed(() => props.user?.display_name || props.user?.username || 'user');

const statusLabel = computed(() => {
  if (props.connectionState === 'connected') return t('statusConnected');
  if (props.connectionState === 'disconnected') return t('statusDisconnected');
  return t('statusConnecting');
});

function onAccountAction(e: Event): void {
  const sel = e.target as HTMLSelectElement;
  const action = sel.value;
  // Reset back to the disabled header option so the menu action stays clickable.
  sel.value = '';
  if (action === 'logout') {
    emit('logout');
  }
}

watch(
  () => [
    props.user?.display_name,
    props.user?.username,
    props.user?.avatar_url,
    props.connectionState,
  ],
  async () => {
    await nextTick();
    selectApi?.sync();
  },
);

onMounted(() => {
  if (accountSelectRef.value) {
    selectApi = enhanceSelect(accountSelectRef.value, { portal: true });
  }
});

onBeforeUnmount(() => {
  selectApi?.destroy();
  selectApi = null;
});
</script>

<template>
  <aside class="mn-rail xamt-server-rail" :aria-label="t('community')">
    <div class="xamt-server-list">
      <div
        v-for="srv in servers"
        :key="srv.server_id"
        class="xamt-server-slot"
        :class="{ active: srv.server_id === activeServerId }"
      >
        <button
          type="button"
          class="xamt-server-btn"
          :class="{ active: srv.server_id === activeServerId }"
          :title="srv.name"
          @click="emit('select', srv.server_id)"
        >
          <span class="mn-text">{{ serverInitial(srv.name) }}</span>
          <span
            v-if="Math.max(notifyByServer?.[srv.server_id] ?? 0, unreadByServer?.[srv.server_id] ?? 0) > 0"
            class="xamt-server-badge"
            :class="{ 'is-msg': !(notifyByServer?.[srv.server_id] ?? 0) }"
          >
            {{
              Math.max(notifyByServer?.[srv.server_id] ?? 0, unreadByServer?.[srv.server_id] ?? 0) > 99
                ? '99+'
                : Math.max(notifyByServer?.[srv.server_id] ?? 0, unreadByServer?.[srv.server_id] ?? 0)
            }}
          </span>
        </button>
      </div>

      <div class="xamt-rail-divider" />

      <div class="xamt-server-slot">
        <button type="button" class="xamt-server-btn utility" :title="t('createCommunity')" @click="emit('create')">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
            <path d="M12 5v14M5 12h14" />
          </svg>
        </button>
      </div>

      <div class="xamt-server-slot">
        <button type="button" class="xamt-server-btn utility" :title="t('joinByInvite')" @click="emit('join')">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4" />
            <polyline points="10 17 15 12 10 7" />
            <line x1="15" y1="12" x2="3" y2="12" />
          </svg>
        </button>
      </div>
    </div>

    <div class="xamt-rail-notify">
      <button
        type="button"
        class="xamt-server-btn utility xamt-notify-trigger"
        :title="t('notifications')"
        @click="emit('openNotifications')"
      >
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9" />
          <path d="M13.73 21a2 2 0 0 1-3.46 0" />
        </svg>
        <span v-if="(totalUnread ?? 0) > 0" class="xamt-server-badge">
          {{ totalUnread! > 99 ? '99+' : totalUnread }}
        </span>
      </button>
    </div>

    <!-- Bottom user avatar + mgl-common-ui portaled vertical account menu -->
    <div class="xamt-rail-account" :title="`${userLabel}${user?.username ? ` (@${user.username})` : ''}`">
      <div class="xamt-rail-account__avatar-wrap">
        <div
          class="mn-select-host xamt-account-menu"
          data-account-menu
          data-portal
          :data-avatar-url="user?.avatar_url || undefined"
          :data-avatar-initial="userInitial"
          :label="userLabel"
        >
          <select ref="accountSelectRef" aria-label="Account menu" @change="onAccountAction">
            <option value="" disabled selected>{{ userLabel }}</option>
            <option value="__status" disabled>{{ statusLabel }}</option>
            <option value="logout">{{ t('logout') }}</option>
          </select>
        </div>
        <span class="xamt-rail-account__dot" :class="connectionState" :title="statusLabel" />
      </div>
      <span class="xamt-rail-account__name">{{ userLabel }}</span>
    </div>
  </aside>
</template>
