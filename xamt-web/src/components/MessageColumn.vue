<script setup lang="ts">
import { computed, reactive, watch } from 'vue';
import { wrapEmoji } from 'mgl-common-ui';
import type { UIMessage } from '@mgl-messaging';
import type { ReplyRef, UserProfile } from '../api/xamt';
import { renderSafeRichHtml } from '../utils/richHtml';

const AVATAR_PALETTE = ['#2563eb', '#4f46e5', '#0284c7', '#7c3aed', '#0d9488', '#3b82f6'];

const props = defineProps<{
  message: UIMessage;
  author?: UserProfile;
  isMine: boolean;
  grouped: boolean;
  selected: boolean;
  highlighted: boolean;
  resolveAttachmentURL: (msgId: string, attId: string, variant?: 'medium' | 'thumbnail') => Promise<string>;
}>();

const emit = defineEmits<{
  select: [messageId: string];
  reply: [ref: ReplyRef];
  copy: [text: string];
  jumpTo: [messageId: string];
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

const plainText = computed(() => {
  const text = props.message.content?.text;
  return typeof text === 'string' ? text : '';
});

const safeBodyHtml = computed(() => (plainText.value ? wrapEmoji(plainText.value) : ''));

const safeRichHtml = computed(() => {
  if (props.message.content?.format !== 'mgl-richtext') return '';
  const raw = props.message.content?.html;
  return typeof raw === 'string' && raw ? renderSafeRichHtml(raw) : '';
});

const replyRef = computed<ReplyRef | null>(() => {
  const raw = props.message.content?.reply_to as Partial<ReplyRef> | undefined;
  if (!raw || typeof raw !== 'object' || typeof raw.message_id !== 'string') return null;
  return {
    message_id: raw.message_id,
    sender_id: typeof raw.sender_id === 'string' ? raw.sender_id : '',
    author_name: typeof raw.author_name === 'string' ? raw.author_name : '',
    excerpt: typeof raw.excerpt === 'string' ? raw.excerpt : '',
  };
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

const canAct = computed(() => !isRecalled.value && props.message.delivery_status === 'sent' && !isNotice.value);

function triggerReply(): void {
  const rawExcerpt = plainText.value || (props.message.attachments.length ? '📎' : '');
  const excerpt = Array.from(rawExcerpt.replace(/\s+/g, ' ').trim()).slice(0, 48).join('');
  emit('reply', {
    message_id: props.message.message_id,
    sender_id: props.message.sender_id,
    author_name: authorLabel.value,
    excerpt,
  });
}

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
  try {
    const url = await props.resolveAttachmentURL(props.message.message_id, attId, 'medium');
    emit('previewImage', url);
  } catch {
    // Attachment may have expired or been deleted.
  }
}

async function downloadFile(attId?: string): Promise<void> {
  if (!attId) return;
  try {
    const url = await props.resolveAttachmentURL(props.message.message_id, attId);
    window.open(url, '_blank', 'noopener,noreferrer');
  } catch {
    // Attachment may have expired or been deleted.
  }
}
</script>

<template>
  <article
    :data-msg-id="message.message_id"
    class="xamt-msg-item"
    :class="{
      'is-mine': isMine && !isNotice,
      'is-notice': isNotice,
      'is-grouped': grouped && !isNotice && !replyRef,
      'is-selected': selected,
      'is-highlighted': highlighted,
    }"
    @click="canAct && emit('select', message.message_id)"
  >
    <!-- Floating Discord-style hover / tap action pill -->
    <div v-if="canAct" class="xamt-msg-actions" @click.stop>
      <button
        type="button"
        class="xamt-icon-btn"
        style="min-width: 1.7rem; height: 1.7rem;"
        title="ᠬᠠᠷᠢᠭᠤᠯᠬᠤ (Reply)"
        @click="triggerReply"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="9 17 4 12 9 7" />
          <path d="M20 18v-2a4 4 0 0 0-4-4H4" />
        </svg>
      </button>

      <button
        v-if="plainText"
        type="button"
        class="xamt-icon-btn"
        style="min-width: 1.7rem; height: 1.7rem;"
        title="ᠬᠠᠭᠤᠯᠬᠤ (Copy)"
        @click="emit('copy', plainText)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
        </svg>
      </button>

      <button
        v-if="isMine"
        type="button"
        class="xamt-icon-btn danger"
        style="min-width: 1.7rem; height: 1.7rem;"
        title="ᠪᠤᠴᠠᠭᠠᠬᠤ (Recall)"
        @click="emit('recall', message.message_id)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="3 6 5 6 21 6" />
          <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
          <path d="M10 11v6M14 11v6" />
        </svg>
      </button>
    </div>

    <!-- Quoted reply reference column -->
    <button
      v-if="replyRef && !isRecalled"
      type="button"
      class="xamt-reply-quote"
      @click.stop="emit('jumpTo', replyRef.message_id)"
    >
      <span class="xamt-reply-quote-author mn-text">{{ replyRef.author_name || '…' }}</span>
      <span v-if="replyRef.excerpt" class="xamt-reply-quote-text mn-text">{{ replyRef.excerpt }}</span>
    </button>

    <!-- Author avatar + header column -->
    <template v-if="isNotice">
      <div class="xamt-msg-header">
        <span class="xamt-notice-badge">{{ authorLabel }}</span>
        <span class="xamt-msg-time mn-upright">{{ timeText }}</span>
      </div>
    </template>
    <template v-else-if="!grouped || replyRef">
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
        @click.stop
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
          @click.stop="openImage(att.attachment_id)"
        />
        <button
          v-else-if="att.attachment_id"
          type="button"
          class="xamt-att-file mn-text"
          @click.stop="downloadFile(att.attachment_id)"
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
          @click.stop="emit('retry', message.client_message_id)"
        >
          Retry
        </button>
      </div>
    </template>
  </article>
</template>
