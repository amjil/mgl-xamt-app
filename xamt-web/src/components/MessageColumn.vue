<script setup lang="ts">
import { computed, reactive, watch } from 'vue';
import { wrapEmoji } from 'mgl-common-ui';
import type { UIMessage } from '@mgl-messaging';
import type { UserProfile } from '../api/xamt';
import { renderSafeRichHtml } from '../utils/richHtml';

const AVATAR_PALETTE = ['#2563eb', '#4f46e5', '#0284c7', '#7c3aed', '#0d9488', '#3b82f6'];

const props = defineProps<{
  message: UIMessage;
  author?: UserProfile;
  isMine: boolean;
  grouped: boolean;
  resolveAttachmentURL: (msgId: string, attId: string, variant?: 'medium' | 'thumbnail') => Promise<string>;
}>();

const emit = defineEmits<{
  retry: [clientMessageId: string];
  recall: [messageId: string];
  previewImage: [url: string];
}>();

const thumbUrls = reactive<Record<string, string>>({});

const isNotice = computed(() => props.message.message_type === 'notice');
const isRecalled = computed(() => Boolean(props.message.deleted_at));

const authorLabel = computed(() => {
  if (isNotice.value) {
    const src = props.message.content?.source;
    return typeof src === 'string' && src ? src.toUpperCase() : 'SYSTEM';
  }
  return props.author?.display_name || props.author?.username || props.message.sender_id.slice(0, 8);
});

const authorInitial = computed(() => Array.from(authorLabel.value.trim())[0]?.toUpperCase() || 'U');

const avatarColor = computed(() => {
  const id = props.message.sender_id || '0';
  let hash = 0;
  for (let i = 0; i < id.length; i++) {
    hash = (hash * 31 + id.charCodeAt(i)) >>> 0;
  }
  return AVATAR_PALETTE[hash % AVATAR_PALETTE.length];
});

const safeBodyHtml = computed(() => {
  const text = typeof props.message.content?.text === 'string' ? props.message.content.text : '';
  return text ? wrapEmoji(text) : '';
});

const safeRichHtml = computed(() => {
  if (props.message.content?.format !== 'mgl-richtext') return '';
  const raw = props.message.content?.html;
  return typeof raw === 'string' && raw ? renderSafeRichHtml(raw) : '';
});

const noticeTitleHtml = computed(() => {
  const title = typeof props.message.content?.title === 'string' ? props.message.content.title : '';
  return title ? wrapEmoji(title) : '';
});

const safeNoticeLink = computed(() => {
  const raw = typeof props.message.content?.link_url === 'string' ? props.message.content.link_url.trim() : '';
  if (!raw) return '';
  try {
    const u = new URL(raw);
    return u.protocol === 'http:' || u.protocol === 'https:' ? raw : '';
  } catch {
    return '';
  }
});

const noticeLinkLabel = computed(() => {
  const lbl = props.message.content?.link_label;
  return typeof lbl === 'string' && lbl.trim() ? lbl : 'ᠨᠡᠭᠡᠭᠡᠬᠦ';
});

const timeText = computed(() => {
  const d = new Date(props.message.created_at);
  return Number.isNaN(d.getTime()) ? '' : d.toTimeString().slice(0, 5);
});

async function loadThumbnails(): Promise<void> {
  if (isRecalled.value || props.message.delivery_status !== 'sent') return;
  for (const att of props.message.attachments) {
    if (att.attachment_type !== 'image' || !att.attachment_id) continue;
    if (att.metadata?.unavailable || thumbUrls[att.attachment_id]) continue;
    try {
      thumbUrls[att.attachment_id] = await props.resolveAttachmentURL(
        props.message.message_id,
        att.attachment_id,
        'thumbnail',
      );
    } catch {
      // Ignore expired/deleted image load errors.
    }
  }
}

watch(
  () => [
    props.message.message_id,
    props.message.delivery_status,
    props.message.deleted_at,
    props.message.attachments.map((a) => `${a.attachment_id ?? ''}:${a.metadata?.unavailable ? 1 : 0}`).join(','),
  ],
  () => {
    void loadThumbnails();
  },
  { immediate: true },
);

