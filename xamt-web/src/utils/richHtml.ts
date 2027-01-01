const ALLOWED_TAGS = new Set([
  'DIV', 'P', 'H1', 'H2', 'H3', 'BLOCKQUOTE', 'HR', 'BR',
  'B', 'STRONG', 'I', 'EM', 'U', 'SPAN', 'A', 'INPUT',
]);

const ALLOWED_CLASSES = new Set([
  'block-wrapper', 'block-content', 'block-children',
  'list-marker', 'callout-icon', 'toggle-arrow', 'toggle-title', 'toggle-body',
  'mn-emoji',
]);

const EMOJI_SEGMENT_RE =
  /([#*0-9]\uFE0F?\u20E3|\p{Regional_Indicator}{2}|\p{Extended_Pictographic}(?:\uFE0F|\uFE0E|\p{Emoji_Modifier})?(?:\u200D\p{Extended_Pictographic}(?:\uFE0F|\uFE0E|\p{Emoji_Modifier})?)*)/gu;

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

/** Escape plain text safely and wrap emoji runs in `.mn-emoji` spans for vertical-lr rotation. */
export function renderSafeTextHtml(rawText: string): string {
  const text = String(rawText ?? '');
  if (!text) return '';
  let out = '';
  let lastIndex = 0;
  EMOJI_SEGMENT_RE.lastIndex = 0;
  for (let match = EMOJI_SEGMENT_RE.exec(text); match; match = EMOJI_SEGMENT_RE.exec(text)) {
    if (match.index > lastIndex) {
      out += escapeHtml(text.slice(lastIndex, match.index));
    }
    out += `<span class="mn-emoji">${escapeHtml(match[0])}</span>`;
    lastIndex = match.index + match[0].length;
  }
  if (lastIndex < text.length) {
    out += escapeHtml(text.slice(lastIndex));
  }
  return out;
}

function buildEmojiFragment(text: string): DocumentFragment | null {
  EMOJI_SEGMENT_RE.lastIndex = 0;
  let match = EMOJI_SEGMENT_RE.exec(text);
  if (!match) return null;

  const frag = document.createDocumentFragment();
  let lastIndex = 0;
  while (match) {
    if (match.index > lastIndex) {
      frag.appendChild(document.createTextNode(text.slice(lastIndex, match.index)));
    }
    const span = document.createElement('span');
    span.className = 'mn-emoji';
    span.textContent = match[0];
    frag.appendChild(span);
    lastIndex = match.index + match[0].length;
    match = EMOJI_SEGMENT_RE.exec(text);
  }
  if (lastIndex < text.length) {
    frag.appendChild(document.createTextNode(text.slice(lastIndex)));
  }
  return frag;
}

export function renderSafeRichHtml(rawHtml: string): string {
  const tpl = document.createElement('template');
  tpl.innerHTML = rawHtml || '';

  const cleanNode = (node: Node): void => {
    if (node.nodeType === Node.TEXT_NODE) {
      if (node.parentElement?.classList.contains('mn-emoji')) {
        return;
      }
      const text = node.textContent ?? '';
      const frag = buildEmojiFragment(text);
      if (frag) {
        node.parentNode?.replaceChild(frag, node);
      }
      return;
    }

    if (node.nodeType !== Node.ELEMENT_NODE) {
      node.parentNode?.removeChild(node);
      return;
    }

    const el = node as HTMLElement;
    if (!ALLOWED_TAGS.has(el.tagName)) {
      el.remove();
      return;
    }

    if (el.tagName === 'INPUT' && el.getAttribute('type') !== 'checkbox') {
      el.remove();
      return;
    }

    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      if (name === 'class') {
        const kept = attr.value.split(/\s+/).filter((c) => ALLOWED_CLASSES.has(c));
        if (kept.length) el.setAttribute('class', kept.join(' '));
        else el.removeAttribute('class');
        continue;
      }
      if (
        name === 'data-block-type' ||
        name === 'data-checked' ||
        name === 'data-collapsed' ||
        name === 'data-path'
      ) {
        continue;
      }
      if (el.tagName === 'A' && name === 'href') {
        try {
          const u = new URL(attr.value, window.location.origin);
          if (u.protocol === 'http:' || u.protocol === 'https:' || u.protocol === 'mailto:') {
            el.setAttribute('href', u.href);
            el.setAttribute('target', '_blank');
            el.setAttribute('rel', 'noopener noreferrer');
            continue;
          }
        } catch {
          // fall through to remove
        }
      }
      if (el.tagName === 'INPUT' && (name === 'type' || name === 'checked')) {
        el.setAttribute('disabled', 'true');
        continue;
      }
      el.removeAttribute(attr.name);
    }

    Array.from(el.childNodes).forEach(cleanNode);
  };

  Array.from(tpl.content.childNodes).forEach(cleanNode);
  return tpl.innerHTML;
}
