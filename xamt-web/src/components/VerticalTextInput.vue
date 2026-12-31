<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { MglIME } from 'mgl-web-ime';
import { commitImeComposition, useImePreference } from '../composables/useImePreference';
import { t } from '../i18n/mn';
import MobileImeBar from './MobileImeBar.vue';

const DEFAULT_HOST = typeof window !== 'undefined' ? window.location.hostname : '127.0.0.1';
const IME_BASE = (import.meta.env.VITE_IME_BASE_URL || `http://${DEFAULT_HOST}:3003`).replace(/\/+$/, '');
const IME_BAR_HEIGHT = 34;

interface MglImeLike {
  profile: 'desktop' | 'mobile';
  keyboardEl?: HTMLElement & { visible?: boolean };
  candidatesEl?: HTMLElement & { visible?: boolean };
  core?: {
    commitCurrent?: (opts?: { addSpaceAfter?: boolean }) => Promise<void> | void;
    dismissComposition?: () => void;
    cancelComposition?: () => void;
  };
  enable: () => void;
  disable: () => void;
  setMode: (mode: 'mongol' | 'latin') => void;
  setKeyboardMode: (mode: 'auto' | 'system' | 'virtual') => void;
  showKeyboard: () => void;
  hideKeyboard: () => void;
  syncMobileChrome: () => void;
  getState: () => {
    enabled?: boolean;
    composing?: boolean;
    composition?: string;
  };
  on: (event: string, fn: (detail: any) => void) => () => void;
  destroy: () => void;
}

interface ActiveImeEntry {
  id: number;
  teardown: () => void;
}

function detectTouchMobile(): boolean {
  if (typeof window === 'undefined') return false;
  const coarse = window.matchMedia?.('(pointer: coarse)').matches ?? false;
  const mobileUA = /Android|webOS|iPhone|iPad|iPod|BlackBerry|IEMobile|Opera Mini|Mobile/i.test(
    navigator.userAgent,
  );
  return mobileUA || (coarse && window.innerWidth <= 900);
}

let nextInstanceId = 1;
let activeImeEntry: ActiveImeEntry | null = null;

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

const instanceId = nextInstanceId++;
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const { useBuiltinIme, toggleBuiltinImePref } = useImePreference();
const isMobileProfile = ref(detectTouchMobile());
const keyboardVisible = ref(false);
const isFocused = ref(false);

let ime: MglImeLike | null = null;
let overlayObserver: ResizeObserver | null = null;
let unsubMode: (() => void) | null = null;
let unsubCommit: (() => void) | null = null;
let unsubState: (() => void) | null = null;
let shiftDownAt = 0;
let shiftChorded = false;

function dismissComposition(): void {
  const c = ime?.core;
  if (typeof c?.dismissComposition === 'function') {
    c.dismissComposition();
  } else {
    c?.cancelComposition?.();
  }
}

function normalizeValue(raw: string): string {
  return props.multiline ? raw : raw.replace(/[\r\n]+/g, ' ');
}

function emitSyncFromElement(): void {
  if (!isFocused.value) return;
  const el = textareaRef.value;
  if (!el) return;
  const next = normalizeValue(el.value);
  if (!props.multiline && el.value !== next) {
    el.value = next;
  }
  if (next !== props.modelValue) {
    emit('update:modelValue', next);
  }
}

function clearRootKeyboardVars(): void {
  const root = document.documentElement;
  root.style.setProperty('--xamt-ime-kb-raw', '0px');
  root.style.setProperty('--xamt-kb-h', '0px');
  root.classList.remove('xamt-kb-open');
}

function syncModalKeyboardOffset(): void {
  const root = document.documentElement;
  const visible = Boolean(
    isFocused.value &&
      ime &&
      ime.profile === 'mobile' &&
      useBuiltinIme.value &&
      ime.keyboardEl?.visible,
  );
  keyboardVisible.value = visible;
  if (!visible || !ime) {
    if (activeImeEntry?.id === instanceId) {
      clearRootKeyboardVars();
    }
    return;
  }

  const kbH = ime.keyboardEl?.offsetHeight || 280;
  if (ime.candidatesEl) {
    const targetBottom = `${kbH + IME_BAR_HEIGHT + 6}px`;
    if (ime.candidatesEl.style.bottom !== targetBottom) {
      ime.candidatesEl.style.bottom = targetBottom;
    }
    ime.candidatesEl.style.zIndex = '10015';
  }

  root.style.setProperty('--xamt-ime-kb-raw', `${kbH}px`);
  root.style.setProperty('--xamt-kb-h', `${kbH + IME_BAR_HEIGHT}px`);
  root.classList.add('xamt-kb-open');
}

