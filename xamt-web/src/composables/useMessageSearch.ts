import { computed, onBeforeUnmount, ref, watch, type Ref } from 'vue';
import type {
  MessageSearchHit,
  MessageSearchParams,
  MessageSearchResult,
} from '@mgl-messaging';
import type { ChannelIndexItem, XamtChannel } from '../api/xamt';
import { t } from '../i18n/mn';

export type SearchScope = 'channel' | 'server';

export interface HighlightSegment {
  text: string;
  hit: boolean;
}

const STRIP_CODES = new Set([
  0x180b, 0x180c, 0x180d, 0x180e, 0x180f, // Mongolian FVS1-4, MVS
  0x200b, 0x200c, 0x200d, 0xfeff, 0x00ad, // Zero-width & soft hyphen
]);

const TRAILING_FORMAT_CODES = new Set([
  0x180b, 0x180c, 0x180d, 0x180e, 0x180f, 0x200b, 0x200c, 0x200d,
]);

/**
 * Highlights normalized tokens inside an original snippet while keeping
 * Mongolian FVS/MVS/NNBSP and Latin casing completely intact.
 */
export function highlightMongolianSnippet(
  snippet: string,
  tokens: string[],
): HighlightSegment[] {
  if (!snippet) return [];
  const validTokens = tokens.filter((t) => t.length > 0);
  if (validTokens.length === 0) {
    return [{ text: snippet, hit: false }];
  }

  const origChars = Array.from(snippet.normalize('NFC'));
  const normChars: string[] = [];
  const normToOrig: number[] = [];
  let lastSpace = true;

  for (let i = 0; i < origChars.length; i++) {
    const ch = origChars[i];
    const cp = ch.codePointAt(0) ?? 0;
    if (STRIP_CODES.has(cp)) continue;

    if (cp === 0x202f || cp === 0x00a0 || /\s/.test(ch)) {
      if (!lastSpace) {
        normChars.push(' ');
        normToOrig.push(i);
        lastSpace = true;
      }
      continue;
    }

    for (const lc of Array.from(ch.toLowerCase())) {
      normChars.push(lc);
      normToOrig.push(i);
    }
    lastSpace = false;
  }

  while (normChars.length > 0 && normChars[normChars.length - 1] === ' ') {
    normChars.pop();
    normToOrig.pop();
  }
  if (normChars.length === 0) {
    return [{ text: snippet, hit: false }];
  }

  const normStr = normChars.join('');
  // Map UTF-16 string offset in normStr to code-point index in normChars
  const utf16ToNormIdx: number[] = new Array(normStr.length);
  let u16 = 0;
  for (let ni = 0; ni < normChars.length; ni++) {
    const step = normChars[ni].length;
    for (let k = 0; k < step; k++) {
      utf16ToNormIdx[u16 + k] = ni;
    }
    u16 += step;
  }

  const ranges: Array<[number, number]> = [];
  for (const tok of validTokens) {
    const tokNorm = tok.normalize('NFC').toLowerCase();
    if (!tokNorm) continue;
    const tokCpLen = Array.from(tokNorm).length;
    let pos = 0;
    while (pos <= normStr.length - tokNorm.length) {
      const found = normStr.indexOf(tokNorm, pos);
      if (found < 0) break;
      const startNi = utf16ToNormIdx[found];
      const endNi = Math.min(normChars.length - 1, startNi + tokCpLen - 1);
      const origStart = normToOrig[startNi];
      let origEnd = normToOrig[endNi] + 1;
      while (
        origEnd < origChars.length &&
        TRAILING_FORMAT_CODES.has(origChars[origEnd].codePointAt(0) ?? 0)
      ) {
        origEnd++;
      }
      ranges.push([origStart, origEnd]);
      pos = found + tokNorm.length;
    }
  }

  if (ranges.length === 0) {
    return [{ text: snippet, hit: false }];
  }

  ranges.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const merged: Array<[number, number]> = [ranges[0]];
  for (let i = 1; i < ranges.length; i++) {
    const prev = merged[merged.length - 1];
    const cur = ranges[i];
    if (cur[0] <= prev[1]) {
      prev[1] = Math.max(prev[1], cur[1]);
    } else {
      merged.push(cur);
    }
  }

  const segments: HighlightSegment[] = [];
  let cursor = 0;
  for (const [s, e] of merged) {
    if (s > cursor) {
      segments.push({ text: origChars.slice(cursor, s).join(''), hit: false });
    }
    segments.push({ text: origChars.slice(s, e).join(''), hit: true });
    cursor = e;
  }
  if (cursor < origChars.length) {
    segments.push({ text: origChars.slice(cursor).join(''), hit: false });
  }
  return segments;
}

