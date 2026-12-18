<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue';
import type { ReplyRef } from '../api/xamt';
import { useRichComposer } from '../composables/useRichComposer';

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

const IME_BASE = import.meta.env.VITE_IME_BASE_URL || 'http://127.0.0.1:3003';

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
  getPayload,
  clear,
  setDisabled,
  focus,
  toggleBuiltinIme,
  toggleMode,
  toggleEmojiPicker,
  hideKeyboard,
  toggleKeyboard,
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
    :class="{ 'has-format-bar': showFormatBar, 'is-drag-over': dragOver }"
    @dragover.prevent="dragOver = !disabled"
    @dragleave="dragOver = false"
    @drop.prevent="onDrop"
  >
    <!-- Active reply preview bar -->
    <div v-if="replyTo" class="xamt-reply-bar">
      <div class="xamt-reply-bar-info">
        <span class="xamt-reply-bar-author mn-text">↩ {{ replyTo.author_name }}</span>
        <span v-if="replyTo.excerpt" class="xamt-reply-bar-excerpt mn-text">{{ replyTo.excerpt }}</span>
      </div>
      <button
        type="button"
        class="xamt-icon-btn"
        style="min-width: 1.5rem; height: 1.5rem;"
        title="Cancel reply (Esc)"
        @click="emit('cancelReply')"
      >
        ×
      </button>
    </div>

    <!-- Pending attachment chips with thumbnail preview & individual remove -->
    <div v-if="pendingItems.length > 0" class="xamt-pending-list">
      <div v-for="item in pendingItems" :key="item.id" class="xamt-pending-chip">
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

    <div class="xamt-composer-box xamt-rich-host-wrap">
      <div ref="editorHostRef" class="xamt-rich-host" />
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
        v-if="!isMobileProfile || !useBuiltinIme"
        ref="emojiBtnRef"
        type="button"
        class="xamt-icon-btn bordered"
        title="Emoji"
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
        type="button"
        class="xamt-icon-btn bordered"
        :class="{ active: useBuiltinIme }"
        title="Switch built-in / system IME (Cmd/Ctrl+Shift+M)"
        @click="toggleBuiltinIme"
      >
        {{ useBuiltinIme ? 'IME' : 'SYS' }}
      </button>

      <button
        v-if="useBuiltinIme && !isMobileProfile"
        type="button"
        class="xamt-icon-btn bordered"
        title="Switch MN / LAT (Shift tap)"
        @click="toggleMode"
      >
        {{ mode === 'latin' ? 'LAT' : 'MN' }}
      </button>

      <button
        v-if="isMobileProfile && useBuiltinIme"
        type="button"
        class="xamt-icon-btn bordered"
        :class="{ active: keyboardVisible }"
        :title="keyboardVisible ? 'Hide keyboard' : 'Show keyboard'"
        @click="toggleKeyboard"
      >
        <svg v-if="keyboardVisible" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
          <polyline points="6 9 12 15 18 9" />
        </svg>
        <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="2" y="4" width="20" height="16" rx="2" />
          <path d="M6 8h.01M10 8h.01M14 8h.01M18 8h.01M8 12h.01M12 12h.01M16 12h.01M7 16h10" />
        </svg>
      </button>

      <button
        type="button"
        class="xamt-icon-btn primary"
        style="grid-column: span 2;"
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
  </section>
</template>
