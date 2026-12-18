<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { MglIME } from 'mgl-web-ime';

const STORAGE_KEY = 'xamt_use_builtin_ime';
const IME_BASE = import.meta.env.VITE_IME_BASE_URL || 'http://127.0.0.1:3003';

const props = defineProps<{
  modelValue: string;
  placeholder?: string;
  disabled?: boolean;
  multiline?: boolean;
  autofocus?: boolean;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: string];
  submit: [];
}>();

const textareaRef = ref<HTMLTextAreaElement | null>(null);
const useBuiltinIme = ref(localStorage.getItem(STORAGE_KEY) !== 'false');
let ime: MglIME | null = null;
let overlayObserver: ResizeObserver | null = null;

function syncModalKeyboardOffset(): void {
  const root = document.documentElement;
  if (!ime || ime.profile !== 'mobile' || !useBuiltinIme.value || !ime.keyboardEl?.visible) {
    root.style.setProperty('--xamt-kb-h', '0px');
    root.classList.remove('xamt-kb-open');
    return;
  }
  const kbH = ime.keyboardEl.offsetHeight || 280;
  const candH = ime.candidatesEl?.visible ? ime.candidatesEl.offsetHeight : 0;
  const total = kbH + (candH > 0 ? candH + 14 : 0);
  root.style.setProperty('--xamt-kb-h', `${total}px`);
  root.classList.add('xamt-kb-open');
}

function applyImePref(): void {
  if (!ime) return;
  if (useBuiltinIme.value) {
    ime.enable();
    ime.setKeyboardMode('auto');
  } else {
    ime.disable();
    ime.setKeyboardMode('system');
  }
  syncModalKeyboardOffset();
}

function toggleIme(): void {
  useBuiltinIme.value = !useBuiltinIme.value;
  localStorage.setItem(STORAGE_KEY, String(useBuiltinIme.value));
  applyImePref();
}

function onKeydown(e: KeyboardEvent): void {
  if (props.multiline || e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
  const st = ime?.getState();
  if (useBuiltinIme.value && st?.composing && st.composition.length > 0) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  ime?.core.dismissComposition();
  emit('submit');
}

function onInput(e: Event): void {
  const val = (e.target as HTMLTextAreaElement).value;
  emit('update:modelValue', props.multiline ? val : val.replace(/[\r\n]+/g, ' '));
}

function onFocus(): void {
  if (ime?.profile === 'mobile' && useBuiltinIme.value) {
    ime.showKeyboard();
    requestAnimationFrame(() => {
      ime?.syncMobileChrome();
      syncModalKeyboardOffset();
    });
  }
}

watch(
  () => props.modelValue,
  (val) => {
    if (textareaRef.value && textareaRef.value.value !== val) {
      textareaRef.value.value = val;
    }
  },
);

onMounted(() => {
  const el = textareaRef.value;
  if (!el) return;
  el.value = props.modelValue;
  el.addEventListener('keydown', onKeydown, true);
  el.addEventListener('focus', onFocus);

  ime = new MglIME({
    target: el,
    profile: 'auto',
    keyboard: useBuiltinIme.value ? 'auto' : 'system',
    baseUrl: IME_BASE,
    mount: document.body,
  });

  if (ime.profile === 'mobile') {
    ime.hideKeyboard();
    ime.keyboardEl?.addEventListener('mgl-ime-keyboard-show', syncModalKeyboardOffset);
    ime.keyboardEl?.addEventListener('mgl-ime-keyboard-hide', syncModalKeyboardOffset);
    if (typeof ResizeObserver !== 'undefined') {
      overlayObserver = new ResizeObserver(syncModalKeyboardOffset);
      if (ime.keyboardEl) overlayObserver.observe(ime.keyboardEl);
      if (ime.candidatesEl) overlayObserver.observe(ime.candidatesEl);
    }
  }

  applyImePref();
  if (props.autofocus && ime.profile !== 'mobile') {
    el.focus();
  }
});

onBeforeUnmount(() => {
  textareaRef.value?.removeEventListener('keydown', onKeydown, true);
  textareaRef.value?.removeEventListener('focus', onFocus);
  ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-show', syncModalKeyboardOffset);
  ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-hide', syncModalKeyboardOffset);
  overlayObserver?.disconnect();
  ime?.destroy();
  ime = null;
  document.documentElement.style.setProperty('--xamt-kb-h', '0px');
  document.documentElement.classList.remove('xamt-kb-open');
});
</script>

<template>
  <div class="xamt-vfield-wrap">
    <textarea
      ref="textareaRef"
      class="mn-textarea xamt-vfield-input"
      :class="{ 'is-multiline': multiline }"
      :disabled="disabled"
      :placeholder="placeholder"
      spellcheck="false"
      @input="onInput"
    />
    <button
      type="button"
      class="xamt-icon-btn bordered xamt-vfield-ime-btn"
      :class="{ active: useBuiltinIme }"
      title="Switch built-in / system IME"
      @click="toggleIme"
    >
      {{ useBuiltinIme ? 'IME' : 'SYS' }}
    </button>
  </div>
</template>
