import { wrapEmoji } from 'mgl-common-ui';

const ALLOWED_TAGS = new Set([
  'DIV', 'P', 'H1', 'H2', 'H3', 'BLOCKQUOTE', 'HR', 'BR',
  'B', 'STRONG', 'I', 'EM', 'U', 'SPAN', 'A', 'INPUT',
]);

const ALLOWED_CLASSES = new Set([
  'block-wrapper', 'block-content', 'block-children',
  'list-marker', 'callout-icon', 'toggle-arrow', 'toggle-title', 'toggle-body',
  'mn-emoji',
]);

export function renderSafeRichHtml(rawHtml: string): string {
  const tpl = document.createElement('template');
  tpl.innerHTML = rawHtml || '';

  const cleanNode = (node: Node): void => {
    if (node.nodeType === Node.TEXT_NODE) {
      if (node.parentElement?.classList.contains('mn-emoji')) {
        return;
      }
      const text = node.textContent ?? '';
      const wrapped = wrapEmoji(text);
      if (wrapped !== text && wrapped.includes('mn-emoji')) {
        const span = document.createElement('span');
        span.innerHTML = wrapped;
        node.parentNode?.replaceChild(span, node);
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
      if (name === 'data-block-type' || name === 'data-checked' || name === 'data-collapsed' || name === 'data-path') {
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
