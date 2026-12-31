<script setup lang="ts">
import type { ServerMember } from '../api/xamt';
import { t } from '../i18n/mn';

const PALETTE = ['#2563eb', '#4f46e5', '#0284c7', '#7c3aed', '#0d9488'];

const props = defineProps<{
  members: ServerMember[];
  currentUserId: string;
  myRole?: 'owner' | 'admin' | 'member';
  busy?: boolean;
}>();

const emit = defineEmits<{
  toggleAdmin: [member: ServerMember];
  kick: [member: ServerMember];
  editNickname: [];
  close: [];
}>();

function colorFor(id: string): string {
  let h = 0;
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0;
  return PALETTE[h % PALETTE.length];
}

function displayLabel(m: ServerMember): string {
  return m.nickname || m.display_name || m.username || 'U';
}

function initialFor(m: ServerMember): string {
  return Array.from(displayLabel(m).trim())[0]?.toUpperCase() || 'U';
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
  <aside class="xamt-member-panel" :aria-label="t('members')">
    <div class="xamt-member-header">
      <span class="mn-text">{{ t('members') }}</span>
      <span class="xamt-member-count">{{ members.length }}</span>
      <button type="button" class="xamt-icon-btn xamt-member-close" :aria-label="t('close')" @click="emit('close')">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <div class="xamt-member-list" data-mn-scroll-x>
      <div v-for="m in members" :key="m.user_id" class="xamt-member-row">
        <div
          class="xamt-avatar xamt-avatar--msg xamt-member-avatar"
          :style="m.avatar_url ? undefined : { background: colorFor(m.user_id) }"
        >
          <img
            v-if="m.avatar_url"
            :src="m.avatar_url"
            class="xamt-avatar-img"
            alt=""
            loading="lazy"
          />
          <span v-else>{{ initialFor(m) }}</span>
        </div>

        <span
          class="xamt-member-name"
          :class="isMongolian(displayLabel(m)) ? 'mn-text' : 'xamt-member-latin'"
        >
          {{ displayLabel(m) }}
        </span>

        <span v-if="m.role !== 'member'" class="xamt-role-tag mn-text" :class="`is-${m.role}`">
          {{ m.role === 'owner' ? t('roleOwner') : t('roleAdmin') }}
        </span>

        <div
          v-if="m.user_id === currentUserId || (myRole === 'owner' && m.role !== 'owner') || canKick(m)"
          class="xamt-member-actions"
        >
          <button
            v-if="m.user_id === currentUserId"
            type="button"
            class="xamt-icon-btn xamt-member-action-btn"
            :disabled="busy"
            :title="t('editNickname')"
            @click="emit('editNickname')"
          >
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 20h9" />
              <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
            </svg>
          </button>

          <button
            v-if="myRole === 'owner' && m.user_id !== currentUserId && m.role !== 'owner'"
            type="button"
            class="xamt-icon-btn xamt-member-action-btn"
            :class="{ active: m.role === 'admin' }"
            :disabled="busy"
            :title="m.role === 'admin' ? t('demoteMember') : t('promoteAdmin')"
            @click="emit('toggleAdmin', m)"
          >
            <svg v-if="m.role === 'admin'" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 5v14" />
              <polyline points="19 12 12 19 5 12" />
            </svg>
            <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2" />
            </svg>
          </button>

          <button
            v-if="canKick(m)"
            type="button"
            class="xamt-icon-btn danger xamt-member-action-btn"
            :disabled="busy"
            :title="t('kickMemberTitle')"
            @click="emit('kick', m)"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M16 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
              <circle cx="8.5" cy="7" r="4" />
              <line x1="18" y1="11" x2="23" y2="11" />
            </svg>
          </button>
        </div>
      </div>
    </div>
  </aside>
</template>
