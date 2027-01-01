<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { extractVoiceMeta, formatVoiceDuration, isVoiceAttachment, type UIMessage } from '@mgl-messaging';
import type { ReactionsMap, ReplyRef, UserProfile } from '../api/xamt';
import { renderSafeRichHtml, renderSafeTextHtml } from '../utils/richHtml';
import { isRecallWindowOpen } from '../utils/recallWindow';
import { t } from '../i18n/mn';
import VoiceMessageBubble from './VoiceMessageBubble.vue';

const AVATAR_PALETTE = ['#2563eb', '#4f46e5', '#0284c7', '#7c3aed', '#0d9488', '#3b82f6'];
const QUICK_EMOJIS = ['👍', '❤️', '😂', '🎉'];
const LONG_TEXT_THRESHOLD = 400;

const props = defineProps<{
  message: UIMessage;
  author?: UserProfile;
  reactions?: ReactionsMap;
  currentUserId: string;
  isMine: boolean;
  grouped: boolean;
  selected: boolean;
  highlighted: boolean;
  nowMs: number;
  resolveAttachmentURL: (
    msgId: string,
    attId: string,
    variant?: 'medium' | 'thumbnail',
    forceRefresh?: boolean,
  ) => Promise<string>;
}>();

const emit = defineEmits<{
  select: [messageId: string];
  reply: [ref: ReplyRef];
  copy: [text: string];
  toggleReaction: [payload: { messageId: string; emoji: string }];
  jumpTo: [messageId: string];
  retry: [clientMessageId: string];
  recall: [messageId: string];
  openLightbox: [payload: { urls: string[]; index: number }];
}>();

const thumbUrls = reactive<Record<string, string>>({});
const retriedThumbs = new Set<string>();
const expanded = ref(false);

const isNotice = computed(() => props.message.message_type === 'notice');
const noticeEventType = computed(() => {
  const raw = props.message.content?.event_type;
  return typeof raw === 'string' ? raw.trim().toLowerCase() : '';
});
const isAlertNotice = computed(
  () =>
    isNotice.value &&
    (noticeEventType.value.includes('.report.') || noticeEventType.value.endsWith('.report')),
);
const isRecalled = computed(() => Boolean(props.message.deleted_at));

