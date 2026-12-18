<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import type { UIMessage } from '@mgl-messaging';
import type { UserProfile, XamtChannel } from '../api/xamt';
import MessageColumn from './MessageColumn.vue';

const GROUP_WINDOW_MS = 5 * 60 * 1000;

const props = defineProps<{
  channel: XamtChannel | null;
  messages: UIMessage[];
  usersById: Record<string, UserProfile>;
  currentUserId: string;
  loadOlder: () => Promise<boolean>;
  resolveAttachmentURL: (msgId: string, attId: string, variant?: 'medium' | 'thumbnail') => Promise<string>;
}>();

const emit = defineEmits<{
  retry: [clientMessageId: string];
  recall: [messageId: string];
  previewImage: [url: string];
}>();

const surfaceRef = ref<HTMLElement | null>(null);
let loadingOlder = false;
let hasMore = true;

const decoratedMessages = computed(() =>
  props.messages.map((msg, idx) => {
    const prev = idx > 0 ? props.messages[idx - 1] : null;
    const grouped =
      Boolean(prev) &&
      prev!.sender_id === msg.sender_id &&
      prev!.message_type !== 'notice' &&
      msg.message_type !== 'notice' &&
      !prev!.deleted_at &&
      !msg.deleted_at &&
      Math.abs(Date.parse(msg.created_at) - Date.parse(prev!.created_at)) <= GROUP_WINDOW_MS;
    return { msg, grouped };
  }),
);

function scrollToLatest(): void {
  const el = surfaceRef.value;
  if (!el) return;
  el.scrollLeft = el.scrollWidth;
}

async function handleScroll(): Promise<void> {
  const el = surfaceRef.value;
  if (!el || loadingOlder || !hasMore) return;
  if (el.scrollLeft < 80 && props.messages.length > 0) {
    loadingOlder = true;
    const prevWidth = el.scrollWidth;
    const prevLeft = el.scrollLeft;
    try {
      hasMore = await props.loadOlder();
      await nextTick();
      el.scrollLeft = prevLeft + (el.scrollWidth - prevWidth);
    } finally {
      loadingOlder = false;
    }
  }
}

watch(
  () => props.channel?.channel_id,
  async () => {
    hasMore = true;
    await nextTick();
    scrollToLatest();
  },
);

watch(
  () => props.messages.length,
  async (nextLen, prevLen) => {
    const el = surfaceRef.value;
    if (!el || nextLen <= prevLen) return;
    const nearEnd = el.scrollWidth - (el.scrollLeft + el.clientWidth) < 240;
    if (nearEnd || prevLen === 0) {
      await nextTick();
      scrollToLatest();
    }
  },
);
</script>

<template>
  <main
    ref="surfaceRef"
    class="mn-surface xamt-timeline"
    data-mn-drag
    @scroll.passive="handleScroll"
  >
    <div class="mn-surface-inner mn-columns xamt-timeline-inner">
      <!-- Channel welcome column on the left start of the vertical stream -->
      <section v-if="channel" class="xamt-channel-hero">
        <div class="xamt-hero-badge">#</div>
        <h2 class="xamt-hero-title mn-text">{{ channel.name }}</h2>
        <p v-if="channel.topic" class="xamt-hero-topic mn-text">{{ channel.topic }}</p>
      </section>

      <MessageColumn
        v-for="{ msg, grouped } in decoratedMessages"
        :key="msg.message_id"
        :message="msg"
        :author="usersById[msg.sender_id]"
        :is-mine="msg.sender_id === currentUserId"
        :grouped="grouped"
        :resolve-attachment-u-r-l="resolveAttachmentURL"
        @retry="emit('retry', $event)"
        @recall="emit('recall', $event)"
        @preview-image="emit('previewImage', $event)"
      />
    </div>
  </main>
</template>
