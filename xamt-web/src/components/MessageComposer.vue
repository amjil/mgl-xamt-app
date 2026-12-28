<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { MAX_VOICE_DURATION_MS, useVoiceHoldGesture } from '@mgl-messaging';
import type { ReplyRef } from '../api/xamt';
import { useRichComposer } from '../composables/useRichComposer';
import MobileImeBar from './MobileImeBar.vue';
import VoiceRecordHud from './VoiceRecordHud.vue';

export interface ComposerVoicePayload {
  file: File;
  durationMs: number;
  mimeType: string;
  waveform: number[];
}

export interface ComposerSendPayload {
  text: string;
  html?: string;
  isRich: boolean;
  files: File[];
  voice?: ComposerVoicePayload | null;
  replyTo?: ReplyRef | null;
}

interface PendingAttachment {
  id: string;
  file: File;
  previewUrl?: string;
}

const props = defineProps<{
  disabled: boolean;
  replyTo: ReplyRef | null;
  sendMessage: (payload: ComposerSendPayload) => Promise<boolean>;
}>();

const emit = defineEmits<{
  cancelReply: [];
}>();

const DEFAULT_HOST = typeof window !== 'undefined' ? window.location.hostname : '127.0.0.1';
const IME_BASE = (import.meta.env.VITE_IME_BASE_URL || `http://${DEFAULT_HOST}:3003`).replace(/\/+$/, '');

const editorHostRef = ref<HTMLElement | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
const emojiBtnRef = ref<HTMLButtonElement | null>(null);
const pendingItems = ref<PendingAttachment[]>([]);
const showFormatBar = ref(false);
const sending = ref(false);
const dragOver = ref(false);
// 移动端/窄屏默认收起，释放完整聊天阅读宽度（桌面宽屏由 CSS 保持展开）
const collapsed = ref(true);

function addFiles(incoming: File[]): void {
  const remain = Math.max(0, 5 - pendingItems.value.length);
  if (remain === 0) return;
  const added: PendingAttachment[] = incoming.slice(0, remain).map((file) => ({
    id: `${Date.now()}-${Math.random().toString(36).slice(2)}`,
    file,
    previewUrl: file.type.startsWith('image/') ? URL.createObjectURL(file) : undefined,
  }));
  pendingItems.value = [...pendingItems.value, ...added];
}

function removePending(id: string): void {
  const target = pendingItems.value.find((p) => p.id === id);
  if (target?.previewUrl) URL.revokeObjectURL(target.previewUrl);
  pendingItems.value = pendingItems.value.filter((p) => p.id !== id);
}

function clearPending(): void {
  for (const item of pendingItems.value) {
    if (item.previewUrl) URL.revokeObjectURL(item.previewUrl);
  }
  pendingItems.value = [];
}

const {
  useBuiltinIme,
  mode,
  isMobileProfile,
  keyboardVisible,
  hasContent,
  getPayload,
  clear,
  setDisabled,
  focus,
  toggleBuiltinIme,
  toggleEmojiPicker,
  hideKeyboard,
} = useRichComposer(editorHostRef, {
  baseUrl: IME_BASE,
  initialDisabled: props.disabled,
  onSend: () => void submit(),
  onPasteFiles: addFiles,
});

const hasDraft = computed(
  () => hasContent.value || pendingItems.value.length > 0 || Boolean(props.replyTo),
);

const voice = useVoiceHoldGesture({
  maxDurationMs: MAX_VOICE_DURATION_MS,
  disabled: () => props.disabled || sending.value,
  onBeforeStart: () => {
    hideKeyboard();
    showFormatBar.value = false;
  },
  onSend: async (clip) => {
    sending.value = true;
    try {
      const ok = await props.sendMessage({
        text: '',
        isRich: false,
        files: [],
        voice: {
          file: clip.file,
          durationMs: clip.durationMs,
          mimeType: clip.mimeType,
          waveform: clip.waveform,
        },
        replyTo: props.replyTo,
      });
      if (ok && props.replyTo) emit('cancelReply');
      return ok;
    } finally {
      sending.value = false;
    }
  },
});

const isVoiceHolding = computed(
  () => voice.gestureMode.value === 'holding' || voice.gestureMode.value === 'cancelling',
);

function collapse(): void {
  voice.cancel();
  hideKeyboard();
  collapsed.value = true;
}

async function expand(shouldFocus = true): Promise<void> {
  collapsed.value = false;
  if (shouldFocus && !props.disabled) {
    await nextTick();
    focus();
  }
}

watch(
  () => props.disabled,
  (val) => {
    setDisabled(val);
    if (val) voice.cancel();
  },
  { immediate: true },
);

watch(
  () => props.replyTo,
  (val) => {
    if (val) void expand(true);
  },
);

