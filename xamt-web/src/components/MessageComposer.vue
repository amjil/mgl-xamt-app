<script setup lang="ts">
import { ref, watch } from 'vue';
import { useRichComposer } from '../composables/useRichComposer';

const props = defineProps<{
  disabled: boolean;
}>();

const emit = defineEmits<{
  send: [payload: { text: string; html?: string; isRich: boolean; files: File[] }];
}>();

const IME_BASE = import.meta.env.VITE_IME_BASE_URL || 'http://127.0.0.1:3003';

const editorHostRef = ref<HTMLElement | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
const emojiBtnRef = ref<HTMLButtonElement | null>(null);
const pendingFiles = ref<File[]>([]);
const showFormatBar = ref(false);
const sending = ref(false);

const {
  useBuiltinIme,
  mode,
  isMobileProfile,
  keyboardVisible,
  getPayload,
  clear,
  setDisabled,
  toggleBuiltinIme,
  toggleMode,
  toggleEmojiPicker,
  hideKeyboard,
  toggleKeyboard,
} = useRichComposer(editorHostRef, {
  baseUrl: IME_BASE,
  initialDisabled: props.disabled,
  onSend: () => void submit(),
});

watch(
  () => props.disabled,
  (val) => setDisabled(val),
  { immediate: true },
);

async function submit(): Promise<void> {
  if (props.disabled || sending.value) return;
  const payload = getPayload();
  const files = [...pendingFiles.value];
  if (!payload.text && files.length === 0) return;

  sending.value = true;
  try {
    emit('send', {
      text: payload.text,
      html: payload.html,
      isRich: payload.isRich,
      files,
    });
    clear();
    pendingFiles.value = [];
  } finally {
    sending.value = false;
  }
}

function onFilesSelected(e: Event): void {
  const input = e.target as HTMLInputElement;
  if (!input.files) return;
  pendingFiles.value = [...pendingFiles.value, ...Array.from(input.files)].slice(0, 5);
  input.value = '';
}

defineExpose({ hideKeyboard });
</script>

<template>
  <section class="xamt-composer" :class="{ 'has-format-bar': showFormatBar }">
    <div v-if="pendingFiles.length > 0" class="xamt-attach-badge">
      <span>{{ pendingFiles.length }} file(s)</span>
      <button type="button" class="xamt-icon-btn" style="min-width: 1.4rem; height: 1.4rem;" @click="pendingFiles = []">
        ×
      </button>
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
