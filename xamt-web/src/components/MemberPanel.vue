<script setup lang="ts">
import type { ServerMember } from '../api/xamt';

const PALETTE = ['#2563eb', '#4f46e5', '#0284c7', '#7c3aed', '#0d9488'];

defineProps<{
  members: ServerMember[];
}>();

function colorFor(id: string): string {
  let h = 0;
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0;
  return PALETTE[h % PALETTE.length];
}

function initialFor(m: ServerMember): string {
  return Array.from((m.display_name || m.username || 'U').trim())[0]?.toUpperCase() || 'U';
}
</script>

<template>
  <aside class="xamt-member-panel" aria-label="Server members">
    <div class="xamt-member-header">Members — {{ members.length }}</div>
    <div class="xamt-member-list" data-mn-scroll-y>
      <div v-for="m in members" :key="m.user_id" class="xamt-member-row">
        <div class="xamt-avatar" style="width: 1.75rem; height: 1.75rem; font-size: 11px;" :style="{ background: colorFor(m.user_id) }">
          {{ initialFor(m) }}
        </div>
        <span class="mn-latin" style="font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">
          {{ m.display_name || m.username }}
        </span>
        <span v-if="m.role !== 'member'" class="xamt-role-tag">{{ m.role }}</span>
      </div>
    </div>
  </aside>
</template>