function destroyImeInstance(): void {
  unsubMode?.();
  unsubCommit?.();
  unsubState?.();
  unsubMode = null;
  unsubCommit = null;
  unsubState = null;

  ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-show', syncModalKeyboardOffset);
  ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-hide', syncModalKeyboardOffset);
  overlayObserver?.disconnect();
  overlayObserver = null;

  if (ime) {
    dismissComposition();
    ime.hideKeyboard();
    if (ime.candidatesEl) {
      ime.candidatesEl.visible = false;
    }
    ime.destroy();
    ime = null;
  }
  keyboardVisible.value = false;
}

function releaseOwnership(): void {
  destroyImeInstance();
  if (activeImeEntry?.id === instanceId) {
    activeImeEntry = null;
    clearRootKeyboardVars();
  }
}

function mountImeForThisInput(): void {
  const el = textareaRef.value;
  if (!el || props.disabled || !useBuiltinIme.value) return;

  if (activeImeEntry && activeImeEntry.id !== instanceId) {
    activeImeEntry.teardown();
    activeImeEntry = null;
  }

  destroyImeInstance();

  try {
    ime = new MglIME({
      target: el,
      profile: 'auto',
      keyboard: 'auto',
      baseUrl: IME_BASE,
      mount: document.body,
      shouldHandle: (ev: Event) => {
        if (ev.type === 'keydown') {
          const ke = ev as KeyboardEvent;
          // Let Enter reach onKeydown for submit unless it is committing a composition.
          if (!props.multiline && ke.key === 'Enter' && !ke.shiftKey && !ime?.getState().composition) return false;
        }
        return true;
      },
    }) as unknown as MglImeLike;

    isMobileProfile.value = ime.profile === 'mobile';
    activeImeEntry = { id: instanceId, teardown: releaseOwnership };

    unsubMode = ime.on('mgl-ime-mode-change', () => {
      emitSyncFromElement();
    });
    unsubCommit = ime.on('mgl-ime-commit', () => {
      requestAnimationFrame(emitSyncFromElement);
    });

    ime.enable();
    ime.setKeyboardMode('auto');

    if (ime.profile === 'mobile') {
      unsubState = ime.on('state', syncModalKeyboardOffset);
      ime.keyboardEl?.addEventListener('mgl-ime-keyboard-show', syncModalKeyboardOffset);
      ime.keyboardEl?.addEventListener('mgl-ime-keyboard-hide', syncModalKeyboardOffset);
      if (typeof ResizeObserver !== 'undefined' && ime.keyboardEl) {
        overlayObserver = new ResizeObserver(syncModalKeyboardOffset);
        overlayObserver.observe(ime.keyboardEl);
      }
      ime.showKeyboard();
      requestAnimationFrame(() => {
        ime?.syncMobileChrome();
        syncModalKeyboardOffset();
      });
    } else {
      ime.hideKeyboard();
    }
  } catch (err) {
    console.error('[VerticalTextInput] MglIME init failed:', err);
    releaseOwnership();
  }
}

function toggleIme(): void {
  const next = toggleBuiltinImePref();
  if (next) {
    isFocused.value = true;
    textareaRef.value?.focus();
    mountImeForThisInput();
  } else {
    releaseOwnership();
    if (isFocused.value) textareaRef.value?.focus();
  }
}

function hideModalKeyboard(): void {
  releaseOwnership();
  textareaRef.value?.blur();
}

function onPointerDown(): void {
  if (props.disabled) return;
  isFocused.value = true;
  if (useBuiltinIme.value && (!ime || activeImeEntry?.id !== instanceId)) {
    mountImeForThisInput();
  }
}

