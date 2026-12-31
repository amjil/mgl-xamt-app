<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { UIMessage } from '@mgl-messaging';
import type { ReactionsMap, ReplyRef, UserProfile, XamtChannel } from '../api/xamt';
import { RECALL_WINDOW_MS } from '../utils/recallWindow';
import { t } from '../i18n/mn';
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
  resolveAttachmentURL: (msgId: string, attId: string, variant?: 'medium' | 'thumbnail', forceRefresh?: boolean) => Promise<string>;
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
  jumpToRemote: [messageId: string];
}>();

const surfaceRef = ref<HTMLElement | null>(null);
const selectedMsgId = ref('');
const highlightedMsgId = ref('');
const isAwayFromLatest = ref(false);
const pendingNewCount = ref(0);
const nowMs = ref(Date.now());
let recallExpireTimer = 0;

function scheduleNextRecallExpiry(): void {
  window.clearTimeout(recallExpireTimer);
  recallExpireTimer = 0;
  const now = Date.now();
  let nextExpiry = Number.POSITIVE_INFINITY;

  for (const m of props.messages) {
    if (
      m.sender_id !== props.currentUserId ||
      m.deleted_at ||
      m.delivery_status !== 'sent'
    ) {
      continue;
    }
    const createdMs = Date.parse(m.created_at);
    if (Number.isNaN(createdMs)) continue;
    const exp = createdMs + RECALL_WINDOW_MS;
    if (exp > now && exp < nextExpiry) {
      nextExpiry = exp;
    }
  }

  if (Number.isFinite(nextExpiry)) {
    recallExpireTimer = window.setTimeout(() => {
      nowMs.value = Date.now();
      scheduleNextRecallExpiry();
    }, Math.max(50, nextExpiry - now + 60));
  }
}

let loadingOlder = false;
let hasMore = true;
let highlightTimer = 0;
let lastTailMessageId = '';
let lastMessageCount = 0;