const authorLabel = computed(() => {
  if (isNotice.value) {
    const src = props.message.content?.source;
    return typeof src === 'string' && src ? src.toUpperCase() : t('system');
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

const safeBodyHtml = computed(() => (plainText.value ? renderSafeTextHtml(plainText.value) : ''));

const safeRichHtml = computed(() => {
  if (props.message.content?.format !== 'mgl-richtext') return '';
  const raw = props.message.content?.html;
  return typeof raw === 'string' && raw ? renderSafeRichHtml(raw) : '';
});

const isCollapsible = computed(
  () => !isNotice.value && !isRecalled.value && Array.from(plainText.value).length > LONG_TEXT_THRESHOLD,
);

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
  return title ? renderSafeTextHtml(title) : '';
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
  return typeof lbl === 'string' && lbl.trim() ? lbl : t('open');
});

const timeText = computed(() => {
  const d = new Date(props.message.created_at);
  return Number.isNaN(d.getTime()) ? '' : d.toTimeString().slice(0, 5);
});

const imageAttachments = computed(() =>
  props.message.attachments.filter(
    (att) => att.attachment_type === 'image' && att.attachment_id && !att.metadata?.unavailable,
  ),
);

const voiceAttachments = computed(() =>
  props.message.attachments
    .filter(isVoiceAttachment)
    .map((att) => ({ att, meta: extractVoiceMeta(att, props.message.content) })),
);

const otherAttachments = computed(() =>
  props.message.attachments.filter(
    (att) => Boolean(att.metadata?.unavailable) || (att.attachment_type !== 'image' && !isVoiceAttachment(att)),
  ),
);

function resolveVoiceUrl(msgId: string, attId: string, forceRefresh = false): Promise<string> {
  return props.resolveAttachmentURL(msgId, attId, undefined, forceRefresh);
}

const reactionEntries = computed(() => {
  const map = props.reactions ?? {};
  const ordered = [
    ...QUICK_EMOJIS.filter((e) => (map[e]?.length ?? 0) > 0),
    ...Object.keys(map).filter((e) => !QUICK_EMOJIS.includes(e) && (map[e]?.length ?? 0) > 0),
  ];
  return ordered.map((emoji) => ({
    emoji,
    users: map[emoji] ?? [],
    isMine: (map[emoji] ?? []).includes(props.currentUserId),
  }));
});

const showHeader = computed(() => !props.grouped || isNotice.value || Boolean(replyRef.value));
const canAct = computed(() => !isRecalled.value && props.message.delivery_status === 'sent' && !isNotice.value);
const canRecall = computed(
  () => props.isMine && isRecallWindowOpen(props.message.created_at, props.nowMs),
);

function galleryCountAttr(total: number): string {
  return total > 8 ? 'overflow' : String(Math.max(1, total));
}

function triggerReply(): void {
  const firstVoice = voiceAttachments.value[0];
  const rawExcerpt =
    plainText.value ||
    (firstVoice
      ? `🎤 ${formatVoiceDuration(firstVoice.meta.durationMs)}`
      : props.message.attachments.length
        ? '📎'
        : '');
  const excerpt = Array.from(rawExcerpt.replace(/\s+/g, ' ').trim()).slice(0, 48).join('');
  emit('reply', {
    message_id: props.message.message_id,
    sender_id: props.message.sender_id,
    author_name: authorLabel.value,
    excerpt,
  });
}

function react(emoji: string): void {
  emit('toggleReaction', { messageId: props.message.message_id, emoji });
}

async function loadThumbnails(): Promise<void> {
  if (isRecalled.value || props.message.delivery_status !== 'sent') return;
  for (const att of imageAttachments.value) {
    const id = att.attachment_id!;
    if (thumbUrls[id]) continue;
    try {
      thumbUrls[id] = await props.resolveAttachmentURL(props.message.message_id, id, 'thumbnail');
    } catch {
      // Ignore expired/deleted image load errors.
    }
  }
}

async function handleThumbError(attId?: string): Promise<void> {
  if (!attId || retriedThumbs.has(attId) || isRecalled.value) return;
  retriedThumbs.add(attId);
  try {
    thumbUrls[attId] = await props.resolveAttachmentURL(
      props.message.message_id,
      attId,
      'thumbnail',
      true,
    );
  } catch {
    delete thumbUrls[attId];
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
    retriedThumbs.clear();
    void loadThumbnails();
  },
  { immediate: true },
);

async function openGalleryAt(index: number): Promise<void> {
  const list = imageAttachments.value;
  if (list.length === 0) return;
  const resolved = await Promise.all(
    list.map(async (att) => {
      const id = att.attachment_id!;
      try {
        return await props.resolveAttachmentURL(props.message.message_id, id, 'medium');
      } catch {
        return thumbUrls[id] || '';
      }
    }),
  );
  const validUrls = resolved.filter(Boolean);
  if (validUrls.length > 0) {
    emit('openLightbox', { urls: validUrls, index: Math.min(index, validUrls.length - 1) });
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
    :data-message-id="message.message_id"
    class="xamt-msg-item"
    :class="{
      'is-mine': isMine && !isNotice,
      'is-notice': isNotice,
      'is-notice-alert': isAlertNotice,
      'is-grouped': !showHeader,
      'is-selected': selected,
      'is-highlighted': highlighted,
    }"
    @click.stop="canAct && emit('select', message.message_id)"
  >
    <!-- Unified floating glass Discord action bar: quick reactions + reply / copy / recall -->
    <div v-if="canAct" class="xamt-msg-actions" role="toolbar" @click.stop>
      <button
        v-for="emoji in QUICK_EMOJIS"
        :key="emoji"
        type="button"
        class="xamt-action-emoji"
        :class="{ active: (reactions?.[emoji] ?? []).includes(currentUserId) }"
        :title="`React ${emoji}`"
        @click="react(emoji)"
      >
        {{ emoji }}
      </button>

      <span class="xamt-actions-sep" aria-hidden="true" />

      <button
        type="button"
        class="xamt-icon-btn"
        style="min-width: 1.7rem; height: 1.7rem;"
        :title="t('reply')"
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
        :title="t('copy')"
        @click="emit('copy', plainText)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
        </svg>
      </button>

      <button
        v-if="canRecall"
        type="button"
        class="xamt-icon-btn danger"
        style="min-width: 1.7rem; height: 1.7rem;"
        :title="t('recall')"
        @click="emit('recall', message.message_id)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="3 6 5 6 21 6" />
          <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
          <path d="M10 11v6M14 11v6" />
        </svg>
      </button>
    </div>

    <!-- Top avatar slot (same footprint spacer on grouped messages for crisp top alignment) -->
    <div class="xamt-msg-head-slot">
      <div v-if="isNotice" class="xamt-notice-icon" :class="{ 'is-alert': isAlertNotice }">
        {{ isAlertNotice ? '⚑' : '⚡' }}
      </div>
      <div
        v-else-if="showHeader"
        class="xamt-avatar xamt-avatar--msg"
        :style="author?.avatar_url ? undefined : { background: avatarColor }"
      >
        <img
          v-if="author?.avatar_url"
          :src="author.avatar_url"
          class="xamt-avatar-img"
          alt=""
          loading="lazy"
        />
        <span v-else>{{ authorInitial }}</span>
      </div>
      <span v-else class="xamt-msg-time xamt-msg-time--hover">{{ timeText }}</span>
    </div>

    <!-- Body columns flowing left -> right below the avatar slot -->
    <div class="xamt-msg-body-col">
      <!-- Quoted reply strip -->
      <button
        v-if="replyRef && !isRecalled"
        type="button"
        class="xamt-reply-quote"
        @click.stop="emit('jumpTo', replyRef.message_id)"
      >
        <span class="xamt-reply-quote-mark">↳</span>
        <span class="xamt-reply-quote-author mn-text">{{ replyRef.author_name || '…' }}</span>
        <span v-if="replyRef.excerpt" class="xamt-reply-quote-text mn-text">{{ replyRef.excerpt }}</span>
      </button>

      <!-- Author + sideways timestamp column -->
      <header v-if="showHeader" class="xamt-msg-header">
        <span v-if="isNotice" class="xamt-notice-badge" :class="{ 'mn-text': authorLabel === t('system') }">{{ authorLabel }}</span>
        <span v-else class="xamt-msg-author mn-text">{{ authorLabel }}</span>
        <time class="xamt-msg-time" :datetime="message.created_at">{{ timeText }}</time>
      </header>

      <!-- Recalled tombstone -->
      <p v-if="isRecalled" class="xamt-msg-recalled mn-text">
        {{ t('recalled') }}
      </p>

      <template v-else>
        <h4 v-if="isNotice && noticeTitleHtml" class="xamt-notice-title mn-text" v-html="noticeTitleHtml" />

        <!-- Text / Rich-text content with long-message collapse mask -->
        <div
          v-if="safeRichHtml || safeBodyHtml"
          class="xamt-msg-content-wrap"
          :class="{ 'is-collapsible': isCollapsible }"
        >
          <div
            class="xamt-text-body"
            :class="{ 'is-collapsed': isCollapsible && !expanded }"
          >
            <div v-if="safeRichHtml" class="xamt-rich-render" v-html="safeRichHtml" />
            <p v-else class="xamt-msg-body mn-text" v-html="safeBodyHtml" />
          </div>

          <div
            v-if="isCollapsible"
            class="xamt-read-more-mask"
            :class="{ 'is-expanded': expanded }"
          >
            <button
              type="button"
              class="xamt-read-more-btn mn-text"
              @click.stop="expanded = !expanded"
            >
              {{ expanded ? t('collapse') : t('expand') }}
            </button>
          </div>
        </div>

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

        <!-- Multi-image vertical-lr photo mosaic -->
        <div
          v-if="imageAttachments.length > 0"
          class="xamt-media-grid"
          :data-count="galleryCountAttr(imageAttachments.length)"
        >
          <button
            v-for="(att, idx) in imageAttachments.slice(0, 8)"
            :key="att.attachment_id"
            type="button"
            class="xamt-media-grid__cell"
            @click.stop="openGalleryAt(idx)"
          >
            <img
              v-if="thumbUrls[att.attachment_id!]"
              :src="thumbUrls[att.attachment_id!]"
              :alt="String(att.metadata?.original_name || 'image')"
              loading="lazy"
              @error="handleThumbError(att.attachment_id)"
            />
            <span v-else class="xamt-media-grid__placeholder" />
            <span v-if="imageAttachments.length > 8 && idx === 7" class="xamt-media-grid__more">
              +{{ imageAttachments.length - 8 }}
            </span>
          </button>
        </div>

        <!-- Voice message bubbles -->
        <VoiceMessageBubble
          v-for="{ att, meta } in voiceAttachments"
          :key="att.attachment_id || att.storage_file_id"
          :message-id="message.message_id"
          :attachment-id="att.attachment_id"
          :duration-ms="meta.durationMs"
          :waveform="meta.waveform"
          :is-mine="isMine"
          :sending="message.delivery_status !== 'sent' || !att.attachment_id"
          :resolve-url="resolveVoiceUrl"
        />

        <!-- Non-image or unavailable attachments -->
        <template v-for="att in otherAttachments" :key="att.attachment_id || att.storage_file_id">
          <span v-if="att.metadata?.unavailable" class="xamt-msg-recalled mn-text">
            {{ t('fileDeleted') }}
          </span>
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

        <!-- Active reactions strip (only rendered when message has >= 1 reaction) -->
        <div v-if="reactionEntries.length > 0" class="xamt-reactions" @click.stop>
          <button
            v-for="item in reactionEntries"
            :key="item.emoji"
            type="button"
            class="xamt-reaction"
            :class="{ 'is-mine': item.isMine }"
            :data-digits="String(item.users.length).length"
            :title="`${item.emoji} ${item.users.length}`"
            @click="react(item.emoji)"
          >
            <span class="xamt-reaction__emoji">{{ item.emoji }}</span>
            <span class="xamt-reaction__count">{{ item.users.length }}</span>
          </button>
        </div>

        <div v-if="message.delivery_status !== 'sent'" class="mn-latin" style="font-size: 11px; color: var(--mn-muted);">
          <span v-if="message.delivery_status === 'queued' || message.delivery_status === 'sending'">…</span>
          <button
            v-else-if="message.delivery_status === 'failed' && message.client_message_id"
            type="button"
            class="xamt-icon-btn bordered danger xamt-retry-btn mn-text"
            @click.stop="emit('retry', message.client_message_id)"
          >
            {{ t('retry') }}
          </button>
        </div>
      </template>
    </div>
  </article>
</template>
