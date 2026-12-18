<script setup lang="ts">
import type { XamtServer } from '../api/xamt';

defineProps<{
  servers: XamtServer[];
  activeServerId: string;
}>();

const emit = defineEmits<{
  select: [serverId: string];
  create: [];
  join: [];
}>();

function serverInitial(name: string): string {
  return Array.from(name.trim())[0] || 'X';
}
</script>

<template>
  <aside class="mn-rail xamt-server-rail" aria-label="Servers">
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
      </button>
    </div>

    <div class="xamt-rail-divider" />

    <div class="xamt-server-slot">
      <button type="button" class="xamt-server-btn utility" title="Create Server" @click="emit('create')">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
          <path d="M12 5v14M5 12h14" />
        </svg>
      </button>
    </div>

    <div class="xamt-server-slot">
      <button type="button" class="xamt-server-btn utility" title="Join via Invite Code" @click="emit('join')">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4" />
          <polyline points="10 17 15 12 10 7" />
          <line x1="15" y1="12" x2="3" y2="12" />
        </svg>
      </button>
    </div>
  </aside>
</template>
