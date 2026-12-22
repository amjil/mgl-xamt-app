<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue';
import type { ReplyRef } from '../api/xamt';
import { useRichComposer } from '../composables/useRichComposer';
import MobileImeBar from './MobileImeBar.vue';

export interface ComposerSendPayload {
  text: string;
  html?: string;
  isRich: boolean;
  files: File[];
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

watch(
  () => props.disabled,
  (val) => setDisabled(val),
  { immediate: true },
);

watch(
  () => props.replyTo,
  (val) => {
    if (val) focus();
  },
);

async function submit(): Promise<void> {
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

defineExpose({ hideKeyboard, focus, addFiles });
</script>

<template>
  <section
    class="xamt-composer"
    :class="{
      'is-mobile-rail': isMobileProfile,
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
      :visible="isMobileProfile && useBuiltinIme && keyboardVisible"
      :use-builtin-ime="useBuiltinIme"
      @toggle-ime="toggleBuiltinIme"
      @close="hideKeyboard"
    />
  </section>
</template>
