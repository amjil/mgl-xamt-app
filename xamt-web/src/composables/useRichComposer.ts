import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue';
import { createEditorCore, type EditorBlockNode, type MongolianEditorAPI } from 'mongolian-editor';
import { MglIME, createCustomAdapter, measureCaretRect } from 'mgl-web-ime';
import { commitImeComposition, useImePreference } from './useImePreference';

const MARKER_SELECTOR = '.list-marker, .callout-icon, .toggle-arrow, input[type="checkbox"]';
const ZWSP = '\u200b';
const EMOJI_SEGMENT_RE =
  /([#*0-9]\uFE0F?\u20E3|\p{Regional_Indicator}{2}|\p{Extended_Pictographic}(?:\uFE0F|\uFE0E|\p{Emoji_Modifier})?(?:\u200D\p{Extended_Pictographic}(?:\uFE0F|\uFE0E|\p{Emoji_Modifier})?)*)/gu;
const EMOJI_TEST_RE =
  /[#*0-9]\uFE0F?\u20E3|\p{Extended_Pictographic}|\p{Regional_Indicator}{2}/u;

export interface ComposerPayload {
  text: string;
  html?: string;
  isRich: boolean;
}

function createEmojiSpan(emoji: string): HTMLSpanElement {
  const span = document.createElement('span');
  span.className = 'mn-emoji';
  span.setAttribute('contenteditable', 'false');
  span.textContent = emoji;
  return span;
}

function findEmojiSpan(node: Node | null): HTMLElement | null {
  if (!node) return null;
  const el = node.nodeType === Node.ELEMENT_NODE ? (node as HTMLElement) : node.parentElement;
  return el?.closest('.mn-emoji') as HTMLElement | null;
}

function buildTextAndEmojiFragment(text: string): { frag: DocumentFragment; lastNode: Node | null } {
  const frag = document.createDocumentFragment();
  let lastNode: Node | null = null;
  let lastIndex = 0;

  EMOJI_SEGMENT_RE.lastIndex = 0;
  for (let match = EMOJI_SEGMENT_RE.exec(text); match; match = EMOJI_SEGMENT_RE.exec(text)) {
    if (match.index > lastIndex) {
      lastNode = document.createTextNode(text.slice(lastIndex, match.index));
      frag.appendChild(lastNode);
    }
    lastNode = createEmojiSpan(match[0]);
    frag.appendChild(lastNode);
    lastIndex = match.index + match[0].length;
  }

  if (lastIndex < text.length) {
    lastNode = document.createTextNode(text.slice(lastIndex));
    frag.appendChild(lastNode);
  }
  return { frag, lastNode };
}

interface MglImeInstance {
  profile: 'desktop' | 'mobile';
  keyboardEl?: HTMLElement & { visible?: boolean };
  candidatesEl?: HTMLElement & { visible?: boolean };
  core: {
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
  toggleEmojiPicker: (anchor?: Element) => void;
  getState: () => {
    enabled: boolean;
    mode: 'mongol' | 'latin';
    composing: boolean;
    composition: string;
    keyboardVisible: boolean;
    candidateVisible: boolean;
  };
  on: (event: string, fn: (detail: any) => void) => () => void;
  destroy: () => void;
}

function isInsideMarker(node: Node | null): boolean {
  if (!node) return false;
  const el = node.nodeType === Node.ELEMENT_NODE ? (node as Element) : node.parentElement;
  return Boolean(el?.closest(MARKER_SELECTOR));
}

function createBlockScopedAdapter(editorContent: HTMLElement, editorApi: MongolianEditorAPI) {
  const getActiveEditable = (): HTMLElement | null => {
    const sel = window.getSelection();
    if (sel && sel.rangeCount > 0) {
      const node = sel.anchorNode;
      const el = node?.nodeType === Node.ELEMENT_NODE ? (node as HTMLElement) : node?.parentElement;
      const editable = el?.closest('[contenteditable="true"]') as HTMLElement | null;
      if (editable && editorContent.contains(editable)) return editable;
    }
    return editorContent.querySelector('.block-content[contenteditable="true"]');
  };

  const getActiveRange = (editable: HTMLElement): Range | null => {
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0) return null;
    const range = sel.getRangeAt(0);
    if (!editable.contains(range.commonAncestorContainer)) return null;
    return range;
  };

  const collectTextNodes = (editable: HTMLElement): Text[] => {
    const out: Text[] = [];
    const walker = document.createTreeWalker(editable, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (!isInsideMarker(n)) out.push(n as Text);
    }
    return out;
  };

  const getEditableText = (editable: HTMLElement): string =>
    collectTextNodes(editable)
      .map((n) => n.data.replaceAll(ZWSP, ''))
      .join('');

  const offsetInEditable = (editable: HTMLElement, container: Node, offset: number): number => {
    const pre = document.createRange();
    try {
      pre.setStart(editable, 0);
      pre.setEnd(container, offset);
    } catch {
      return getEditableText(editable).length;
    }
    const holder = document.createElement('div');
    holder.append(pre.cloneContents());
    holder.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
    return (holder.textContent ?? '').replaceAll(ZWSP, '').length;
  };

  const setOffsetsInEditable = (editable: HTMLElement, start: number, end: number): void => {
    const nodes = collectTextNodes(editable);
    let pos = 0;
    let startNode: Text | null = null;
    let startOff = 0;
    let endNode: Text | null = null;
    let endOff = 0;

    const findRawOffset = (data: string, cleanTarget: number): number => {
      let raw = 0;
      let clean = 0;
      while (raw < data.length && clean < cleanTarget) {
        if (data[raw] !== ZWSP) clean += 1;
        raw += 1;
      }
      while (raw < data.length && data[raw] === ZWSP) raw += 1;
      return raw;
    };

    for (const node of nodes) {
      const cleanLen = node.data.replaceAll(ZWSP, '').length;
      if (!startNode && pos + cleanLen >= start) {
        startNode = node;
        startOff = findRawOffset(node.data, start - pos);
      }
      if (!endNode && pos + cleanLen >= end) {
        endNode = node;
        endOff = findRawOffset(node.data, end - pos);
        break;
      }
      pos += cleanLen;
    }

    const sel = window.getSelection();
    if (!sel) return;

    if (!startNode) {
      editable.focus({ preventScroll: true });
      const range = document.createRange();
      const last = editable.lastChild;
      if (last && last.nodeName === 'BR') {
        range.setStartBefore(last);
      } else {
        range.selectNodeContents(editable);
        range.collapse(false);
      }
      range.collapse(true);
      sel.removeAllRanges();
      sel.addRange(range);
      return;
    }

    if (!endNode) {
      endNode = startNode;
      endOff = startOff;
    }

    const range = document.createRange();
    const startEmoji = findEmojiSpan(startNode);
    if (startEmoji && editable.contains(startEmoji)) {
      if (startOff === 0) range.setStartBefore(startEmoji);
      else range.setStartAfter(startEmoji);
    } else {
      range.setStart(startNode, Math.min(startOff, startNode.data.length));
    }

    const endEmoji = findEmojiSpan(endNode);
    if (endEmoji && editable.contains(endEmoji)) {
      if (endOff === 0) range.setEndBefore(endEmoji);
      else range.setEndAfter(endEmoji);
    } else {
      range.setEnd(endNode, Math.min(endOff, endNode.data.length));
    }

    sel.removeAllRanges();
    sel.addRange(range);
  };

  const emitInput = (editable: HTMLElement) => {
    editable.dispatchEvent(new Event('input', { bubbles: true }));
  };

  const insertAtCaret = (text: string): void => {
    if (text === '\n') {
      editorApi.insertBreak();
      return;
    }

    let editable = getActiveEditable();
    if (!editable) {
      editorApi.focus();
      editable = getActiveEditable();
    }
    if (!editable) return;

    editable.focus({ preventScroll: true });
    let range = getActiveRange(editable);
    if (!range) {
      editorApi.focus();
      editable = getActiveEditable();
      if (!editable) return;
      range = getActiveRange(editable);
    }
    if (!range) return;

    if (!range.collapsed) {
      range.deleteContents();
    }

    const insideEmoji = findEmojiSpan(range.startContainer);
    if (insideEmoji && editable.contains(insideEmoji)) {
      range.setStartAfter(insideEmoji);
      range.collapse(true);
    }

    if (text) {
      if (editable.childNodes.length === 1 && editable.firstChild?.nodeName === 'BR') {
        editable.firstChild.remove();
        range.setStart(editable, 0);
        range.collapse(true);
      }

      if (EMOJI_TEST_RE.test(text)) {
        const { frag, lastNode } = buildTextAndEmojiFragment(text);
        range.insertNode(frag);
        if (lastNode) {
          range.setStartAfter(lastNode);
          range.collapse(true);
        }
      } else if (range.startContainer.nodeType === Node.TEXT_NODE && !isInsideMarker(range.startContainer)) {
        const textNode = range.startContainer as Text;
        const off = range.startOffset;
        textNode.insertData(off, text);
        range.setStart(textNode, off + text.length);
        range.collapse(true);
      } else {
        const node = document.createTextNode(text);
        range.insertNode(node);
        range.setStartAfter(node);
        range.collapse(true);
      }
      const sel = window.getSelection();
      sel?.removeAllRanges();
      sel?.addRange(range);
    }

    emitInput(editable);
  };

  return createCustomAdapter({
    getElement: () => getActiveEditable() ?? editorContent,
    focus: () => editorApi.focus(),
    blur: () => {
      const el = document.activeElement as HTMLElement | null;
      if (el && editorContent.contains(el)) el.blur();
    },

    getText: () => {
      const editable = getActiveEditable();
      return editable ? getEditableText(editable) : '';
    },

    getSelection: () => {
      const editable = getActiveEditable();
      if (!editable) return { start: 0, end: 0 };
      const range = getActiveRange(editable);
      if (!range) {
        const len = getEditableText(editable).length;
        return { start: len, end: len };
      }
      return {
        start: offsetInEditable(editable, range.startContainer, range.startOffset),
        end: offsetInEditable(editable, range.endContainer, range.endOffset),
      };
    },

    setSelection: ({ start, end }: { start: number; end?: number }) => {
      const editable = getActiveEditable();
      if (!editable) return;
      setOffsetsInEditable(editable, start, end ?? start);
    },

    insertText: (text: string) => insertAtCaret(text ?? ''),
    replaceSelection: (text: string) => insertAtCaret(text ?? ''),

    deleteBackward: () => {
      const editable = getActiveEditable();
      if (!editable) return;
      const range = getActiveRange(editable);
      if (!range) return;

      if (!range.collapsed) {
        range.deleteContents();
        emitInput(editable);
        return;
      }

      let prevEmoji: HTMLElement | null = null;
      if (range.startContainer === editable && range.startOffset > 0) {
        prevEmoji = findEmojiSpan(editable.childNodes[range.startOffset - 1]);
      } else if (range.startContainer.nodeType === Node.TEXT_NODE && range.startOffset === 0) {
        prevEmoji = findEmojiSpan(range.startContainer.previousSibling);
      }
      if (prevEmoji && editable.contains(prevEmoji)) {
        prevEmoji.remove();
        emitInput(editable);
        return;
      }

      const start = offsetInEditable(editable, range.startContainer, range.startOffset);
      if (start <= 0) {
        editorApi.deleteAtBoundary();
        return;
      }

      const full = getEditableText(editable);
      const before = full.slice(0, start);
      const cps = Array.from(before);
      const lastCp = cps.pop() ?? '';
      setOffsetsInEditable(editable, start - lastCp.length, start);
      const delRange = getActiveRange(editable);
      if (delRange) delRange.deleteContents();
      emitInput(editable);
    },

    deleteForward: () => {
      const editable = getActiveEditable();
      if (!editable) return;
      const range = getActiveRange(editable);
      if (!range) return;

      if (!range.collapsed) {
        range.deleteContents();
        emitInput(editable);
        return;
      }

      let nextEmoji: HTMLElement | null = null;
      if (range.startContainer === editable && range.startOffset < editable.childNodes.length) {
        nextEmoji = findEmojiSpan(editable.childNodes[range.startOffset]);
      } else if (
        range.startContainer.nodeType === Node.TEXT_NODE &&
        range.startOffset === (range.startContainer as Text).data.length
      ) {
        nextEmoji = findEmojiSpan(range.startContainer.nextSibling);
      }
      if (nextEmoji && editable.contains(nextEmoji)) {
        nextEmoji.remove();
        emitInput(editable);
        return;
      }

      const start = offsetInEditable(editable, range.startContainer, range.startOffset);
      const full = getEditableText(editable);
      if (start >= full.length) return;
      const firstCp = Array.from(full.slice(start))[0] ?? '';
      setOffsetsInEditable(editable, start, start + firstCp.length);
      const delRange = getActiveRange(editable);
      if (delRange) delRange.deleteContents();
      emitInput(editable);
    },

    replaceBeforeCaret: (deleteLen: number, text: string) => {
      const editable = getActiveEditable();
      if (!editable) {
        if (text) insertAtCaret(text);
        return;
      }
      const range = getActiveRange(editable);
      const full = getEditableText(editable);
      const start = range ? offsetInEditable(editable, range.startContainer, range.startOffset) : full.length;
      const end = range ? offsetInEditable(editable, range.endContainer, range.endOffset) : full.length;

      const beforeCps = Array.from(full.slice(0, start));
      const del = Math.min(deleteLen ?? 0, beforeCps.length);
      const keptStr = beforeCps.slice(0, beforeCps.length - del).join('');
      setOffsetsInEditable(editable, keptStr.length, end);
      insertAtCaret(text ?? '');
    },

    getTextBeforeCaret: () => {
      const editable = getActiveEditable();
      if (!editable) return '';
      const range = getActiveRange(editable);
      const full = getEditableText(editable);
      if (!range) return full;
      const start = offsetInEditable(editable, range.startContainer, range.startOffset);
      return full.slice(0, start);
    },

    getCaretRect: () => {
      const editable = getActiveEditable();
      const range = editable ? getActiveRange(editable) : null;
      return measureCaretRect(range, editable ?? editorContent);
    },
  });
}

function collectPlainText(nodes: EditorBlockNode[]): string {
  const lines: string[] = [];
  const walk = (list: EditorBlockNode[]) => {
    for (const node of list) {
      const t = (node.text ?? '').trim();
      if (t) lines.push(t);
      if (node.children?.length) walk(node.children);
    }
  };
  walk(nodes);
  return lines.join('\n').trim();
}

function hasRichFormatting(nodes: EditorBlockNode[]): boolean {
  if (nodes.length > 1) return true;
  const only = nodes[0];
  if (!only) return false;
  if (only.type !== 'paragraph' || (only.children && only.children.length > 0)) return true;
  return /<(?:b|strong|i|em|u|a|br)\b/i.test(only.html || '');
}

export function useRichComposer(
  hostRef: Ref<HTMLElement | null>,
  opts: {
    baseUrl: string;
    initialDisabled?: boolean;
    onSend: () => void;
    onPasteFiles?: (files: File[]) => void;
    onCursorTextChange?: (textBeforeCaret: string, composition?: string) => void;
    onBeforeKeydown?: (e: KeyboardEvent) => boolean;
  },
) {
  const { useBuiltinIme, setBuiltinIme, toggleBuiltinImePref } = useImePreference();
  const mode = ref<'mongol' | 'latin'>('mongol');
  const isMobileProfile = ref(false);
  const keyboardVisible = ref(false);
  const hasContent = ref(false);

  let pendingDisabled = Boolean(opts.initialDisabled);
  let editorApi: MongolianEditorAPI | null = null;
  let editorContentEl: HTMLElement | null = null;
  let adapter: ReturnType<typeof createCustomAdapter> | null = null;
  let ime: MglImeInstance | null = null;
  let overlayObserver: ResizeObserver | null = null;
  let blockAttrObserver: MutationObserver | null = null;
  let rafId = 0;

  function syncMobileInputMode(): void {
    if (!editorContentEl) return;
    const suppress = isMobileProfile.value && useBuiltinIme.value;
    editorContentEl.querySelectorAll<HTMLElement>('.block-content[contenteditable="true"]').forEach((el) => {
      if (suppress) {
        el.setAttribute('inputmode', 'none');
        el.setAttribute('virtualkeyboardpolicy', 'manual');
      } else {
        el.removeAttribute('inputmode');
        el.removeAttribute('virtualkeyboardpolicy');
      }
    });
  }

  const IME_BAR_HEIGHT = 34;

  function syncKeyboardOffset(): void {
    const root = document.documentElement;
    if (!ime || ime.profile !== 'mobile' || !useBuiltinIme.value || !keyboardVisible.value) {
      root.style.setProperty('--xamt-ime-kb-raw', '0px');
      root.style.setProperty('--xamt-kb-h', '0px');
      root.classList.remove('xamt-kb-open');
      return;
    }

    const kbH = ime.keyboardEl?.visible ? ime.keyboardEl.offsetHeight || 280 : 0;
    if (kbH <= 0) {
      root.style.setProperty('--xamt-ime-kb-raw', '0px');
      root.style.setProperty('--xamt-kb-h', '0px');
      root.classList.remove('xamt-kb-open');
      return;
    }

    // Float candidate bar over page content right above the 34px IME bar;
    // do NOT add candidate height into --xamt-kb-h so layout never jumps.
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

  function scheduleSyncOffset(): void {
    if (rafId) cancelAnimationFrame(rafId);
    rafId = requestAnimationFrame(() => {
      rafId = 0;
      ime?.syncMobileChrome();
      syncKeyboardOffset();
    });
  }

  function dismissImeComposition(): void {
    const c = ime?.core;
    if (typeof c?.dismissComposition === 'function') {
      c.dismissComposition();
    } else if (typeof c?.cancelComposition === 'function') {
      c.cancelComposition();
    }
  }

  function showKeyboard(): void {
    if (!ime || ime.profile !== 'mobile' || !useBuiltinIme.value || pendingDisabled) return;
    ime.showKeyboard();
    keyboardVisible.value = true;
    scheduleSyncOffset();
  }

  function hideKeyboard(): void {
    dismissImeComposition();
    if (ime?.profile === 'mobile') {
      ime.hideKeyboard();
      keyboardVisible.value = false;
      syncKeyboardOffset();
    }
    const active = document.activeElement as HTMLElement | null;
    if (active && editorContentEl?.contains(active)) {
      active.blur();
    }
  }

  function toggleKeyboard(): void {
    if (keyboardVisible.value) {
      hideKeyboard();
    } else {
      editorApi?.focus();
      showKeyboard();
    }
  }

  function applyPreference(): void {
    if (!ime) return;
    if (useBuiltinIme.value) {
      ime.enable();
      ime.setKeyboardMode('auto');
      if (ime.profile === 'mobile') {
        ime.hideKeyboard();
        keyboardVisible.value = false;
      }
    } else {
      ime.disable();
      ime.setKeyboardMode('system');
      keyboardVisible.value = false;
    }
    syncMobileInputMode();
    syncKeyboardOffset();
  }

  // Sync flush: callers such as toggleEmojiPicker rely on the IME being enabled immediately.
  watch(
    useBuiltinIme,
    () => {
      applyPreference();
    },
    { flush: 'sync' },
  );

  function toggleBuiltinIme(): void {
    toggleBuiltinImePref();
  }

  let shiftDownAt = 0;
  let shiftChorded = false;

  function isEditorFocused(): boolean {
    const active = document.activeElement;
    return Boolean(active && editorContentEl?.contains(active));
  }

  function isOtherEditableFocused(): boolean {
    const active = document.activeElement as HTMLElement | null;
    if (!active || editorContentEl?.contains(active)) return false;
    const tag = active.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || active.isContentEditable;
  }

  function onDesktopShiftKeydown(e: KeyboardEvent): void {
    if (isMobileProfile.value || pendingDisabled || !isEditorFocused()) return;
    if (e.key === 'Shift' && !e.repeat) {
      shiftDownAt = performance.now();
      shiftChorded = false;
    } else if (shiftDownAt > 0) {
      shiftChorded = true;
    }
  }

  function onDesktopShiftKeyup(e: KeyboardEvent): void {
    if (isMobileProfile.value || pendingDisabled || !isEditorFocused()) return;
    if (e.key !== 'Shift') return;
    const elapsed = performance.now() - shiftDownAt;
    const wasTap = shiftDownAt > 0 && !shiftChorded && elapsed < 300;
    shiftDownAt = 0;
    shiftChorded = false;
    if (!wasTap) return;

    if (!useBuiltinIme.value) {
      setBuiltinIme(true);
    }
  }

  function onGlobalKeydown(e: KeyboardEvent): void {
    if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === 'm') {
      if (isOtherEditableFocused()) return;
      e.preventDefault();
      toggleBuiltinIme();
    }
  }

  function onEditorKeydown(e: KeyboardEvent): void {
    if (pendingDisabled) return;
    if (opts.onBeforeKeydown?.(e)) return;
    if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) return;

    if (e.shiftKey) {
      e.preventDefault();
      e.stopImmediatePropagation();
      dismissImeComposition();
      editorApi?.insertBreak();
      return;
    }

    const state = ime?.getState();
    if (useBuiltinIme.value && state?.composing && state.composition.length > 0) {
      return;
    }

    e.preventDefault();
    e.stopImmediatePropagation();
    dismissImeComposition();
    opts.onSend();
  }

  function onEditorFocusIn(): void {
    if (isMobileProfile.value && useBuiltinIme.value && !pendingDisabled && !keyboardVisible.value) {
      syncMobileInputMode();
      showKeyboard();
    }
  }

  function onEditorPointerDown(): void {
    if (isMobileProfile.value && useBuiltinIme.value && !pendingDisabled && !keyboardVisible.value) {
      syncMobileInputMode();
      showKeyboard();
    }
  }

  function syncHasContent(): void {
    const raw = (editorContentEl?.textContent ?? '').replace(/[\s\u200B-\u200D\uFEFF]/g, '');
    hasContent.value = raw.length > 0;
  }

  function wrapRawEmojisInActiveBlocks(): void {
    if (!editorContentEl || ime?.getState().composing) return;
    const editables = editorContentEl.querySelectorAll<HTMLElement>('.block-content[contenteditable="true"]');
    const sel = window.getSelection();

    for (const editable of editables) {
      const toWrap: Text[] = [];
      const walker = document.createTreeWalker(editable, NodeFilter.SHOW_TEXT);
      for (let n = walker.nextNode(); n; n = walker.nextNode()) {
        const textNode = n as Text;
        if (isInsideMarker(textNode) || findEmojiSpan(textNode)) continue;
        if (EMOJI_TEST_RE.test(textNode.data)) toWrap.push(textNode);
      }

      const emptySpans = Array.from(editable.querySelectorAll<HTMLElement>('.mn-emoji')).filter(
        (el) => !(el.textContent ?? '').trim(),
      );
      if (toWrap.length === 0 && emptySpans.length === 0) continue;

      // Record caret relative to editable only when selection is inside this block
      let restoreStart = -1;
      let restoreEnd = -1;
      if (sel && sel.rangeCount > 0) {
        const curRange = sel.getRangeAt(0);
        if (editable.contains(curRange.commonAncestorContainer)) {
          const preStart = document.createRange();
          preStart.setStart(editable, 0);
          preStart.setEnd(curRange.startContainer, curRange.startOffset);
          const preEnd = document.createRange();
          preEnd.setStart(editable, 0);
          preEnd.setEnd(curRange.endContainer, curRange.endOffset);
          restoreStart = (preStart.cloneContents().textContent ?? '').replaceAll(ZWSP, '').length;
          restoreEnd = (preEnd.cloneContents().textContent ?? '').replaceAll(ZWSP, '').length;
        }
      }

      for (const el of emptySpans) el.remove();
      for (const textNode of toWrap) {
        const { frag } = buildTextAndEmojiFragment(textNode.data);
        textNode.parentNode?.replaceChild(frag, textNode);
      }

      if (restoreStart >= 0) {
        const adapterSel = adapter as { setSelection?: (s: { start: number; end: number }) => void };
        adapterSel.setSelection?.({ start: restoreStart, end: restoreEnd });
      }
    }
  }

  function getTextBeforeCaret(): string {
    if (!adapter) return '';
    const fn = (adapter as { getTextBeforeCaret?: () => string }).getTextBeforeCaret;
    return fn ? fn() : '';
  }

  function notifyCursorText(): void {
    if (!opts.onCursorTextChange || !adapter) return;
    opts.onCursorTextChange(getTextBeforeCaret(), ime?.getState().composition ?? '');
  }

  function onSelectionChange(): void {
    if (!opts.onCursorTextChange || !adapter) return;
    if (isEditorFocused() && !pendingDisabled) {
      notifyCursorText();
    } else {
      opts.onCursorTextChange('');
    }
  }

  function onEditorInput(): void {
    wrapRawEmojisInActiveBlocks();
    syncHasContent();
    notifyCursorText();
  }

  const onKbShow = () => {
    keyboardVisible.value = true;
    scheduleSyncOffset();
  };

  const onKbHide = () => {
    keyboardVisible.value = false;
    syncKeyboardOffset();
  };

  function getPayload(): ComposerPayload {
    if (!editorApi) return { text: '', isRich: false };
    const blocks = editorApi.getBlocks();
    const text = collectPlainText(blocks);
    const isRich = Boolean(text) && hasRichFormatting(blocks);
    return {
      text,
      html: isRich ? editorApi.getHtml() : undefined,
      isRich,
    };
  }

  function clear(): void {
    const wasFocused = Boolean(editorContentEl?.contains(document.activeElement));
    dismissImeComposition();
    editorApi?.setBlocks([{ type: 'paragraph', html: '', text: '', children: [] }], { resetHistory: true });
    hasContent.value = false;
    syncMobileInputMode();
    if (wasFocused && !pendingDisabled) {
      editorApi?.focus();
    }
  }

  function setDisabled(disabled: boolean): void {
    pendingDisabled = Boolean(disabled);
    editorApi?.setReadOnly(pendingDisabled);
    if (pendingDisabled) {
      hideKeyboard();
    }
  }

  onMounted(() => {
    const host = hostRef.value;
    if (!host) return;

    editorApi = createEditorCore(host, {
      mode: 'richtext',
      history: true,
      trackBlockIds: true,
      showPrintButton: false,
      initialHtml: '<br>',
      readOnly: pendingDisabled,
      isComposing: () => Boolean(ime?.getState().composing),
      onChange: (nodes) => {
        hasContent.value = collectPlainText(nodes).length > 0;
      },
    });
    if (!editorApi) return;

    editorContentEl = host.querySelector('.editor-content');
    if (!editorContentEl) return;

    editorContentEl.addEventListener('keydown', onEditorKeydown, true);
    editorContentEl.addEventListener('focusin', onEditorFocusIn);
    editorContentEl.addEventListener('pointerdown', onEditorPointerDown);
    editorContentEl.addEventListener('input', onEditorInput);
    editorContentEl.addEventListener('paste', onEditorPaste, true);
    window.addEventListener('keydown', onGlobalKeydown, true);
    window.addEventListener('keydown', onDesktopShiftKeydown, true);
    window.addEventListener('keyup', onDesktopShiftKeyup, true);
    document.addEventListener('selectionchange', onSelectionChange);

    adapter = createBlockScopedAdapter(editorContentEl, editorApi);
    ime = new MglIME({
      target: editorContentEl,
      adapter,
      profile: 'auto',
      keyboard: useBuiltinIme.value ? 'auto' : 'system',
      baseUrl: opts.baseUrl,
      mount: document.body,
      shouldHandle: (ev: Event) => {
        if (pendingDisabled) return false;
        if (ev.type === 'keydown') {
          const ke = ev as KeyboardEvent;
          if (ke.metaKey || ke.ctrlKey) return false;
          // The IME listens on window capture, ahead of onEditorKeydown.
          if (opts.onBeforeKeydown?.(ke)) return false;
          const st = ime?.getState();
          const isComposing = Boolean(st?.composing && st.composition.length > 0);
          // The desktop IME neither maps '@' in Mongolian mode nor lets it through natively.
          if (opts.onCursorTextChange && ke.key === '@' && st?.mode === 'mongol') {
            ke.preventDefault();
            dismissImeComposition();
            (adapter as { insertText?: (text: string) => void } | null)?.insertText?.('@');
            return false;
          }
          if (!isComposing && (ke.key === 'Enter' || ke.key === 'Tab')) {
            return false;
          }
        }
        return true;
      },
    }) as unknown as MglImeInstance;

    isMobileProfile.value = ime.profile === 'mobile';

    ime.on('mgl-ime-mode-change', ({ mode: next }: { mode: 'mongol' | 'latin' }) => {
      mode.value = next;
    });
    ime.on('state', () => {
      if (opts.onCursorTextChange && isEditorFocused()) {
        requestAnimationFrame(() => {
          if (isEditorFocused()) notifyCursorText();
        });
      }
      if (isMobileProfile.value && keyboardVisible.value) {
        syncKeyboardOffset();
        scheduleSyncOffset();
      }
    });

    ime.keyboardEl?.addEventListener('mgl-ime-keyboard-show', onKbShow);
    ime.keyboardEl?.addEventListener('mgl-ime-keyboard-hide', onKbHide);

    if (typeof ResizeObserver !== 'undefined' && ime.keyboardEl) {
      overlayObserver = new ResizeObserver(() => {
        if (isMobileProfile.value && keyboardVisible.value) syncKeyboardOffset();
      });
      overlayObserver.observe(ime.keyboardEl);
    }

    blockAttrObserver = new MutationObserver(() => syncMobileInputMode());
    blockAttrObserver.observe(editorContentEl, { childList: true, subtree: true });

    applyPreference();
  });

  function onEditorPaste(e: ClipboardEvent): void {
    if (pendingDisabled || !opts.onPasteFiles) return;
    const items = e.clipboardData?.files;
    if (!items || items.length === 0) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    opts.onPasteFiles(Array.from(items));
  }

  onBeforeUnmount(() => {
    if (rafId) cancelAnimationFrame(rafId);
    editorContentEl?.removeEventListener('keydown', onEditorKeydown, true);
    editorContentEl?.removeEventListener('focusin', onEditorFocusIn);
    editorContentEl?.removeEventListener('pointerdown', onEditorPointerDown);
    editorContentEl?.removeEventListener('input', onEditorInput);
    editorContentEl?.removeEventListener('paste', onEditorPaste, true);
    window.removeEventListener('keydown', onGlobalKeydown, true);
    window.removeEventListener('keydown', onDesktopShiftKeydown, true);
    window.removeEventListener('keyup', onDesktopShiftKeyup, true);
    document.removeEventListener('selectionchange', onSelectionChange);
    ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-show', onKbShow);
    ime?.keyboardEl?.removeEventListener('mgl-ime-keyboard-hide', onKbHide);
    overlayObserver?.disconnect();
    blockAttrObserver?.disconnect();
    ime?.destroy();
    editorApi?.destroy();
    ime = null;
    adapter = null;
    editorApi = null;

    const root = document.documentElement;
    root.style.setProperty('--xamt-ime-kb-raw', '0px');
    root.style.setProperty('--xamt-kb-h', '0px');
    root.classList.remove('xamt-kb-open');
  });

  return {
    useBuiltinIme,
    mode,
    isMobileProfile,
    keyboardVisible,
    hasContent,
    getPayload,
    clear,
    setDisabled,
    focus: () => {
      if (!pendingDisabled) editorApi?.focus();
    },
    toggleBuiltinIme,
    toggleMode: () => ime?.setMode(mode.value === 'mongol' ? 'latin' : 'mongol'),
    toggleEmojiPicker: (anchor?: Element) => {
      if (pendingDisabled || !ime) return;
      if (isMobileProfile.value) {
        if (!useBuiltinIme.value) {
          setBuiltinIme(true);
          const active = document.activeElement as HTMLElement | null;
          if (active && editorContentEl?.contains(active)) {
            active.blur();
          }
        }
        syncMobileInputMode();
        ime.toggleEmojiPicker(anchor);
        keyboardVisible.value = Boolean(ime.keyboardEl?.visible);
        scheduleSyncOffset();
        return;
      }
      ime.toggleEmojiPicker(anchor);
    },
    hideKeyboard,
    toggleKeyboard,
    commitPending: () => commitImeComposition(ime),
    getBlocksSnapshot: (): EditorBlockNode[] => editorApi?.getBlocks() ?? [],
    setBlocksSnapshot: (blocks: EditorBlockNode[]) => {
      dismissImeComposition();
      const safeBlocks =
        blocks.length > 0 ? blocks : [{ type: 'paragraph', html: '', text: '', children: [] }];
      editorApi?.setBlocks(safeBlocks, { resetHistory: true });
      hasContent.value = collectPlainText(safeBlocks).length > 0;
      syncMobileInputMode();
    },
    getTextBeforeCaret,
    replaceBeforeCaret: (deleteLen: number, text: string) => {
      dismissImeComposition();
      const fn = (adapter as { replaceBeforeCaret?: (d: number, s: string) => void } | null)
        ?.replaceBeforeCaret;
      fn?.(deleteLen, text);
      syncHasContent();
      notifyCursorText();
    },
  };
}
