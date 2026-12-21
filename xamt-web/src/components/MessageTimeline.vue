<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import type { UIMessage } from '@mgl-messaging';
import type { ReactionsMap, ReplyRef, UserProfile, XamtChannel } from '../api/xamt';
import MessageColumn from './MessageColumn.vue';

const GROUP_WINDOW_MS = 5 * 60 * 1000;

const props = defineProps<{
  channel: XamtChannel | null;
  messages: UIMessage[];
  reactionsByMsg: Record<string, ReactionsMap>;
  usersById: Record<string, UserProfile>;
  currentUserId: string;
  highlightedMessageId?: string;
  jumpActive?: boolean;
  jumpHasNewer?: boolean;
  loadOlder: () => Promise<boolean>;
  loadNewer?: () => Promise<boolean>;
  resolveAttachmentURL: (msgId: string, attId: string, variant?: 'medium' | 'thumbnail') => Promise<string>;
}>();

const emit = defineEmits<{
  createServer: [];
  joinServer: [];
  reply: [ref: ReplyRef];
  copy: [text: string];
  toggleReaction: [payload: { messageId: string; emoji: string }];
  retry: [clientMessageId: string];
  recall: [messageId: string];
  openLightbox: [payload: { urls: string[]; index: number }];
  returnToLatest: [];
}>();

const surfaceRef = ref<HTMLElement | null>(null);
const selectedMsgId = ref('');
const highlightedMsgId = ref('');
const isAwayFromLatest = ref(false);
const pendingNewCount = ref(0);

let loadingOlder = false;
let hasMore = true;
let highlightTimer = 0;