async function submit(): Promise<void> {
  if (voice.isActive.value) {
    await voice.sendLockedOrPreview();
    return;
  }
  if (props.disabled || sending.value) return;
  const payload = getPayload();
  const files = pendingItems.value.map((p) => p.file);
  if (!payload.text && files.length === 0) return;

  sending.value = true;
  try {
    const ok = await props.sendMessage({
      text: payload.text,
      html: payload.html,
      isRich: payload.isRich,
      files,
      replyTo: props.replyTo,
    });
    if (ok) {
      clear();
      clearPending();
      if (props.replyTo) emit('cancelReply');
    }
  } finally {
    sending.value = false;
  }
}

function onFilesSelected(e: Event): void {
  const input = e.target as HTMLInputElement;
  if (!input.files) return;
  addFiles(Array.from(input.files));
  input.value = '';
}

function onDrop(e: DragEvent): void {
  dragOver.value = false;
  if (props.disabled || !e.dataTransfer?.files?.length) return;
  addFiles(Array.from(e.dataTransfer.files));
}

onBeforeUnmount(() => {
  clearPending();
});

defineExpose({ hideKeyboard, focus, addFiles, expand, collapse });
</script>

<template>
  <section
    class="xamt-composer"
    :class="{
      'is-mobile-rail': isMobileProfile,
      'is-collapsed': collapsed,
      'has-format-bar': showFormatBar,
      'has-reply': Boolean(replyTo),
      'has-pending': pendingItems.length > 0,
      'is-drag-over': dragOver,
    }"
    @dragover.prevent="dragOver = !disabled"
    @dragleave="dragOver = false"
    @drop.prevent="onDrop"
  >
    <!-- Left-docked full-height vertical-lr reply strip -->
    <div v-if="replyTo" class="xamt-reply-bar">
      <div class="xamt-reply-bar-info">
        <span class="xamt-reply-bar-author mn-text">↳ {{ replyTo.author_name }}</span>
        <span v-if="replyTo.excerpt" class="xamt-reply-bar-excerpt mn-text">{{ replyTo.excerpt }}</span>
      </div>
      <button
        type="button"
        class="xamt-icon-btn xamt-reply-bar-close"
        title="Cancel reply (Esc)"
        @click="emit('cancelReply')"
      >
        ×
      </button>
    </div>

    <!-- Left-docked full-height vertical pending attachments rail -->
    <div v-if="pendingItems.length > 0" class="xamt-pending-list">
      <div
        v-for="item in pendingItems"
        :key="item.id"
        class="xamt-pending-chip"
        :class="{ 'is-file': !item.previewUrl }"
        :title="item.file.name"
      >
        <img v-if="item.previewUrl" :src="item.previewUrl" class="xamt-pending-thumb" alt="" />
        <span v-else class="xamt-pending-name">{{ item.file.name }}</span>
        <button
          type="button"
          class="xamt-pending-remove"
          title="Remove"
          @click="removePending(item.id)"
        >
          ×
        </button>
      </div>
    </div>

    <div class="xamt-composer-col">
      <!-- 移动端/窄屏收起按钮 -->
      <button
        type="button"
        class="xamt-composer-collapse-btn"
        aria-label="Collapse composer"
        title="ᠬᠤᠷᠢᠶᠠᠬᠤ (Collapse)"
        @click="collapse"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="13 17 18 12 13 7" />
          <polyline points="6 17 11 12 6 7" />
        </svg>
      </button>

      <div class="xamt-composer-shell">
        <div class="xamt-composer-box xamt-rich-host-wrap">
          <span v-if="!hasContent" class="xamt-composer-placeholder mn-text" aria-hidden="true">
            {{ disabled ? 'ᠰᠤᠪᠠᠭ ᠰᠣᠩᠭᠣᠬᠤ…' : 'ᠪᠢᠴᠢᠬᠦ…' }}
          </span>
          <div ref="editorHostRef" class="xamt-rich-host" />
        </div>
      </div>

      <div class="xamt-composer-tools">
        <input ref="fileInputRef" type="file" multiple hidden @change="onFilesSelected" />

        <button type="button" class="xamt-icon-btn bordered" title="Attach image or file" @click="fileInputRef?.click()">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48" />
          </svg>
        </button>

        <button
          type="button"
          class="xamt-icon-btn bordered mgl-voice-hold-btn"
          :class="{ 'is-holding': isVoiceHolding }"
          :disabled="disabled || sending"
          :title="voice.recorder.supported.value ? 'Hold to talk (max 60s)' : 'Voice recording unavailable'"
          @contextmenu.prevent
          @touchstart.stop
          @pointerdown="voice.onTriggerPointerDown"
          @pointermove="voice.onTriggerPointerMove"
          @pointerup="voice.onTriggerPointerUp"
          @pointercancel="voice.onTriggerPointerCancel"
          @lostpointercapture="voice.onTriggerPointerCancel"
          @click="voice.onTriggerClick"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 1a3 3 0 0 0-3 3v8a3 3 0 0 0 6 0V4a3 3 0 0 0-3-3z" />
            <path d="M19 10v2a7 7 0 0 1-14 0v-2" />
            <line x1="12" y1="19" x2="12" y2="23" />
            <line x1="8" y1="23" x2="16" y2="23" />
          </svg>
        </button>

        <button
          type="button"
          class="xamt-icon-btn bordered"
          :class="{ active: showFormatBar }"
          title="Toggle rich-text formatting toolbar"
          @click="showFormatBar = !showFormatBar"
        >
          Aa
        </button>

        <button
          ref="emojiBtnRef"
          type="button"
          class="xamt-icon-btn bordered"
          :disabled="disabled"
          title="Emoji"
          @pointerdown.prevent
          @click="toggleEmojiPicker(emojiBtnRef ?? undefined)"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="10" />
            <path d="M8 14s1.5 2 4 2 4-2 4-2" />
            <line x1="9" y1="9" x2="9.01" y2="9" />
            <line x1="15" y1="9" x2="15.01" y2="9" />
          </svg>
        </button>

        <button
          v-if="!isMobileProfile"
          type="button"
          class="xamt-icon-btn bordered xamt-ime-status-btn"
          :class="{
            active: useBuiltinIme && mode === 'mongol',
            'is-latin': useBuiltinIme && mode === 'latin',
          }"
          :title="useBuiltinIme ? 'Built-in IME ON (Click: switch to SYS · Shift tap: MN/LAT)' : 'System IME (Click or Shift tap: enable built-in Mongolian IME)'"
          @click="toggleBuiltinIme"
        >
          <span v-if="useBuiltinIme && mode === 'mongol'" class="xamt-ime-glyph">ᠮ</span>
          <span v-else>{{ useBuiltinIme ? 'LAT' : 'SYS' }}</span>
        </button>

        <button
          type="button"
          class="xamt-icon-btn primary xamt-send-btn"
          :class="{ 'is-half': !isMobileProfile }"
          :disabled="disabled || sending"
          title="Send (Enter · Shift+Enter for new line)"
          @click="submit"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="22" y1="2" x2="11" y2="13" />
            <polygon points="22 2 15 22 11 13 2 9 22 2" />
          </svg>
        </button>
      </div>
    </div>

    <MobileImeBar
      :visible="!collapsed && isMobileProfile && useBuiltinIme && keyboardVisible"
      :use-builtin-ime="useBuiltinIme"
      @toggle-ime="toggleBuiltinIme"
      @close="hideKeyboard"
    />
  </section>

  <!-- 移动端/窄屏收起态悬浮展开按钮 -->
  <button
    v-if="!disabled && collapsed"
    type="button"
    class="xamt-composer-fab"
    aria-label="Open composer"
    title="ᠪᠢᠴᠢᠬᠦ (Write message)"
    @click="expand(true)"
  >
    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
    </svg>
    <span v-if="hasDraft" class="xamt-composer-fab__dot" aria-hidden="true" />
  </button>

  <!-- 移动端收起态：右下角悬浮快捷按住说话按钮 -->
  <button
    v-if="!disabled && collapsed && voice.recorder.supported.value"
    type="button"
    class="mgl-voice-quick-fab mgl-voice-hold-btn"
    :class="{ 'is-holding': isVoiceHolding }"
    aria-label="Hold to record voice message"
    title="按住说话 (最长60秒)"
    @contextmenu.prevent
    @touchstart.stop
    @pointerdown="voice.onTriggerPointerDown"
    @pointermove="voice.onTriggerPointerMove"
    @pointerup="voice.onTriggerPointerUp"
    @pointercancel="voice.onTriggerPointerCancel"
    @lostpointercapture="voice.onTriggerPointerCancel"
    @click="voice.onTriggerClick"
  >
    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
      <path d="M12 1a3 3 0 0 0-3 3v8a3 3 0 0 0 6 0V4a3 3 0 0 0-3-3z" />
      <path d="M19 10v2a7 7 0 0 1-14 0v-2" />
      <line x1="12" y1="19" x2="12" y2="23" />
      <line x1="8" y1="23" x2="16" y2="23" />
    </svg>
  </button>

  <VoiceRecordHud
    :mode="voice.gestureMode.value"
    :elapsed-ms="voice.recorder.elapsedMs.value"
    :max-duration-ms="voice.recorder.maxDurationMs"
    :remaining-sec="voice.recorder.remainingSec.value"
    :is-near-limit="voice.isNearLimit.value"
    :bars="voice.gestureMode.value === 'preview' ? (voice.recorder.recording.value?.waveform ?? []) : voice.recorder.liveBars.value"
    :preview-playing="voice.recorder.previewPlaying.value"
    :cancel-progress="voice.cancelProgress.value"
    :lock-progress="voice.lockProgress.value"
    :sending="voice.sending.value"
    :hint="voice.hint.value"
    @cancel="voice.cancel"
    @stop-to-preview="voice.stopToPreview"
    @toggle-preview="voice.recorder.togglePreview"
    @send="voice.sendLockedOrPreview"
  />
</template>
