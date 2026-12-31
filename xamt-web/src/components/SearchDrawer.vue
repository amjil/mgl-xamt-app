<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { MglIME } from 'mgl-web-ime';
import type { MessageSearchHit } from '@mgl-messaging';
import {
  highlightMongolianSnippet,
  type SearchScope,
} from '../composables/useMessageSearch';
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
  on: (event: string, fn: (detail: unknown) => void) => () => void;
  destroy: () => void;
}

const props = defineProps<{
  query: string;
  scope: SearchScope;
  hits: MessageSearchHit[];
  matchedTokens: string[];
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
  hasSearched: boolean;
  error: string;
  resolveChannelName: (conversationId: string) => string;
  resolveAuthorName: (userId: string) => string;
}>();

const emit = defineEmits<{
  'update:query': [value: string];
  close: [];
  setScope: [scope: SearchScope];
  searchNow: [];
  clear: [];
  loadMore: [];
  selectHit: [hit: MessageSearchHit];
}>();

const inputRef = ref<HTMLTextAreaElement | null>(null);
const { useBuiltinIme: imeEnabled, toggleBuiltinImePref } = useImePreference();
const isMobileProfile = ref(false);
const keyboardVisible = ref(false);
const isFocused = ref(false);

let ime: MglImeLike | null = null;
let overlayObserver: ResizeObserver | null = null;
let unsubMode: (() => void) | null = null;
let unsubCommit: (() => void) | null = null;
let unsubState: (() => void) | null = null;

function isMongolian(text: string): boolean {
  return /[\u1800-\u18AF]/.test(text);
}

function formatHitTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const now = new Date();
  if (d.toDateString() === now.toDateString()) return `${hh}:${mm}`;
  if (d.getFullYear() === now.getFullYear()) {
    return `${d.getMonth() + 1}/${d.getDate()} ${hh}:${mm}`;
  }
  return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`;
}

function emitQueryFromElement(): void {
  const el = inputRef.value;
  if (!el) return;
  const cleaned = el.value.replace(/[\r\n]+/g, ' ');
  if (el.value !== cleaned) el.value = cleaned;
  if (cleaned !== props.query) emit('update:query', cleaned);
}

function onInput(e: Event): void {
  const el = e.target as HTMLTextAreaElement;
  const cleaned = el.value.replace(/[\r\n]+/g, ' ');
  if (el.value !== cleaned) el.value = cleaned;
  emit('update:query', cleaned);
}

function dismissComposition(): void {
  const c = ime?.core;
  if (typeof c?.dismissComposition === 'function') {
    c.dismissComposition();
  } else {
    c?.cancelComposition?.();
  }
}

function clearRootKeyboardVars(): void {
  const root = document.documentElement;
  root.style.setProperty('--xamt-ime-kb-raw', '0px');
  root.style.setProperty('--xamt-kb-h', '0px');
  root.classList.remove('xamt-kb-open');
}

function syncSearchKeyboardOffset(): void {
  const root = document.documentElement;
  const visible = Boolean(
    isFocused.value &&
      ime &&
      ime.profile === 'mobile' &&
      imeEnabled.value &&
      ime.keyboardEl?.visible,
  );
  keyboardVisible.value = visible;
  if (!visible || !ime) {
    clearRootKeyboardVars();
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

  ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-show', syncSearchKeyboardOffset);
  ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-hide', syncSearchKeyboardOffset);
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
  clearRootKeyboardVars();
}

function mountImeForSearch(): void {
  const el = inputRef.value;
  if (!el || !imeEnabled.value) return;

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
          if (ke.key === 'Enter' && !ke.shiftKey && !ime?.getState().composition) return false;
        }
        return true;
      },
    }) as unknown as MglImeLike;

    isMobileProfile.value = ime.profile === 'mobile';

    unsubMode = ime.on('mgl-ime-mode-change', () => {
      emitQueryFromElement();
    });
    unsubCommit = ime.on('mgl-ime-commit', () => {
      requestAnimationFrame(emitQueryFromElement);
    });

    ime.enable();
    ime.setKeyboardMode('auto');

    if (ime.profile === 'mobile') {
      unsubState = ime.on('state', syncSearchKeyboardOffset);
      ime.keyboardEl?.addEventListener('mgl-ime-keyboard-show', syncSearchKeyboardOffset);
      ime.keyboardEl?.addEventListener('mgl-ime-keyboard-hide', syncSearchKeyboardOffset);
      if (typeof ResizeObserver !== 'undefined' && ime.keyboardEl) {
        overlayObserver = new ResizeObserver(syncSearchKeyboardOffset);
        overlayObserver.observe(ime.keyboardEl);
      }
      ime.showKeyboard();
      requestAnimationFrame(() => {
        ime?.syncMobileChrome();
        syncSearchKeyboardOffset();
      });
    } else {
      ime.hideKeyboard();
    }
  } catch (err) {
    console.error('[SearchDrawer] MglIME init failed:', err);
    releaseOwnership();
  }
}

function hideSearchKeyboard(): void {
  releaseOwnership();
  inputRef.value?.blur();
}

function onPointerDown(): void {
  isFocused.value = true;
  if (imeEnabled.value && !ime) {
    mountImeForSearch();
  }
}

function onFocus(): void {
  isFocused.value = true;
  if (imeEnabled.value && !ime) {
    mountImeForSearch();
  }
}

function onBlur(): void {
  window.setTimeout(() => {
    const active = document.activeElement;
    const stillInside =
      active === inputRef.value ||
      Boolean(active?.closest?.('mgl-keyboard, mgl-candidates, .xamt-ime-bar'));
    if (stillInside) return;
    isFocused.value = false;
    releaseOwnership();
  }, 80);
}

function onKeydown(e: KeyboardEvent): void {
  if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === 'm') {
    e.preventDefault();
    e.stopImmediatePropagation();
    toggleIme();
    return;
  }
  if (e.key === 'Enter' && !e.isComposing && e.keyCode !== 229) {
    const st = ime?.getState();
    if (imeEnabled.value && st?.composing && (st.composition?.length ?? 0) > 0) {
      return;
    }
    e.preventDefault();
    void triggerSearchNow();
  }
}

async function triggerSearchNow(): Promise<void> {
  await commitImeComposition(ime);
  emitQueryFromElement();
  emit('searchNow');
}

function toggleIme(): void {
  const next = toggleBuiltinImePref();
  if (next) {
    isFocused.value = true;
    nextTick(() => {
      inputRef.value?.focus();
      mountImeForSearch();
    });
  } else {
    releaseOwnership();
    nextTick(() => inputRef.value?.focus());
  }
}

watch(imeEnabled, (enabled) => {
  if (!enabled && ime) releaseOwnership();
});

watch(
  () => props.query,
  (val) => {
    if (inputRef.value && inputRef.value.value !== val) {
      inputRef.value.value = val;
    }
  },
);

onMounted(() => {
  const el = inputRef.value;
  if (!el) return;
  el.value = props.query;
  el.addEventListener('pointerdown', onPointerDown);
  el.addEventListener('focus', onFocus);
  el.addEventListener('blur', onBlur);
  nextTick(() => {
    inputRef.value?.focus();
  });
});

onBeforeUnmount(() => {
  const el = inputRef.value;
  el?.removeEventListener('pointerdown', onPointerDown);
  el?.removeEventListener('focus', onFocus);
  el?.removeEventListener('blur', onBlur);
  isFocused.value = false;
  releaseOwnership();
});
</script>

<template>
  <aside class="xamt-search-drawer" :aria-label="t('search')">
    <!-- Column 1: Vertical header -->
    <header class="xamt-search-header">
      <span class="xamt-notif-heading mn-text">{{ t('search') }}</span>
      <span v-if="hits.length > 0" class="xamt-member-count">
        {{ hits.length }}{{ hasMore ? '+' : '' }}
      </span>

      <button
        type="button"
        class="xamt-icon-btn xamt-search-close"
        :aria-label="t('close')"
        @click="emit('close')"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
          <line x1="18" y1="6" x2="6" y2="18" />
          <line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </header>

    <!-- Column 2: Scope switch & full-height vertical search input -->
    <div class="xamt-search-controls">
      <div class="xamt-search-scopes" role="tablist" aria-label="Search Scope">
        <button
          type="button"
          role="tab"
          class="xamt-notif-tab mn-text"
          :class="{ active: scope === 'channel' }"
          :aria-selected="scope === 'channel'"
          @click="emit('setScope', 'channel')"
        >
          {{ t('scopeChannel') }}
        </button>
        <button
          type="button"
          role="tab"
          class="xamt-notif-tab mn-text"
          :class="{ active: scope === 'server' }"
          :aria-selected="scope === 'server'"
          @click="emit('setScope', 'server')"
        >
          {{ t('scopeCommunity') }}
        </button>
      </div>

      <div class="xamt-search-input-col">
        <textarea
          ref="inputRef"
          class="xamt-vfield-input xamt-search-input"
          :class="imeEnabled ? 'mn-text' : 'xamt-search-input--latin'"
          :data-mgl-ime="imeEnabled ? 'true' : 'false'"
          :placeholder="t('searchPlaceholder')"
          enterkeyhint="search"
          spellcheck="false"
          @input="onInput"
          @keydown="onKeydown"
        />

        <div class="xamt-search-input-tools">
          <button
            type="button"
            class="xamt-icon-btn bordered xamt-vfield-ime-btn"
            :class="{ active: imeEnabled }"
            :title="imeEnabled ? t('imeBuiltinTip') : t('imeSystemTip')"
            @click="toggleIme"
          >
            <span v-if="imeEnabled" class="xamt-ime-glyph">ᠮ</span><span v-else>SYS</span>
          </button>

          <button
            v-if="query"
            type="button"
            class="xamt-icon-btn"
            :title="t('clear')"
            @click="emit('clear')"
          >
            ×
          </button>

          <button
            type="button"
            class="xamt-icon-btn primary"
            :disabled="loading || !query.trim()"
            :title="t('search')"
            @pointerdown.stop
            @mousedown.prevent
            @click="triggerSearchNow"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="11" cy="11" r="7" />
              <line x1="20" y1="20" x2="16.65" y2="16.65" />
            </svg>
          </button>
        </div>
      </div>
    </div>

    <!-- Column 3: Horizontal-scrolling vertical-lr results -->
    <div class="xamt-search-list" data-mn-scroll-x>
      <p v-if="error" class="xamt-sheet-error" role="alert">
        {{ error }}
      </p>

      <div v-else-if="loading" class="xamt-notif-empty mn-text">
        {{ t('searching') }}
      </div>

      <div v-else-if="!hasSearched" class="xamt-notif-empty mn-text">
        {{ t('searchPrompt') }}
      </div>

      <div v-else-if="hits.length === 0" class="xamt-notif-empty mn-text">
        {{ t('searchEmpty') }}
      </div>

      <article
        v-for="hit in hits"
        :key="hit.message_id"
        class="xamt-search-card"
        @click="emit('selectHit', hit)"
      >
        <div class="xamt-search-card-meta">
          <span
            v-if="scope === 'server' && resolveChannelName(hit.conversation_id)"
            class="xamt-search-channel-tag"
            :class="isMongolian(resolveChannelName(hit.conversation_id)) ? 'mn-text' : 'is-latin'"
          >
            #{{ resolveChannelName(hit.conversation_id) }}
          </span>
          <span
            class="xamt-search-author"
            :class="isMongolian(resolveAuthorName(hit.sender_id)) ? 'mn-text' : 'is-latin'"
          >
            {{ resolveAuthorName(hit.sender_id) }}
          </span>
          <span class="xamt-notif-time">{{ formatHitTime(hit.created_at) }}</span>
        </div>

        <p
          class="xamt-search-snippet"
          :class="isMongolian(hit.snippet) ? 'mn-text' : 'is-latin'"
        >
          <template
            v-for="(seg, idx) in highlightMongolianSnippet(hit.snippet, matchedTokens)"
            :key="idx"
          >
            <mark v-if="seg.hit" class="xamt-search-mark">{{ seg.text }}</mark>
            <template v-else>{{ seg.text }}</template>
          </template>
        </p>
      </article>

      <button
        v-if="hasMore"
        type="button"
        class="xamt-vbtn xamt-notif-more mn-text"
        :disabled="loadingMore"
        @click="emit('loadMore')"
      >
        {{ loadingMore ? '…' : t('loadMore') }}
      </button>
    </div>

    <MobileImeBar
      :visible="isFocused && keyboardVisible && imeEnabled"
      :use-builtin-ime="imeEnabled"
      @toggle-ime="toggleIme"
      @close="hideSearchKeyboard"
    />
  </aside>
</template>
