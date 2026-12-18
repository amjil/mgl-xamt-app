<script setup lang="ts">
import type { ServerMember } from '../api/xamt';

const PALETTE = ['#2563eb', '#4f46e5', '#0284c7', '#7c3aed', '#0d9488'];

const props = defineProps<{
  members: ServerMember[];
  currentUserId: string;
  myRole?: 'owner' | 'admin' | 'member';
}>();

const emit = defineEmits<{
  toggleAdmin: [member: ServerMember];
  kick: [member: ServerMember];
  close: [];
}>();

function colorFor(id: string): string {
  let h = 0;
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0;
  return PALETTE[h % PALETTE.length];
}

function initialFor(m: ServerMember): string {
  return Array.from((m.display_name || m.username || 'U').trim())[0]?.toUpperCase() || 'U';
}

function isMongolian(text: string): boolean {
  return /[\u1800-\u18AF]/.test(text);
}

function canKick(m: ServerMember): boolean {
  if (m.user_id === props.currentUserId || m.role === 'owner') return false;
  if (props.myRole === 'owner') return true;
  return props.myRole === 'admin' && m.role === 'member';
}
</script>

<template>
  <aside class="xamt-member-panel" aria-label="Server members">
    <div class="xamt-member-header">
      <span class="mn-text">ᠭᠡᠰᠢᠭᠦᠳ</span>
      <span class="xamt-member-count">{{ members.length }}</span>
      <button type="button" class="xamt-icon-btn xamt-member-close" aria-label="Close" @click="emit('close')">
        ×
      </button>
    </div>

    <div class="xamt-member-list" data-mn-scroll-x>
      <div v-for="m in members" :key="m.user_id" class="xamt-member-row">
        <div
          class="xamt-avatar xamt-avatar--msg"
          style="width: 1.9rem; height: 1.9rem; font-size: 11px;"
          :style="{ background: colorFor(m.user_id) }"
        >
          {{ initialFor(m) }}
        </div>

        <span
          class="xamt-member-name"
          :class="isMongolian(m.display_name || m.username) ? 'mn-text' : 'xamt-member-latin'"
        >
          {{ m.display_name || m.username }}
        </span>

        <span v-if="m.role !== 'member'" class="xamt-role-tag">{{ m.role }}</span>

        <div v-if="myRole === 'owner' || canKick(m)" class="xamt-member-actions">
          <button
            v-if="myRole === 'owner' && m.user_id !== currentUserId && m.role !== 'owner'"
            type="button"
            class="xamt-icon-btn"
            style="min-width: 1.5rem; height: 1.5rem; font-size: 10px;"
            :title="m.role === 'admin' ? 'Demote to member' : 'Promote to admin'"
            @click="emit('toggleAdmin', m)"
          >
            {{ m.role === 'admin' ? '↓' : '★' }}
          </button>
          <button
            v-if="canKick(m)"
            type="button"
            class="xamt-icon-btn danger"
            style="min-width: 1.5rem; height: 1.5rem; font-size: 12px;"
            title="Remove member"
            @click="emit('kick', m)"
          >
            ×
          </button>
        </div>
      </div>
    </div>
  </aside>
</template>