async function openImage(attId?: string): Promise<void> {
  if (!attId) return;
  const url = await props.resolveAttachmentURL(props.message.message_id, attId, 'medium');
  emit('previewImage', url);
}

async function downloadFile(attId?: string): Promise<void> {
  if (!attId) return;
  const url = await props.resolveAttachmentURL(props.message.message_id, attId);
  window.open(url, '_blank', 'noopener,noreferrer');
}
</script>

<template>
  <article
    class="xamt-msg-item"
    :class="{
      'is-mine': isMine && !isNotice,
      'is-notice': isNotice,
      'is-grouped': grouped && !isNotice,
    }"
  >
    <!-- Floating Discord-style hover action pill -->
    <div
      v-if="isMine && !isRecalled && message.delivery_status === 'sent' && !isNotice"
      class="xamt-msg-actions"
    >
      <button
        type="button"
        class="xamt-icon-btn danger"
        style="min-width: 1.7rem; height: 1.7rem;"
        title="Recall message"
        @click="emit('recall', message.message_id)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="3 6 5 6 21 6" />
          <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
          <path d="M10 11v6M14 11v6" />
        </svg>
      </button>
    </div>

    <!-- Author avatar + header column (collapsed on grouped continuation messages) -->
    <template v-if="isNotice">
      <div class="xamt-msg-header">
        <span class="xamt-notice-badge">{{ authorLabel }}</span>
        <span class="xamt-msg-time mn-upright">{{ timeText }}</span>
      </div>
    </template>
    <template v-else-if="!grouped">
      <div class="xamt-msg-gutter">
        <div class="xamt-avatar" :style="{ background: avatarColor }">
          {{ authorInitial }}
        </div>
        <div class="xamt-msg-header">
          <span class="xamt-msg-author mn-text">{{ authorLabel }}</span>
          <span class="xamt-msg-time mn-upright">{{ timeText }}</span>
        </div>
      </div>
    </template>

    <!-- Message content columns -->
    <p v-if="isRecalled" class="xamt-msg-recalled mn-text">
      〈 ᠪᠤᠴᠠᠭᠠᠭᠳᠠᠪᠠ 〉
    </p>

    <template v-else>
      <h4 v-if="isNotice && noticeTitleHtml" class="xamt-notice-title mn-text" v-html="noticeTitleHtml" />
      <div v-if="safeRichHtml" class="xamt-rich-render" v-html="safeRichHtml" />
      <p v-else-if="safeBodyHtml" class="xamt-msg-body mn-text" v-html="safeBodyHtml" />

      <a
        v-if="isNotice && safeNoticeLink"
        class="xamt-notice-link mn-text"
        :href="safeNoticeLink"
        target="_blank"
        rel="noopener noreferrer"
      >
        <span>{{ noticeLinkLabel }}</span>
        <span class="mn-upright">↗</span>
      </a>

      <template v-for="att in message.attachments" :key="att.attachment_id || att.storage_file_id">
        <span v-if="att.metadata?.unavailable" class="xamt-msg-recalled mn-text">
          〈 ᠹᠠᠢᠯ ᠤᠰᠠᠳᠬᠠᠭᠳᠠᠪᠠ 〉
        </span>
        <img
          v-else-if="att.attachment_type === 'image' && att.attachment_id && thumbUrls[att.attachment_id]"
          class="xamt-att-img"
          :src="thumbUrls[att.attachment_id]"
          :alt="String(att.metadata?.original_name || 'image')"
          @click="openImage(att.attachment_id)"
        />
        <button
          v-else-if="att.attachment_id"
          type="button"
          class="xamt-att-file mn-text"
          @click="downloadFile(att.attachment_id)"
        >
          <span class="mn-upright">📎</span>
          <span>{{ String(att.metadata?.original_name || 'file') }}</span>
        </button>
      </template>

      <div v-if="message.delivery_status !== 'sent'" class="mn-latin" style="font-size: 11px; color: var(--mn-muted);">
        <span v-if="message.delivery_status === 'queued' || message.delivery_status === 'sending'">…</span>
        <button
          v-else-if="message.delivery_status === 'failed' && message.client_message_id"
          type="button"
          class="xamt-icon-btn bordered danger"
          @click="emit('retry', message.client_message_id)"
        >
          Retry
        </button>
      </div>
    </template>
  </article>
</template>