function dayKey(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function formatDayLabel(key: string): string {
  const now = new Date();
  const today = dayKey(now.toISOString());
  if (key === today) return 'ᠥᠨᠥᠳᠥᠷ';
  const yesterday = dayKey(new Date(now.getTime() - 86_400_000).toISOString());
  if (key === yesterday) return 'ᠥᠴᠦᠭᠡᠳᠦᠷ';
  return key;
}

const timelineEntries = computed(() =>
  props.messages.map((msg, idx) => {
    const prev = idx > 0 ? props.messages[idx - 1] : null;
    const curDay = dayKey(msg.created_at);
    const prevDay = prev ? dayKey(prev.created_at) : '';
    const dateDivider = curDay && curDay !== prevDay ? formatDayLabel(curDay) : '';

    const grouped =
      !dateDivider &&
      Boolean(prev) &&
      prev!.sender_id === msg.sender_id &&
      prev!.message_type !== 'notice' &&
      msg.message_type !== 'notice' &&
      !prev!.deleted_at &&
      !msg.deleted_at &&
      Math.abs(Date.parse(msg.created_at) - Date.parse(prev!.created_at)) <= GROUP_WINDOW_MS;

    return { msg, grouped, dateDivider };
  }),
);

function scrollToLatest(smooth = false): void {
  const el = surfaceRef.value;
  if (!el) return;
  if (smooth) {
    el.scrollTo({ left: el.scrollWidth, behavior: 'smooth' });
  } else {
    el.scrollLeft = el.scrollWidth;
  }
  isAwayFromLatest.value = false;
  pendingNewCount.value = 0;
}

function jumpToMessage(messageId: string): void {
  const el = surfaceRef.value;
  if (!el) return;
  const target = el.querySelector<HTMLElement>(
    `[data-message-id="${CSS.escape(messageId)}"], [data-msg-id="${CSS.escape(messageId)}"]`,
  );
  if (!target) return;
  target.scrollIntoView({ behavior: 'smooth', inline: 'center', block: 'nearest' });
  highlightedMsgId.value = messageId;
  window.clearTimeout(highlightTimer);
  highlightTimer = window.setTimeout(() => {
    highlightedMsgId.value = '';
  }, 1600);
}

async function handleLoadNewer(): Promise<void> {
  if (!props.loadNewer) return;
  await props.loadNewer();
}

function toggleSelectMessage(messageId: string): void {
  selectedMsgId.value = selectedMsgId.value === messageId ? '' : messageId;
}

async function handleScroll(): Promise<void> {
  const el = surfaceRef.value;
  const targetChannelId = props.channel?.channel_id;
  if (!el || !targetChannelId) return;

  const distFromEnd = el.scrollWidth - (el.scrollLeft + el.clientWidth);
  isAwayFromLatest.value = distFromEnd > 280;
  if (!isAwayFromLatest.value) {
    pendingNewCount.value = 0;
  }

  if (loadingOlder || !hasMore) return;
  if (el.scrollLeft < 80 && props.messages.length > 0) {
    loadingOlder = true;
    const prevWidth = el.scrollWidth;
    const prevLeft = el.scrollLeft;
    try {
      const more = await props.loadOlder();
      if (props.channel?.channel_id !== targetChannelId) return;
      hasMore = more;
      await nextTick();
      if (props.channel?.channel_id !== targetChannelId) return;
      el.scrollLeft = prevLeft + (el.scrollWidth - prevWidth);
    } finally {
      loadingOlder = false;
    }
  }
}

watch(
  () => [props.channel?.channel_id, props.jumpActive] as const,
  async () => {
    hasMore = true;
    selectedMsgId.value = '';
    pendingNewCount.value = 0;
    isAwayFromLatest.value = false;
    await nextTick();
    if (props.jumpActive && props.highlightedMessageId) {
      jumpToMessage(props.highlightedMessageId);
      return;
    }
    if (props.jumpActive) return;
    scrollToLatest();
  },
);

watch(
  () => props.highlightedMessageId,
  async (messageId) => {
    if (!messageId) return;
    await nextTick();
    jumpToMessage(messageId);
  },
);

watch(
  () => props.messages.length,
  async (nextLen, prevLen) => {
    const el = surfaceRef.value;
    if (!el || nextLen <= prevLen) return;
    if (props.jumpActive) return;
    const nearEnd = el.scrollWidth - (el.scrollLeft + el.clientWidth) < 260;
    const newest = props.messages[nextLen - 1];
    if (nearEnd || prevLen === 0 || newest?.sender_id === props.currentUserId) {
      await nextTick();
      scrollToLatest();
    } else {
      pendingNewCount.value += nextLen - prevLen;
      isAwayFromLatest.value = true;
    }
  },
);

onBeforeUnmount(() => {
  window.clearTimeout(highlightTimer);
});
</script>

<template>
  <div class="xamt-timeline-wrap">
    <main
      ref="surfaceRef"
      class="mn-surface xamt-timeline"
      data-mn-drag
      @scroll.passive="handleScroll"
      @click="selectedMsgId = ''"
    >
      <div class="mn-surface-inner mn-columns xamt-timeline-inner">
        <section v-if="!channel" class="xamt-channel-hero xamt-empty-hero">
          <div class="xamt-hero-badge is-script">ᠬ</div>
          <h2 class="xamt-hero-title mn-text">ᠬᠠᠮᠲᠤ</h2>
          <p class="xamt-hero-topic mn-text">ᠰᠧᠷᠸᠧᠷ ᠪᠤᠶᠤ ᠰᠤᠪᠠᠭ ᠰᠣᠩᠭᠣᠭᠠᠷᠠᠢ᠃</p>
          <div class="xamt-empty-actions">
            <button type="button" class="xamt-vbtn primary mn-text" @click.stop="emit('createServer')">
              ᠰᠧᠷᠸᠧᠷ ᠦᠦᠰᠬᠡᠬᠦ
            </button>
            <button type="button" class="xamt-vbtn mn-text" @click.stop="emit('joinServer')">
              ᠤᠷᠢᠯᠭ᠎ᠠ ᠪᠠᠷ ᠣᠷᠣᠬᠤ
            </button>
          </div>
        </section>

        <template v-for="{ msg, grouped, dateDivider } in timelineEntries" :key="msg.message_id">
          <div v-if="dateDivider" class="xamt-date-divider" role="separator">
            <span class="xamt-date-pill mn-text">{{ dateDivider }}</span>
          </div>

          <MessageColumn
            :message="msg"
            :author="usersById[msg.sender_id]"
            :reactions="reactionsByMsg[msg.message_id]"
            :current-user-id="currentUserId"
            :is-mine="msg.sender_id === currentUserId"
            :grouped="grouped"
            :selected="selectedMsgId === msg.message_id"
            :highlighted="highlightedMsgId === msg.message_id || highlightedMessageId === msg.message_id"
            :resolve-attachment-u-r-l="resolveAttachmentURL"
            @select="toggleSelectMessage"
            @reply="emit('reply', $event)"
            @copy="emit('copy', $event)"
            @toggle-reaction="emit('toggleReaction', $event)"
            @jump-to="jumpToMessage"
            @retry="emit('retry', $event)"
            @recall="emit('recall', $event)"
            @open-lightbox="emit('openLightbox', $event)"
          />
        </template>
      </div>
    </main>

    <!-- Floating jump-to-latest pill on the right edge when scrolled into history -->
    <button
      v-if="isAwayFromLatest && channel && !jumpActive"
      type="button"
      class="xamt-jump-latest mn-text"
      title="Jump to latest messages"
      @click="scrollToLatest(true)"
    >
      <span v-if="pendingNewCount > 0" class="xamt-jump-count">{{ pendingNewCount }}</span>
      <span>ᠰᠢᠨ᠎ᠡ</span>
      <svg class="xamt-jump-arrow" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">
        <polyline points="9 18 15 12 9 6" />
      </svg>
    </button>

    <div v-if="jumpActive" class="xamt-history-controls">
      <button
        v-if="jumpHasNewer"
        type="button"
        class="xamt-jump-latest is-history-step mn-text"
        @click="handleLoadNewer"
      >
        <span>ᠳᠠᠷᠠᠭ᠎ᠠ</span>
        <span class="xamt-jump-arrow" aria-hidden="true">→</span>
      </button>
      <button
        type="button"
        class="xamt-jump-latest is-history-return mn-text"
        @click="emit('returnToLatest')"
      >
        <span>ᠰᠡᠭᠦᠯ ᠦᠨ ᠮᠡᠳᠡᠭᠡ</span>
        <span class="xamt-jump-arrow" aria-hidden="true">⇥</span>
      </button>
    </div>
  </div>
</template>