function onFocus(): void {
  if (props.disabled) return;
  isFocused.value = true;
  if (useBuiltinIme.value && (!ime || activeImeEntry?.id !== instanceId)) {
    mountImeForThisInput();
  }
}

function onBlur(): void {
  window.setTimeout(async () => {
    const active = document.activeElement;
    const stillInside =
      active === textareaRef.value ||
      Boolean(active?.closest?.('mgl-keyboard, mgl-candidates, .xamt-ime-bar'));
    if (stillInside) return;
    await commitImeComposition(ime);
    emitSyncFromElement();
    isFocused.value = false;
    releaseOwnership();
  }, 80);
}

function onKeydown(e: KeyboardEvent): void {
  if (!isFocused.value) return;
  if (!isMobileProfile.value && !props.disabled) {
    if (e.key === 'Shift' && !e.repeat) {
      shiftDownAt = performance.now();
      shiftChorded = false;
    } else if (shiftDownAt > 0) {
      shiftChorded = true;
    }
  }

  if (props.multiline || e.key !== 'Enter' || e.shiftKey || e.isComposing || e.keyCode === 229) {
    return;
  }
  const st = ime?.getState();
  if (useBuiltinIme.value && st?.composing && (st.composition?.length ?? 0) > 0) {
    return;
  }
  e.preventDefault();
  e.stopImmediatePropagation();
  void (async () => {
    await commitImeComposition(ime);
    emitSyncFromElement();
    emit('submit');
  })();
}

// The form's submit button keeps focus in this field, so commit before the form reads v-model.
function onFormSubmitCapture(e: Event): void {
  const form = textareaRef.value?.form;
  if (!form || e.target !== form || !ime) return;
  void commitImeComposition(ime);
  emitSyncFromElement();
}

function onKeyup(e: KeyboardEvent): void {
  if (!isFocused.value || isMobileProfile.value || props.disabled) return;
  if (e.key !== 'Shift') return;
  const elapsed = performance.now() - shiftDownAt;
  const wasTap = shiftDownAt > 0 && !shiftChorded && elapsed < 300;
  shiftDownAt = 0;
  shiftChorded = false;
  if (wasTap && !useBuiltinIme.value) {
    toggleIme();
  }
}

function onInput(): void {
  emitSyncFromElement();
}

watch(useBuiltinIme, (enabled) => {
  if (!enabled && ime) releaseOwnership();
});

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
  el.addEventListener('pointerdown', onPointerDown);
  el.addEventListener('focus', onFocus);
  el.addEventListener('blur', onBlur);
  el.addEventListener('keydown', onKeydown, true);
  el.addEventListener('keyup', onKeyup, true);
  el.addEventListener('input', onInput);
  window.addEventListener('submit', onFormSubmitCapture, true);

  if (props.autofocus && !props.disabled && !isMobileProfile.value) {
    el.focus();
  }
});

onBeforeUnmount(() => {
  const el = textareaRef.value;
  el?.removeEventListener('pointerdown', onPointerDown);
  el?.removeEventListener('focus', onFocus);
  el?.removeEventListener('blur', onBlur);
  el?.removeEventListener('keydown', onKeydown, true);
  el?.removeEventListener('keyup', onKeyup, true);
  el?.removeEventListener('input', onInput);
  window.removeEventListener('submit', onFormSubmitCapture, true);
  isFocused.value = false;
  releaseOwnership();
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
    />
    <button
      v-if="!isMobileProfile || !useBuiltinIme"
      type="button"
      class="xamt-icon-btn bordered xamt-vfield-ime-btn"
      :class="{ active: useBuiltinIme }"
      :title="useBuiltinIme ? t('imeBuiltinTip') : t('imeSystemTip')"
      @mousedown.prevent
      @click="toggleIme"
    >
      <span v-if="useBuiltinIme" class="xamt-ime-glyph">ᠮ</span>
      <span v-else>SYS</span>
    </button>

    <MobileImeBar
      :visible="isFocused && keyboardVisible && useBuiltinIme"
      :use-builtin-ime="useBuiltinIme"
      @toggle-ime="toggleIme"
      @close="hideModalKeyboard"
    />
  </div>
</template>