function dayKey(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function formatDayLabel(key: string): string {
  const now = new Date();
  const today = dayKey(now.toISOString());
  if (key === today) return t('today');
  const yesterday = dayKey(new Date(now.getTime() - 86_400_000).toISOString());
  if (key === yesterday) return t('yesterday');
  return key;
}

interface TimelineEntry {
  msg: UIMessage;
  grouped: boolean;
}

interface DayGroup {
  key: string;
  dateLabel: string;
  entries: TimelineEntry[];
}

const dayGroups = computed<DayGroup[]>(() => {
  const groups: DayGroup[] = [];
  const seenKeys = new Map<string, number>();
  let prevMsg: UIMessage | null = null;
  let prevDay = '';

  for (const msg of props.messages) {
    const curDay = dayKey(msg.created_at);
    const isNewDay = groups.length === 0 || (curDay !== '' && curDay !== prevDay);

    if (isNewDay) {
      const baseKey = curDay || `msg:${msg.message_id}`;
      const count = seenKeys.get(baseKey) ?? 0;
      seenKeys.set(baseKey, count + 1);
      groups.push({
        key: count === 0 ? baseKey : `${baseKey}#${count}`,
        dateLabel: curDay ? formatDayLabel(curDay) : '',
        entries: [],
      });
    }

    const grouped =
      !isNewDay &&
      Boolean(prevMsg) &&
      prevMsg!.sender_id === msg.sender_id &&
      prevMsg!.message_type !== 'notice' &&
      msg.message_type !== 'notice' &&
      !prevMsg!.deleted_at &&
      !msg.deleted_at &&
      Math.abs(Date.parse(msg.created_at) - Date.parse(prevMsg!.created_at)) <= GROUP_WINDOW_MS;

    groups[groups.length - 1].entries.push({ msg, grouped });
    prevMsg = msg;
    if (curDay) prevDay = curDay;
  }

  return groups;
});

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

function jumpToMessage(messageId: string, allowRemote = false): void {
  const el = surfaceRef.value;
  if (!el) return;
  const target = el.querySelector<HTMLElement>(
    `[data-message-id="${CSS.escape(messageId)}"], [data-msg-id="${CSS.escape(messageId)}"]`,
  );
  if (!target) {
    if (allowRemote) emit('jumpToRemote', messageId);
    return;
  }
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
    lastMessageCount = props.messages.length;
    lastTailMessageId = props.messages[props.messages.length - 1]?.message_id ?? '';
    await nextTick();
    if (props.jumpActive && props.highlightedMessageId) {
      jumpToMessage(props.highlightedMessageId, false);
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
    jumpToMessage(messageId, false);
  },
);

watch(
  () => [
    props.messages.length,
    props.messages[props.messages.length - 1]?.message_id ?? '',
  ] as const,
  async ([nextLen, nextTailId]) => {
    const prevLen = lastMessageCount;
    const prevTailId = lastTailMessageId;
    lastMessageCount = nextLen;
    lastTailMessageId = nextTailId;

    const el = surfaceRef.value;
    if (!el || nextLen === 0 || props.jumpActive) return;

    // Initial load into an empty timeline
    if (prevLen === 0 || !prevTailId) {
      await nextTick();
      scrollToLatest();
      return;
    }

    // Identical tail message means older history was prepended (or existing rows edited)
    if (nextTailId === prevTailId) return;

    const prevTailIdx = props.messages.findIndex((m) => m.message_id === prevTailId);
    const addedAtTail = prevTailIdx >= 0 ? nextLen - 1 - prevTailIdx : Math.max(0, nextLen - prevLen);
    const nearEnd = el.scrollWidth - (el.scrollLeft + el.clientWidth) < 260;
    const newest = props.messages[nextLen - 1];

    if (nearEnd || newest?.sender_id === props.currentUserId) {
      await nextTick();
      scrollToLatest();
    } else if (addedAtTail > 0) {
      pendingNewCount.value += addedAtTail;
      isAwayFromLatest.value = true;
    }
  },
);

watch(
  () => [props.channel?.channel_id, props.messages.length, props.messages[props.messages.length - 1]?.message_id],
  () => {
    nowMs.value = Date.now();
    scheduleNextRecallExpiry();
  },
  { immediate: true },
);

onMounted(() => {
  nowMs.value = Date.now();
  scheduleNextRecallExpiry();
});

onBeforeUnmount(() => {
  window.clearTimeout(highlightTimer);
  window.clearTimeout(recallExpireTimer);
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
          <h2 class="xamt-hero-title mn-text">{{ t('appName') }}</h2>
          <p class="xamt-hero-topic mn-text">{{ t('selectCommunityHint') }}</p>
          <div class="xamt-empty-actions">
            <button type="button" class="xamt-vbtn primary mn-text" @click.stop="emit('createServer')">
              {{ t('createCommunity') }}
            </button>
            <button type="button" class="xamt-vbtn mn-text" @click.stop="emit('joinServer')">
              {{ t('joinByInvite') }}
            </button>
          </div>
        </section>

        <section
          v-for="group in dayGroups"
          :key="group.key"
          class="xamt-day-group"
        >
          <div v-if="group.dateLabel" class="xamt-date-divider" role="separator">
            <span class="xamt-date-pill mn-text">{{ group.dateLabel }}</span>
          </div>

          <MessageColumn
            v-for="{ msg, grouped } in group.entries"
            :key="msg.message_id"
            :message="msg"
            :author="usersById[msg.sender_id]"
            :reactions="reactionsByMsg[msg.message_id]"
            :current-user-id="currentUserId"
            :is-mine="msg.sender_id === currentUserId"
            :grouped="grouped"
            :selected="selectedMsgId === msg.message_id"
            :highlighted="highlightedMsgId === msg.message_id || highlightedMessageId === msg.message_id"
            :now-ms="nowMs"
            :resolve-attachment-u-r-l="resolveAttachmentURL"
            @select="toggleSelectMessage"
            @reply="emit('reply', $event)"
            @copy="emit('copy', $event)"
            @toggle-reaction="emit('toggleReaction', $event)"
            @jump-to="(id) => jumpToMessage(id, true)"
            @retry="emit('retry', $event)"
            @recall="emit('recall', $event)"
            @open-lightbox="emit('openLightbox', $event)"
          />
        </section>
      </div>
    </main>

    <!-- Floating jump-to-latest pill on the right edge when scrolled into history -->
    <button
      v-if="isAwayFromLatest && channel && !jumpActive"
      type="button"
      class="xamt-jump-latest mn-text"
      :title="t('returnLatest')"
      @click="scrollToLatest(true)"
    >
      <span v-if="pendingNewCount > 0" class="xamt-jump-count">{{ pendingNewCount }}</span>
      <span>{{ t('latestShort') }}</span>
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
        <span>{{ t('nextStep') }}</span>
        <span class="xamt-jump-arrow" aria-hidden="true">→</span>
      </button>
      <button
        type="button"
        class="xamt-jump-latest is-history-return mn-text"
        @click="emit('returnToLatest')"
      >
        <span>{{ t('returnLatest') }}</span>
        <span class="xamt-jump-arrow" aria-hidden="true">⇥</span>
      </button>
    </div>
  </div>
</template>