export function useMessageSearch(options: {
  searchMessages: (
    params: MessageSearchParams,
    opts?: { signal?: AbortSignal },
  ) => Promise<MessageSearchResult>;
  activeServerId: Ref<string>;
  activeConversationId: Ref<string>;
  activeChannels: Ref<XamtChannel[]>;
  allChannels: Ref<ChannelIndexItem[]>;
}) {
  const drawerOpen = ref(false);
  const scope = ref<SearchScope>('channel');
  const query = ref('');
  const hits = ref<MessageSearchHit[]>([]);
  const matchedTokens = ref<string[]>([]);
  const nextCursor = ref('');
  const loading = ref(false);
  const loadingMore = ref(false);
  const error = ref('');
  const hasSearched = ref(false);

  let debounceTimer: ReturnType<typeof setTimeout> | null = null;
  let activeController: AbortController | null = null;

  const channelByConvId = computed<Record<string, ChannelIndexItem>>(() => {
    const map: Record<string, ChannelIndexItem> = {};
    for (const ch of options.allChannels.value) {
      map[ch.messaging_conversation_id] = ch;
    }
    return map;
  });

  const activeServerConvIds = computed<string[]>(() => {
    const srvId = options.activeServerId.value;
    if (!srvId) return [];
    const ids = new Set<string>();
    for (const ch of options.allChannels.value) {
      if (ch.server_id === srvId && ch.messaging_conversation_id) {
        ids.add(ch.messaging_conversation_id);
      }
    }
    for (const ch of options.activeChannels.value) {
      if (ch.server_id === srvId && ch.messaging_conversation_id) {
        ids.add(ch.messaging_conversation_id);
      }
    }
    return Array.from(ids).slice(0, 50);
  });

  function cancelPending(): void {
    if (debounceTimer) {
      clearTimeout(debounceTimer);
      debounceTimer = null;
    }
    if (activeController) {
      activeController.abort();
      activeController = null;
    }
  }

  function buildParams(cursor?: string): MessageSearchParams | null {
    const q = query.value.trim();
    if (!q) return null;

    const params: MessageSearchParams = {
      q,
      limit: 20,
      ...(cursor ? { cursor } : {}),
    };

    if (scope.value === 'channel') {
      if (!options.activeConversationId.value) return null;
      params.conversation_id = options.activeConversationId.value;
    } else {
      const convIds = activeServerConvIds.value;
      if (convIds.length === 0) return null;
      if (convIds.length === 1) {
        params.conversation_id = convIds[0];
      } else {
        params.conversation_ids = convIds;
      }
    }
    return params;
  }

  function formatSearchError(err: unknown): string {
    const raw = err instanceof Error ? err.message : String(err);
    const cleaned = raw.replace(/^HTTP \d+:\s*/, '');
    try {
      const parsed = JSON.parse(cleaned) as { error?: string };
      if (parsed.error) return parsed.error;
    } catch {
      // Plain text error
    }
    return cleaned || t('errSearchFailed');
  }

  async function executeSearch(reset = true): Promise<void> {
    if (!reset && (!nextCursor.value || loadingMore.value)) return;

    const params = buildParams(reset ? undefined : nextCursor.value);
    if (!params) {
      cancelPending();
      hits.value = [];
      matchedTokens.value = [];
      nextCursor.value = '';
      error.value = '';
      hasSearched.value = false;
      loading.value = false;
      loadingMore.value = false;
      return;
    }

    if (reset) {
      cancelPending();
      loading.value = true;
      error.value = '';
    } else {
      loadingMore.value = true;
      error.value = '';
    }

    const controller = new AbortController();
    activeController = controller;

    try {
      const res = await options.searchMessages(params, { signal: controller.signal });
      if (controller.signal.aborted) return;

      hits.value = reset ? res.items : [...hits.value, ...res.items];
      matchedTokens.value = res.matched_tokens ?? [];
      nextCursor.value = res.next_cursor ?? '';
      hasSearched.value = true;
    } catch (err) {
      if (controller.signal.aborted) return;
      if ((err as { name?: string })?.name === 'AbortError') return;
      error.value = formatSearchError(err);
      if (reset) {
        hits.value = [];
        nextCursor.value = '';
      }
    } finally {
      if (activeController === controller) {
        activeController = null;
        loading.value = false;
        loadingMore.value = false;
      }
    }
  }

  function scheduleSearch(): void {
    if (debounceTimer) clearTimeout(debounceTimer);
    if (!query.value.trim()) {
      void executeSearch(true);
      return;
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = null;
      void executeSearch(true);
    }, 280);
  }

  function openDrawer(initialScope?: SearchScope): void {
    if (initialScope) scope.value = initialScope;
    drawerOpen.value = true;
    if (query.value.trim() && !hasSearched.value) {
      void executeSearch(true);
    }
  }

  function closeDrawer(): void {
    drawerOpen.value = false;
    cancelPending();
  }

  function setScope(next: SearchScope): void {
    if (scope.value === next) return;
    scope.value = next;
    if (query.value.trim()) {
      void executeSearch(true);
    }
  }

  function clearQuery(): void {
    query.value = '';
    void executeSearch(true);
  }

  function channelNameFor(convId: string): string {
    return channelByConvId.value[convId]?.name ?? '';
  }

  watch(query, () => {
    if (!drawerOpen.value) return;
    scheduleSearch();
  });

  // Refresh channel-scoped search automatically when switching active channel
  watch(
    () => [options.activeServerId.value, options.activeConversationId.value],
    () => {
      if (drawerOpen.value && query.value.trim()) {
        void executeSearch(true);
      }
    },
  );

  onBeforeUnmount(cancelPending);

  return {
    drawerOpen,
    scope,
    query,
    hits,
    matchedTokens,
    nextCursor,
    loading,
    loadingMore,
    error,
    hasSearched,
    channelByConvId,
    channelNameFor,
    openDrawer,
    closeDrawer,
    setScope,
    clearQuery,
    searchNow: () => executeSearch(true),
    loadMore: () => executeSearch(false),
  };
}
