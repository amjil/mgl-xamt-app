/* mongolian-editor v0.2.0 (nogit) — built from src/, do not edit vendored copy directly */

// src/styles.js
var EDITOR_CSS = `
    .mgl-editor-scope {
        --mgl-border-color: var(--border-color, #ddd);
        --mgl-bg-color: var(--bg-color, #f9f9f9);
        --mgl-accent: var(--accent, #007bff);
        --mgl-callout-bg: var(--callout-bg, #fff8e1);
        --mgl-callout-border: var(--callout-border, #ffd54f);
        --mgl-editor-padding: var(--editor-padding, 20px);
        --mgl-image-frame-padding: var(--image-frame-padding, 6px);
        --mgl-block-gap: var(--block-gap, 10px);
        --mgl-block-indent: var(--block-indent, 28px);
        height: 100%;
        min-height: 0;
    }
    .mgl-editor-scope * { box-sizing: border-box; }
    .mgl-editor-scope .editor-container {
        max-width: 960px;
        margin: 0 auto;
        background: #fff;
        border: 1px solid var(--mgl-border-color);
        border-radius: 8px;
        box-shadow: 0 4px 6px rgba(0,0,0,0.05);
        overflow: hidden;
        display: flex;
        flex-direction: column;
        height: 100%;
    }
    .mgl-editor-scope .toolbar {
        display: flex; gap: 6px; padding: 10px 12px;
        background-color: var(--mgl-bg-color);
        border-bottom: 1px solid var(--mgl-border-color);
        flex-wrap: nowrap; align-items: center; flex-shrink: 0;
        overflow-x: auto; -webkit-overflow-scrolling: touch;
        scrollbar-width: none; -ms-overflow-style: none;
    }
    .mgl-editor-scope .toolbar::-webkit-scrollbar { display: none; }
    .mgl-editor-scope .toolbar-group {
        display: flex; gap: 4px; align-items: center; flex-shrink: 0;
        user-select: none; -webkit-user-select: none; -webkit-touch-callout: none;
    }
    .mgl-editor-scope .toolbar-sep { width: 1px; height: 22px; background: #ccc; margin: 0 4px; flex-shrink: 0; }
    .mgl-editor-scope .toolbar button {
        padding: 8px 12px; min-height: 36px; background: #fff; border: 1px solid var(--mgl-border-color);
        border-radius: 4px; cursor: pointer; font-size: 13px; white-space: nowrap;
        flex-shrink: 0; touch-action: manipulation;
    }
    .mgl-editor-scope .toolbar button:hover { background: #e9e9e9; }
    .mgl-editor-scope .toolbar button:disabled { opacity: 0.4; cursor: default; background: #fff; }
    .mgl-editor-scope .toolbar button.active { background: #e7f1ff; border-color: var(--mgl-accent); color: var(--mgl-accent); }

    .mgl-editor-scope .image-size-controls { display: none; align-items: center; gap: 6px; font-size: 13px; color: #555; flex-shrink: 0; }
    .mgl-editor-scope .image-size-controls.visible { display: flex; }
    .mgl-editor-scope .image-size-controls input[type="number"] {
        width: 64px; padding: 4px 6px; border: 1px solid var(--mgl-border-color);
        border-radius: 4px; font-size: 16px;
    }

    /* Mongolian vertical editing area */
    .mgl-editor-scope .editor-content {
        writing-mode: vertical-lr;
        -webkit-writing-mode: vertical-lr;
        font-family: "Mongolian Baiti", "MenksoftQagan", "OyunQaganTig", sans-serif;
        font-size: 20px; line-height: 2; flex: 1;
        height: 100%; min-height: 0; max-height: 100%;
        width: 100%;
        padding: var(--mgl-editor-padding); overflow-y: hidden; overflow-x: auto;
        outline: none; text-align: left; cursor: text;
        overscroll-behavior-x: none; -webkit-overflow-scrolling: touch;
        box-sizing: border-box;
    }

    /* Nested block scaffolding */
    .mgl-editor-scope .block-wrapper { display: block; margin: 0; max-height: 100%; }
    .mgl-editor-scope .block-content {
        display: block; margin: 0 var(--mgl-block-gap) 0 0; padding: 0;
        outline: none; min-height: 1em; max-height: 100%;
        white-space: pre-wrap; overflow-wrap: anywhere;
        box-sizing: border-box;
    }
    .mgl-editor-scope .editor-content [data-block-type="paragraph"] > .block-content {
        text-indent: 2em;
    }
    /* In vertical mode, indent shifts text downward via padding-top */
    .mgl-editor-scope .block-children {
        display: block; margin: 0; max-height: 100%;
        padding-top: var(--mgl-block-indent);
        border-top: 1px solid #ececec;
        box-sizing: border-box;
    }
    .mgl-editor-scope .block-children:empty { display: none; padding: 0; border: 0; }
    .mgl-editor-scope .block-wrapper[data-collapsed="true"] > .block-children { display: none; }

    .mgl-editor-scope .editor-content h1 { font-size: 32px; font-weight: bold; }
    .mgl-editor-scope .editor-content h2 { font-size: 26px; font-weight: bold; }
    .mgl-editor-scope .editor-content h3 { font-size: 22px; font-weight: bold; }
    .mgl-editor-scope .editor-content blockquote {
        border-top: 3px solid #bbb; padding-top: 10px; color: #444;
    }
    .mgl-editor-scope .editor-content [data-block-type="list-item"] .list-marker {
        width: 6px; height: 6px; border-radius: 50%; background: #666;
    }
    .mgl-editor-scope .editor-content [data-block-type="ordered-list-item"] .list-marker {
        font-size: 13px; line-height: 1; font-family: sans-serif; color: #555;
    }
    .mgl-editor-scope .editor-content hr {
        border: none; width: 2px; height: 100%; background: #ccc; margin: 0 16px; padding: 0;
    }
    .mgl-editor-scope .editor-content .list-marker,
    .mgl-editor-scope .editor-content [data-block-type="task"] input[type="checkbox"],
    .mgl-editor-scope .editor-content .callout-icon,
    .mgl-editor-scope .editor-content .toggle-arrow {
        display: inline-block; writing-mode: horizontal-tb; -webkit-writing-mode: horizontal-tb;
        vertical-align: middle; margin: 0 0 8px 0; margin-inline-end: 8px; user-select: none;
    }
    .mgl-editor-scope .editor-content [data-block-type="task"] input[type="checkbox"] { cursor: pointer; }
    .mgl-editor-scope .editor-content [data-block-type="task"][data-checked="true"] > .block-content { text-decoration: line-through; color: #888; }
    .mgl-editor-scope .editor-content [data-block-type="callout"] {
        background: var(--mgl-callout-bg); border: 1px solid var(--mgl-callout-border);
        border-radius: 8px; padding: 12px; margin: 0 var(--mgl-block-gap) 0 0;
    }
    .mgl-editor-scope .editor-content [data-block-type="callout"] > .block-content { margin: 0; }
    .mgl-editor-scope .editor-content .callout-icon { font-size: 20px; line-height: 1; }
    .mgl-editor-scope .editor-content .toggle-arrow { cursor: pointer; color: #666; font-size: 16px; line-height: 1; }
    .mgl-editor-scope .editor-content [data-block-type="toggle"] .toggle-title { outline: none; min-height: 1em; font-weight: 600; }
    .mgl-editor-scope .editor-content [data-block-type="toggle"] .toggle-body { outline: none; min-height: 1em; opacity: 0.9; }
    .mgl-editor-scope .editor-content [data-block-type="toggle"][data-collapsed="true"] > .block-content .toggle-body,
    .mgl-editor-scope .editor-content [data-block-type="toggle"][data-collapsed="true"] > .block-children { display: none; }

    .mgl-editor-scope .editor-content [data-block-type="bookmark"] > .block-content {
        writing-mode: horizontal-tb; border: 1px solid #ddd; border-radius: 8px; padding: 12px;
        width: 220px; max-height: 100%; overflow: auto; background: #fff;
        box-shadow: 0 2px 4px rgba(0,0,0,0.05); cursor: default;
    }
    .mgl-editor-scope .editor-content [data-block-type="bookmark"] .bm-domain {
        width: 36px; height: 36px; border-radius: 50%; background: #e7f1ff; color: var(--mgl-accent);
        display: flex; align-items: center; justify-content: center; font-weight: bold; margin-bottom: 10px;
    }
    .mgl-editor-scope .editor-content [data-block-type="bookmark"] .bm-title { font-weight: 600; font-size: 14px; margin-bottom: 4px; word-break: break-word; }
    .mgl-editor-scope .editor-content [data-block-type="bookmark"] .bm-desc { font-size: 12px; color: #666; margin-bottom: 6px; word-break: break-word; }
    .mgl-editor-scope .editor-content [data-block-type="bookmark"] .bm-url { font-size: 11px; color: #1565c0; word-break: break-all; }

    .mgl-editor-scope .editor-content .editor-image {
        position: relative; writing-mode: horizontal-tb; height: auto; width: fit-content;
        max-height: 100%; padding: var(--mgl-image-frame-padding); cursor: pointer; display: block;
    }
    .mgl-editor-scope .editor-content .editor-image.selected { outline: 2px solid var(--mgl-accent); outline-offset: 2px; }
    .mgl-editor-scope .editor-content .editor-image img {
        display: block; max-height: 100%;
        border-radius: 4px; object-fit: fill; user-select: none; -webkit-user-drag: none;
    }
    .mgl-editor-scope .editor-content .editor-image .resize-handle {
        position: absolute; width: 20px; height: 20px; background: var(--mgl-accent); border: 1px solid #fff;
        border-radius: 2px; display: none; z-index: 2; touch-action: none;
    }
    .mgl-editor-scope .editor-content .editor-image.selected .resize-handle { display: block; }
    .mgl-editor-scope .editor-content .editor-image .resize-handle.nw { top: 0; left: 0; cursor: nwse-resize; }
    .mgl-editor-scope .editor-content .editor-image .resize-handle.ne { top: 0; right: 0; cursor: nesw-resize; }
    .mgl-editor-scope .editor-content .editor-image .resize-handle.sw { bottom: 0; left: 0; cursor: nesw-resize; }
    .mgl-editor-scope .editor-content .editor-image .resize-handle.se { bottom: 0; right: 0; cursor: nwse-resize; }
`;
function injectEditorStyles() {
  if (document.getElementById("mgl-editor-style")) return;
  const style = document.createElement("style");
  style.id = "mgl-editor-style";
  style.textContent = EDITOR_CSS;
  document.head.appendChild(style);
}
function injectPluginStyle(plugin) {
  if (!plugin || !plugin.css) return;
  const id = "mgl-plugin-style-" + plugin.type;
  if (document.getElementById(id)) return;
  const extra = document.createElement("style");
  extra.id = id;
  extra.textContent = plugin.css;
  document.head.appendChild(extra);
}

// src/sanitize.js
var SAFE_PROTOCOLS = /* @__PURE__ */ new Set(["http:", "https:", "mailto:", "tel:"]);
var SAFE_DATA_IMAGE_RE = /^data:image\/(?:png|jpe?g|gif|webp|avif|bmp);base64,/i;
var URL_ATTRS = /* @__PURE__ */ new Set(["href", "src", "xlink:href", "data-url", "action", "formaction", "poster"]);
var DANGEROUS_TAGS = "script, style, iframe, object, embed, form, link, meta, base, svg, math, template, noscript";
function safeUrl(input, { allowDataImage = false } = {}) {
  const raw = String(input == null ? "" : input).trim();
  if (!raw) return null;
  if (allowDataImage && SAFE_DATA_IMAGE_RE.test(raw)) return raw;
  let url;
  try {
    url = new URL(raw, window.location.href);
  } catch {
    return null;
  }
  if (SAFE_PROTOCOLS.has(url.protocol)) return url.href;
  return null;
}
function sanitizeStyleForImage(styleText) {
  const safeParts = [];
  String(styleText || "").split(";").forEach((decl) => {
    const m = decl.trim().match(/^(width|height)\s*:\s*(\d+(?:\.\d+)?px)$/i);
    if (m) safeParts.push(`${m[1].toLowerCase()}: ${m[2]}`);
  });
  return safeParts.join("; ");
}
function sanitize(root) {
  root.querySelectorAll(DANGEROUS_TAGS).forEach((n) => n.remove());
  root.querySelectorAll("*").forEach((el) => {
    const tag = el.tagName;
    Array.from(el.attributes).forEach(({ name, value }) => {
      const lower = name.toLowerCase();
      if (lower.startsWith("on") || lower === "srcdoc" || lower === "srcset") {
        el.removeAttribute(name);
        return;
      }
      if (lower === "style") {
        if (tag === "IMG") {
          const clean = sanitizeStyleForImage(value);
          if (clean) el.setAttribute("style", clean);
          else el.removeAttribute("style");
        } else {
          el.removeAttribute("style");
        }
        return;
      }
      if (URL_ATTRS.has(lower)) {
        const allowDataImage = tag === "IMG" && lower === "src" || el.classList.contains("editor-image") && lower === "data-url";
        const cleaned = safeUrl(value, { allowDataImage });
        if (!cleaned) el.removeAttribute(name);
        else el.setAttribute(name, cleaned);
      }
    });
  });
}
function sanitizeHtmlFragment(html) {
  const tpl = document.createElement("template");
  tpl.innerHTML = String(html == null ? "" : html);
  sanitize(tpl.content);
  return tpl.innerHTML;
}
function escapeHtml(text) {
  return String(text == null ? "" : text).replace(/[&<>]/g, (ch) => ch === "&" ? "&amp;" : ch === "<" ? "&lt;" : "&gt;");
}
function unwrapOuterTag(html, tagName) {
  const s = String(html == null ? "" : html).trim();
  if (!s || !tagName) return s;
  const re = new RegExp(`^<${tagName}(\\s[^>]*)?>([\\s\\S]*)<\\/${tagName}>$`, "i");
  const m = s.match(re);
  return m ? m[2] : s;
}
function domainInitial(url) {
  try {
    return (new URL(url).hostname || "#").charAt(0).toUpperCase();
  } catch {
    return "#";
  }
}

// src/dom.js
var MIN_SIZE = 40;
var ZWSP = "​";
var MARKER_SELECTOR = '.list-marker, .callout-icon, .toggle-arrow, input[type="checkbox"]';
var DIRECT_MARKER_SELECTOR = ':scope > .list-marker, :scope > .callout-icon, :scope > .toggle-arrow, :scope > input[type="checkbox"]';
var BLOCK_STATE_ATTRS = ["checked", "collapsed", "index"];
var PLAIN_BLOCK_TAGS = {
  paragraph: "p",
  "heading-1": "h1",
  "heading-2": "h2",
  "heading-3": "h3",
  blockquote: "blockquote"
};
function markerSpan(className, content = "") {
  const span = document.createElement("span");
  span.className = className;
  span.textContent = content;
  return span;
}
var BLOCK_MARKERS = {
  "list-item": () => markerSpan("list-marker"),
  "ordered-list-item": () => markerSpan("list-marker"),
  callout: () => markerSpan("callout-icon", "💡"),
  task: () => {
    const box = document.createElement("input");
    box.type = "checkbox";
    return box;
  }
};
var BLOCK_DATA = {
  task: { checked: "false" },
  toggle: { collapsed: "false" }
};
var CONVERTIBLE = [
  "paragraph",
  "heading-1",
  "heading-2",
  "heading-3",
  "blockquote",
  "list-item",
  "ordered-list-item",
  "task",
  "callout",
  "toggle"
];
var CONTINUING = /* @__PURE__ */ new Set(["paragraph", "list-item", "ordered-list-item", "task"]);
var NOTES_INHERIT = /* @__PURE__ */ new Set(["list-item", "ordered-list-item", "blockquote", "toggle"]);
function newId() {
  try {
    if (globalThis.crypto && typeof crypto.randomUUID === "function") {
      return crypto.randomUUID();
    }
  } catch {
  }
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
    const r = Math.random() * 16 | 0;
    const v = c === "x" ? r : r & 3 | 8;
    return v.toString(16);
  });
}
function contentOf(wrapper) {
  return wrapper ? wrapper.querySelector(":scope > .block-content") : null;
}
function childrenOf(wrapper, create = false) {
  if (!wrapper) return null;
  let box = wrapper.querySelector(":scope > .block-children");
  if (!box && create) {
    box = document.createElement("div");
    box.className = "block-children";
    wrapper.appendChild(box);
  }
  return box;
}
function pruneChildren(wrapper) {
  const box = wrapper && wrapper.querySelector(":scope > .block-children");
  if (box && !box.children.length) box.remove();
}
function contentContainer(wrapper) {
  const content = contentOf(wrapper);
  if (!content) return wrapper;
  return content.querySelector(":scope > .toggle-title") || content;
}
function isNested(wrapper) {
  return !!wrapper && !!wrapper.parentElement && wrapper.parentElement.classList.contains("block-children");
}
function isCollapsed(wrapper) {
  return !!wrapper && wrapper.dataset.collapsed === "true";
}
function isInsideMarker(node) {
  if (!node) return false;
  const el = node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement;
  return !!(el && el.closest(MARKER_SELECTOR));
}
function isBeforeMarker(target, node, offset) {
  const marker = target && target.querySelector(DIRECT_MARKER_SELECTOR);
  if (!marker) return false;
  if (isInsideMarker(node)) return true;
  const zwsp = marker.nextSibling;
  if (node === target) return offset <= (zwsp && zwsp.nodeType === Node.TEXT_NODE ? 1 : 0);
  if (zwsp && node === zwsp && zwsp.data.startsWith(ZWSP)) return offset === 0;
  return false;
}
function editablesOf(wrapper) {
  const content = contentOf(wrapper);
  if (!content) return [];
  const list = content.getAttribute("contenteditable") === "true" ? [content] : [];
  content.querySelectorAll('[contenteditable="true"]').forEach((el) => list.push(el));
  return list;
}
function plainText(content) {
  if (!content) return "";
  const clone = content.cloneNode(true);
  clone.querySelectorAll(".resize-handle").forEach((n) => n.remove());
  clone.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
  return clone.textContent.replace(/\u200b/g, "").replace(/\s+/g, " ").trim();
}
function createDomHelpers({ editor, atomicTypes, notesMode, getStructureObserver, isDestroyed }) {
  let renumbering = false;
  function normalizeContentHtml(html, verbatim = false) {
    const stripped = String(html == null ? "" : html).replace(/\u200b/g, "").replace(/(?:<br\s*\/?>)+$/i, "");
    return notesMode || verbatim ? stripped : stripped.trim();
  }
  function isAtomic(wrapper) {
    return !!wrapper && wrapper.nodeType === Node.ELEMENT_NODE && atomicTypes.has(wrapper.dataset.blockType);
  }
  function blockOf(node) {
    if (!node || node === editor || !editor.contains(node)) return null;
    const el = node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement;
    const wrapper = el && el.closest(".block-wrapper");
    return wrapper && editor.contains(wrapper) ? wrapper : null;
  }
  function lastBlock(scope = editor) {
    const list = scope.querySelectorAll(":scope > .block-wrapper");
    const last = list[list.length - 1];
    if (!last) return null;
    const box = childrenOf(last);
    return box && lastBlock(box) || last;
  }
  function currentBlock() {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return lastBlock();
    const range = sel.getRangeAt(0);
    let node = range.startContainer;
    if (node.nodeType === Node.ELEMENT_NODE) {
      node = node.childNodes[range.startOffset] || node.lastChild || node;
    }
    return blockOf(node) || lastBlock();
  }
  function nextBlock(wrapper) {
    const box = childrenOf(wrapper);
    if (box && box.children.length && !isCollapsed(wrapper)) return box.firstElementChild;
    let node = wrapper;
    while (node) {
      const sibling = node.nextElementSibling;
      if (sibling && sibling.classList.contains("block-wrapper")) return sibling;
      const parentBox = node.parentElement;
      if (!parentBox || !parentBox.classList.contains("block-children")) return null;
      node = parentBox.parentElement;
    }
    return null;
  }
  function prevBlock(wrapper) {
    const sibling = wrapper.previousElementSibling;
    if (sibling && sibling.classList.contains("block-wrapper")) {
      let node = sibling;
      for (; ; ) {
        const box = childrenOf(node);
        if (box && box.children.length && !isCollapsed(node)) node = box.lastElementChild;
        else return node;
      }
    }
    const parentBox = wrapper.parentElement;
    if (parentBox && parentBox.classList.contains("block-children")) return parentBox.parentElement;
    return null;
  }
  function stepToEditable(wrapper, step) {
    let node = step(wrapper);
    while (node && isAtomic(node)) node = step(node);
    return node;
  }
  function editableParts(wrapper) {
    const content = contentOf(wrapper);
    if (!content || isAtomic(wrapper)) return [];
    const title = content.querySelector(":scope > .toggle-title");
    if (!title) return [content];
    const body = content.querySelector(":scope > .toggle-body");
    return body && !isCollapsed(wrapper) ? [title, body] : [title];
  }
  function activeEditablePart(wrapper) {
    const parts = editableParts(wrapper);
    if (!parts.length) return null;
    const sel = window.getSelection();
    if (sel && sel.rangeCount) {
      const node = sel.getRangeAt(0).startContainer;
      const found = parts.find((p) => p === node || p.contains(node));
      if (found) return found;
    }
    return parts[0];
  }
  function isBlockEmpty(wrapper) {
    const target = contentContainer(wrapper);
    if (!target || target.querySelector("img")) return false;
    const clone = target.cloneNode(true);
    clone.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
    return clone.textContent.replace(/\u200b/g, "").trim() === "";
  }
  function cleanPartHtml(el) {
    if (!el) return "";
    const clone = el.cloneNode(true);
    clone.querySelectorAll(".resize-handle").forEach((n) => n.remove());
    clone.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
    return normalizeContentHtml(clone.innerHTML);
  }
  function blockContentHtml(wrapper) {
    const content = contentOf(wrapper);
    if (!content) return "";
    const title = content.querySelector(":scope > .toggle-title");
    if (!title) return cleanPartHtml(content);
    const body = content.querySelector(":scope > .toggle-body");
    return [cleanPartHtml(title), cleanPartHtml(body)].filter(Boolean).join("<br>");
  }
  function visibleEditableBlocks() {
    return Array.from(editor.querySelectorAll(".block-wrapper")).filter((w) => {
      if (isAtomic(w)) return false;
      const owner = w.parentElement && w.parentElement.closest(".block-wrapper");
      return !(owner && owner.closest('.block-wrapper[data-collapsed="true"]'));
    });
  }
  function renumberOrderedLists(scope = editor, prefix = "") {
    let n = 0;
    Array.from(scope.children).forEach((el) => {
      if (!el.classList || !el.classList.contains("block-wrapper")) return;
      let childPrefix = "";
      if (el.dataset.blockType === "ordered-list-item") {
        n += 1;
        const path = prefix + n;
        el.dataset.index = String(n);
        el.dataset.path = path;
        childPrefix = path + ".";
        const marker = el.querySelector(":scope > .block-content .list-marker");
        const label = path + ".";
        if (marker && marker.textContent !== label) marker.textContent = label;
      } else {
        n = 0;
      }
      const box = childrenOf(el);
      if (box) renumberOrderedLists(box, childPrefix);
    });
  }
  function scheduleRenumber() {
    if (renumbering || isDestroyed()) return;
    renumbering = true;
    if (editor.querySelector('[data-block-type="ordered-list-item"]')) {
      renumberOrderedLists();
    }
    const observer = getStructureObserver();
    if (observer) observer.takeRecords();
    renumbering = false;
  }
  function repairBlockMarker(wrapper, onCaretFix) {
    if (!wrapper || isAtomic(wrapper)) return false;
    const type = wrapper.dataset.blockType;
    if (!type || PLAIN_BLOCK_TAGS[type]) return false;
    const content = contentOf(wrapper);
    if (!content) return false;
    let target = content;
    let marker = null;
    let repaired = false;
    if (type === "toggle") {
      let title = content.querySelector(":scope > .toggle-title");
      if (!title) {
        title = document.createElement("div");
        title.className = "toggle-title";
        const body = content.querySelector(":scope > .toggle-body");
        Array.from(content.childNodes).forEach((n) => {
          if (n !== body) title.appendChild(n);
        });
        content.prepend(title);
        repaired = true;
      }
      target = title;
      marker = title.querySelector(":scope > .toggle-arrow");
      if (!marker) {
        marker = markerSpan("toggle-arrow", isCollapsed(wrapper) ? "▸" : "▾");
        marker.setAttribute("contenteditable", "false");
        marker.title = "Collapse/expand";
        title.prepend(marker);
        repaired = true;
      }
    } else if (BLOCK_MARKERS[type]) {
      marker = content.querySelector(
        ':scope > .list-marker, :scope > .callout-icon, :scope > input[type="checkbox"]'
      );
      if (!marker) {
        marker = BLOCK_MARKERS[type]();
        marker.setAttribute("contenteditable", "false");
        if (type === "task") {
          const checked = wrapper.dataset.checked === "true";
          marker.checked = checked;
          marker.toggleAttribute("checked", checked);
        }
        content.prepend(marker);
        repaired = true;
      } else if (marker !== content.firstChild) {
        content.prepend(marker);
        repaired = true;
      }
    } else {
      return false;
    }
    let zwsp = marker.nextSibling;
    if (!zwsp || zwsp.nodeType !== Node.TEXT_NODE || !zwsp.data.startsWith(ZWSP)) {
      zwsp = document.createTextNode(ZWSP);
      marker.after(zwsp);
      repaired = true;
    }
    if (repaired && typeof onCaretFix === "function") {
      onCaretFix(target, zwsp);
    }
    return repaired;
  }
  function repairAllMarkers(onCaretFix) {
    let changed = false;
    editor.querySelectorAll(".block-wrapper").forEach((wrapper) => {
      if (repairBlockMarker(wrapper, onCaretFix)) changed = true;
    });
    if (changed) {
      scheduleRenumber();
      const observer = getStructureObserver();
      if (observer) observer.takeRecords();
    }
    return changed;
  }
  return {
    normalizeContentHtml,
    isAtomic,
    blockOf,
    lastBlock,
    currentBlock,
    nextBlock,
    prevBlock,
    stepToEditable,
    editableParts,
    activeEditablePart,
    isBlockEmpty,
    cleanPartHtml,
    blockContentHtml,
    visibleEditableBlocks,
    renumberOrderedLists,
    scheduleRenumber,
    repairBlockMarker,
    repairAllMarkers
  };
}

// src/caret.js
function createCaretHelpers({ editor, dom, onCaretChange }) {
  function focusEditable(el) {
    if (!el) return;
    const host = el.closest ? el.closest('[contenteditable="true"]') || el : el;
    if (typeof host.focus === "function") host.focus({ preventScroll: true });
  }
  function setCaret(range) {
    const sel = window.getSelection();
    if (!sel) return;
    sel.removeAllRanges();
    sel.addRange(range);
    if (typeof onCaretChange === "function") onCaretChange();
  }
  function placeCaretAtEnd(wrapper) {
    const parts = dom.editableParts(wrapper);
    const target = parts[parts.length - 1] || contentContainer(wrapper);
    if (!target) return;
    focusEditable(target);
    const range = document.createRange();
    const last = target.lastChild;
    if (last && last.nodeName === "BR") {
      range.setStartBefore(last);
    } else {
      range.selectNodeContents(target);
      range.collapse(false);
    }
    range.collapse(true);
    setCaret(range);
  }
  function placeCaretAtContentStart(wrapper) {
    const target = contentContainer(wrapper);
    if (!target) return;
    focusEditable(target);
    const zwsp = Array.from(target.childNodes).find(
      (n) => n.nodeType === Node.TEXT_NODE && n.data.startsWith(ZWSP)
    );
    const range = document.createRange();
    if (zwsp) {
      range.setStart(zwsp, 1);
    } else if (target.firstChild && target.firstChild.nodeType === Node.TEXT_NODE) {
      range.setStart(target.firstChild, 0);
    } else {
      range.setStart(target, 0);
    }
    range.collapse(true);
    setCaret(range);
  }
  function placeCaretInPart(part, atEnd) {
    if (!part) return;
    focusEditable(part);
    const range = document.createRange();
    if (atEnd && part.lastChild && part.lastChild.nodeName === "BR") {
      range.setStartBefore(part.lastChild);
      range.collapse(true);
    } else {
      range.selectNodeContents(part);
      range.collapse(!atEnd);
    }
    setCaret(range);
  }
  function snapshotCaret() {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return null;
    const r = sel.getRangeAt(0);
    return { sc: r.startContainer, so: r.startOffset, ec: r.endContainer, eo: r.endOffset };
  }
  function restoreCaret(snapshot, fallbackWrapper) {
    if (snapshot && editor.contains(snapshot.sc) && editor.contains(snapshot.ec)) {
      try {
        focusEditable(
          snapshot.sc.nodeType === Node.ELEMENT_NODE ? snapshot.sc : snapshot.sc.parentElement
        );
        const range = document.createRange();
        range.setStart(snapshot.sc, snapshot.so);
        range.setEnd(snapshot.ec, snapshot.eo);
        setCaret(range);
        return;
      } catch {
      }
    }
    placeCaretAtEnd(fallbackWrapper);
  }
  function sliceAroundCaret(target, side) {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount || !sel.isCollapsed) return null;
    const caret = sel.getRangeAt(0);
    if (!target.contains(caret.startContainer) && caret.startContainer !== target) {
      return null;
    }
    const range = document.createRange();
    try {
      if (side === "start") {
        range.setStart(target, 0);
        range.setEnd(caret.startContainer, caret.startOffset);
      } else {
        range.setStart(caret.startContainer, caret.startOffset);
        range.setEnd(target, target.childNodes.length);
      }
    } catch {
      return null;
    }
    const holder = document.createElement("div");
    holder.append(range.cloneContents());
    holder.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
    return holder;
  }
  function caretAtStartOf(target) {
    const holder = sliceAroundCaret(target, "start");
    return !!holder && !holder.querySelector("br, img") && holder.textContent.replace(/\u200b/g, "") === "";
  }
  function caretAtEndOf(target) {
    const holder = sliceAroundCaret(target, "end");
    return !!holder && !holder.querySelector("img") && holder.querySelectorAll("br").length <= 1 && holder.textContent.replace(/\u200b/g, "").trim() === "";
  }
  function caretAtContentStart(wrapper) {
    return caretAtStartOf(contentContainer(wrapper));
  }
  function extractTailFromTarget(target, { keepSpaces = false } = {}) {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount || !target) return "";
    const caret = sel.getRangeAt(0);
    const range = document.createRange();
    try {
      range.setStart(caret.startContainer, caret.startOffset);
      range.setEnd(target, target.childNodes.length);
    } catch {
      return "";
    }
    const holder = document.createElement("div");
    holder.append(range.extractContents());
    holder.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
    if (!target.childNodes.length) target.appendChild(document.createElement("br"));
    return dom.normalizeContentHtml(holder.innerHTML, keepSpaces);
  }
  function caretClientRect() {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return null;
    const rects = sel.getRangeAt(0).getClientRects();
    return rects.length ? rects[0] : null;
  }
  function columnRects(part) {
    const rects = [];
    const walker = document.createTreeWalker(part, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      if (isInsideMarker(n) || !n.data.replace(/\u200b/g, "").length) continue;
      const range = document.createRange();
      range.selectNodeContents(n);
      Array.from(range.getClientRects()).forEach((r) => {
        if (r.width || r.height) rects.push(r);
      });
    }
    return rects;
  }
  function fixCaretAfterMarker(target, zwsp) {
    const sel = window.getSelection();
    if (sel && sel.rangeCount && sel.isCollapsed) {
      const r = sel.getRangeAt(0);
      if (r.startContainer === target && r.startOffset <= 2) {
        const nextRange = document.createRange();
        nextRange.setStart(zwsp, 1);
        nextRange.collapse(true);
        setCaret(nextRange);
      }
    }
  }
  return {
    focusEditable,
    setCaret,
    placeCaretAtEnd,
    placeCaretAtContentStart,
    placeCaretInPart,
    snapshotCaret,
    restoreCaret,
    sliceAroundCaret,
    caretAtStartOf,
    caretAtEndOf,
    caretAtContentStart,
    extractTailFromTarget,
    caretClientRect,
    columnRects,
    fixCaretAfterMarker
  };
}

// src/history.js
var HISTORY_LIMIT = 80;
var HISTORY_COALESCE_MS = 450;
var STRUCTURAL_KEYS = /* @__PURE__ */ new Set(["Enter", "Backspace", "Delete", "Tab"]);
function textLength(text) {
  return text.replace(/\u200b/g, "").length;
}
function createHistory({
  container,
  editor,
  toolbar,
  dom,
  caret,
  enabled,
  isReadOnly,
  isDestroyed,
  isComposingNow,
  getSelectedImage,
  getSnapshotBlocks,
  applyBlocks,
  onHistoryApply,
  notifyHostChange,
  getStructureObserver,
  getSilence,
  setSilence,
  signal
}) {
  const undoStack = [];
  const redoStack = [];
  let historySig = "";
  let historyTimer = 0;
  let historyApplying = false;
  function captureHistoryCaret() {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return null;
    const node = sel.anchorNode;
    const wrapper = dom.blockOf(node);
    if (!wrapper) return null;
    const editables = editablesOf(wrapper);
    const el = node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement;
    const owner = el && el.closest('[contenteditable="true"]');
    const index = owner ? editables.indexOf(owner) : -1;
    const root = index >= 0 ? editables[index] : contentContainer(wrapper);
    let offset = 0;
    if (root && root.contains(node)) {
      const range = document.createRange();
      range.setStart(root, 0);
      range.setEnd(node, sel.anchorOffset);
      const holder = document.createElement("div");
      holder.append(range.cloneContents());
      holder.querySelectorAll(MARKER_SELECTOR).forEach((n) => n.remove());
      offset = textLength(holder.textContent);
    }
    return { blockId: wrapper.dataset.blockId || null, index, offset };
  }
  function restoreHistoryCaret(saved) {
    if (!saved || !saved.blockId) return;
    const wrapper = Array.from(editor.querySelectorAll(".block-wrapper")).find((w) => w.dataset.blockId === saved.blockId);
    if (!wrapper) return;
    const root = editablesOf(wrapper)[saved.index] || contentContainer(wrapper);
    if (!root) return;
    caret.focusEditable(root);
    const range = document.createRange();
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    let remaining = saved.offset || 0;
    let placed = false;
    for (let node = walker.nextNode(); node && !placed; node = walker.nextNode()) {
      if (isInsideMarker(node)) continue;
      const len = textLength(node.data);
      if (remaining > len) {
        remaining -= len;
        continue;
      }
      let raw = 0;
      let seen = 0;
      while (raw < node.data.length && seen < remaining) {
        if (node.data[raw] !== ZWSP) seen += 1;
        raw += 1;
      }
      while (raw < node.data.length && node.data[raw] === ZWSP) raw += 1;
      range.setStart(node, raw);
      placed = true;
    }
    if (placed) {
      range.collapse(true);
    } else {
      range.selectNodeContents(root);
      range.collapse((saved.offset || 0) === 0);
    }
    caret.setCaret(range);
  }
  function snapshotNow() {
    const blocks = getSnapshotBlocks();
    return { blocks, sig: JSON.stringify(blocks), caret: captureHistoryCaret() };
  }
  function canUndo() {
    return enabled && !isReadOnly() && (undoStack.length > 1 || historyTimer !== 0);
  }
  function canRedo() {
    return enabled && !isReadOnly() && redoStack.length > 0;
  }
  function updateButtons() {
    const undoBtn = toolbar.querySelector('button[data-action="undo"]');
    const redoBtn = toolbar.querySelector('button[data-action="redo"]');
    if (undoBtn) undoBtn.disabled = !canUndo();
    if (redoBtn) redoBtn.disabled = !canRedo();
  }
  function recordNow({ clearRedo = true } = {}) {
    if (!enabled || isDestroyed() || historyApplying) return;
    clearTimeout(historyTimer);
    historyTimer = 0;
    const snap = snapshotNow();
    if (snap.sig === historySig) {
      if (undoStack.length && snap.caret) undoStack[undoStack.length - 1].caret = snap.caret;
    } else {
      historySig = snap.sig;
      undoStack.push(snap);
      if (undoStack.length > HISTORY_LIMIT) undoStack.shift();
      if (clearRedo) redoStack.length = 0;
    }
    updateButtons();
  }
  function scheduleRecord() {
    if (!enabled || historyApplying) return;
    clearTimeout(historyTimer);
    historyTimer = setTimeout(() => {
      historyTimer = 0;
      if (!isComposingNow()) recordNow();
    }, HISTORY_COALESCE_MS);
    updateButtons();
  }
  function flushPending() {
    if (enabled && historyTimer && !historyApplying) recordNow();
  }
  function refreshCurrentCaret() {
    if (!enabled || historyApplying || !undoStack.length) return;
    const saved = captureHistoryCaret();
    if (saved) undoStack[undoStack.length - 1].caret = saved;
  }
  function applySnapshot(snap, action) {
    historyApplying = true;
    try {
      const scrollLeft = editor.scrollLeft;
      applyBlocks(JSON.parse(JSON.stringify(snap.blocks)));
      editor.scrollLeft = scrollLeft;
      historySig = JSON.stringify(getSnapshotBlocks());
      restoreHistoryCaret(snap.caret);
      if (onHistoryApply) onHistoryApply({ action, blocks: snap.blocks });
      notifyHostChange();
    } finally {
      historyApplying = false;
    }
    updateButtons();
  }
  function undo() {
    if (!enabled || isDestroyed() || isReadOnly()) return false;
    if (historyTimer) recordNow();
    if (undoStack.length <= 1) {
      updateButtons();
      return false;
    }
    redoStack.push(undoStack.pop());
    applySnapshot(undoStack[undoStack.length - 1], "undo");
    return true;
  }
  function redo() {
    if (!enabled || isDestroyed() || isReadOnly()) return false;
    if (historyTimer) recordNow();
    if (!redoStack.length) {
      updateButtons();
      return false;
    }
    const next = redoStack.pop();
    undoStack.push(next);
    applySnapshot(next, "redo");
    return true;
  }
  function withoutHistory(fn) {
    const pending = historyTimer !== 0;
    const prevSilence = getSilence();
    setSilence(true);
    try {
      return fn();
    } finally {
      const observer = getStructureObserver();
      if (observer) observer.takeRecords();
      setSilence(prevSilence);
      if (enabled && !pending && !historyApplying && !isDestroyed()) {
        historySig = JSON.stringify(getSnapshotBlocks());
      }
    }
  }
  function clear() {
    if (!enabled) return;
    clearTimeout(historyTimer);
    historyTimer = 0;
    undoStack.length = 0;
    redoStack.length = 0;
    const snap = snapshotNow();
    historySig = snap.sig;
    undoStack.push(snap);
    updateButtons();
  }
  if (enabled) {
    document.addEventListener("keydown", (e) => {
      if (isDestroyed() || e.isComposing || e.keyCode === 229 || isComposingNow()) return;
      const key = (e.key || "").toLowerCase();
      const isZ = key === "z";
      if (!(e.metaKey || e.ctrlKey) || e.altKey || !isZ && key !== "y") return;
      if (e.target && e.target.matches && e.target.matches('input:not([type="checkbox"]), textarea')) return;
      const inContainer = container.contains(e.target);
      const onBodyWithImage = !!getSelectedImage() && (e.target === document.body || e.target === document.documentElement);
      if (!inContainer && !onBodyWithImage) return;
      e.preventDefault();
      e.stopPropagation();
      if (isReadOnly()) return;
      if (isZ && !e.shiftKey) undo();
      else redo();
    }, { capture: true, signal });
    editor.addEventListener("keydown", (e) => {
      if (isDestroyed() || isReadOnly() || e.isComposing || e.keyCode === 229 || isComposingNow()) return;
      if (!STRUCTURAL_KEYS.has(e.key)) return;
      if (historyTimer) recordNow();
      else refreshCurrentCaret();
    }, { capture: true, signal });
    editor.addEventListener("click", (e) => {
      if (isReadOnly() || !e.target.closest("button")) return;
      flushPending();
      queueMicrotask(() => {
        if (!isDestroyed() && !isComposingNow()) {
          const observer = getStructureObserver();
          if (observer) observer.takeRecords();
          recordNow();
        }
      });
    }, { capture: true, signal });
  }
  function destroy() {
    clearTimeout(historyTimer);
    historyTimer = 0;
    undoStack.length = 0;
    redoStack.length = 0;
  }
  return {
    isApplying: () => historyApplying,
    hasPending: () => historyTimer !== 0,
    recordNow,
    scheduleRecord,
    flushPending,
    refreshCurrentCaret,
    canUndo,
    canRedo,
    updateButtons,
    undo,
    redo,
    withoutHistory,
    clear,
    destroy
  };
}

// src/image.js
var HANDLES = ["nw", "ne", "sw", "se"];
function createImageManager({
  editor,
  toolbar,
  sizeControls,
  widthInput,
  heightInput,
  lockRatioInput,
  options,
  isReadOnly,
  isDestroyed,
  history,
  commitStructuralChange,
  notifyHostChange,
  signal
}) {
  let selectedImage = null;
  let aspectRatio = 1;
  let resizing = null;
  function ensureHandles(card) {
    if (!card || card.querySelector(".resize-handle")) return;
    HANDLES.forEach((pos) => {
      const handle = document.createElement("span");
      handle.className = "resize-handle " + pos;
      handle.dataset.handle = pos;
      handle.setAttribute("contenteditable", "false");
      card.appendChild(handle);
    });
  }
  function imageSize(img) {
    return {
      w: parseFloat(img.style.width) || img.offsetWidth || MIN_SIZE,
      h: parseFloat(img.style.height) || img.offsetHeight || MIN_SIZE
    };
  }
  function constrainSize(width, height, keepRatio) {
    let w = width;
    let h = height;
    if (keepRatio && aspectRatio > 0) {
      w = Math.max(MIN_SIZE, w);
      h = w / aspectRatio;
      if (h < MIN_SIZE) {
        h = MIN_SIZE;
        w = h * aspectRatio;
      }
    }
    return { w: Math.max(MIN_SIZE, Math.round(w)), h: Math.max(MIN_SIZE, Math.round(h)) };
  }
  function applyImageSize(img, width, height) {
    const w = Math.max(MIN_SIZE, Math.round(width));
    const h = Math.max(MIN_SIZE, Math.round(height));
    img.style.width = w + "px";
    img.style.height = h + "px";
    const card = img.closest(".editor-image");
    if (card) {
      card.dataset.width = String(w);
      card.dataset.height = String(h);
      if (card === selectedImage) {
        widthInput.value = w;
        heightInput.value = h;
      }
    }
  }
  function rememberAspectRatio(img) {
    const { w, h } = imageSize(img);
    if (w > 0 && h > 0) aspectRatio = w / h;
  }
  function maxImageHeight() {
    const style = getComputedStyle(editor);
    const padding = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
    const frame = 2 * parseFloat(style.getPropertyValue("--mgl-image-frame-padding")) || 12;
    return Math.max(MIN_SIZE, editor.clientHeight - padding - frame);
  }
  function buildImageContent(data = {}) {
    const url = safeUrl(data.url, { allowDataImage: true }) || "";
    const card = document.createElement("div");
    card.className = "editor-image";
    if (url) card.dataset.url = url;
    const img = document.createElement("img");
    if (url) img.src = url;
    img.alt = data.alt ? String(data.alt) : "";
    const w = Number(data.width);
    const h = Number(data.height);
    if (Number.isFinite(w) && w > 0) {
      const clampedW = Math.max(MIN_SIZE, Math.round(w));
      img.style.width = clampedW + "px";
      card.dataset.width = String(clampedW);
    }
    if (Number.isFinite(h) && h > 0) {
      const clampedH = Math.max(MIN_SIZE, Math.round(h));
      img.style.height = clampedH + "px";
      card.dataset.height = String(clampedH);
    }
    card.appendChild(img);
    ensureHandles(card);
    return card;
  }
  function selectImage(card) {
    const img = card && card.querySelector("img");
    if (!img) return;
    deselectImage();
    ensureHandles(card);
    selectedImage = card;
    card.classList.add("selected");
    sizeControls.classList.add("visible");
    const { w, h } = imageSize(img);
    widthInput.value = Math.round(w);
    heightInput.value = Math.round(h);
    rememberAspectRatio(img);
  }
  function deselectImage() {
    if (selectedImage) {
      selectedImage.classList.remove("selected");
      selectedImage = null;
    }
    sizeControls.classList.remove("visible");
  }
  function insertImage(insertBlockNode, buildImageBlock, placeCaretAtContentStart) {
    const input = typeof options.onRequestImage === "function" ? options.onRequestImage() : prompt("Enter image URL:", "https://");
    if (input === null || input === void 0) return;
    const url = safeUrl(input, { allowDataImage: true });
    if (!url) {
      if (typeof options.onRequestImage !== "function") {
        alert("Only http, https and raster data:image URLs are allowed.");
      }
      return;
    }
    history.flushPending();
    const wrapper = buildImageBlock(url);
    const card = contentOf(wrapper);
    const img = card.querySelector("img");
    applyImageSize(img, 150, 150);
    placeCaretAtContentStart(insertBlockNode(wrapper));
    commitStructuralChange();
    const fit = () => {
      if (isDestroyed() || !editor.contains(img)) return;
      const naturalW = img.naturalWidth || 150;
      const naturalH = img.naturalHeight || 150;
      const maxH = maxImageHeight();
      let w = Math.min(naturalW, 200);
      let h = Math.round(w * (naturalH / naturalW));
      if (h > maxH) {
        h = maxH;
        w = Math.round(h * (naturalW / naturalH));
      }
      history.withoutHistory(() => applyImageSize(img, w, h));
      if (selectedImage === card) rememberAspectRatio(img);
      notifyHostChange();
    };
    img.addEventListener("load", fit, { once: true, signal });
    if (img.complete && img.naturalWidth) fit();
  }
  function getEventPoint(e) {
    if (e.touches && e.touches.length > 0) return e.touches[0];
    if (e.changedTouches && e.changedTouches.length > 0) return e.changedTouches[0];
    return e;
  }
  function attachResizeListeners() {
    document.addEventListener("mousemove", handleResizeMove);
    document.addEventListener("touchmove", handleResizeMove, { passive: false });
    document.addEventListener("mouseup", handleResizeEnd);
    document.addEventListener("touchend", handleResizeEnd);
    document.addEventListener("touchcancel", handleResizeEnd);
  }
  function detachResizeListeners() {
    document.removeEventListener("mousemove", handleResizeMove);
    document.removeEventListener("touchmove", handleResizeMove, { passive: false });
    document.removeEventListener("mouseup", handleResizeEnd);
    document.removeEventListener("touchend", handleResizeEnd);
    document.removeEventListener("touchcancel", handleResizeEnd);
  }
  function handleResizeStart(e) {
    if (isReadOnly()) return;
    const handle = e.target.closest(".resize-handle");
    if (!handle) return;
    e.preventDefault();
    e.stopPropagation();
    const card = handle.closest(".editor-image");
    const img = card && card.querySelector("img");
    if (!img) return;
    history.flushPending();
    selectImage(card);
    const { w, h } = imageSize(img);
    const point = getEventPoint(e);
    resizing = {
      handle: handle.dataset.handle,
      startX: point.clientX,
      startY: point.clientY,
      startW: w,
      startH: h,
      img
    };
    attachResizeListeners();
  }
  function handleResizeMove(e) {
    if (!resizing) return;
    if (e.cancelable) e.preventDefault();
    const point = getEventPoint(e);
    const dx = point.clientX - resizing.startX;
    const dy = point.clientY - resizing.startY;
    const dir = resizing.handle;
    let width = resizing.startW;
    let height = resizing.startH;
    if (dir.includes("e")) width = resizing.startW + dx;
    if (dir.includes("w")) width = resizing.startW - dx;
    if (dir.includes("s")) height = resizing.startH + dy;
    if (dir.includes("n")) height = resizing.startH - dy;
    const lock = lockRatioInput.checked;
    if (lock) {
      if (Math.abs(dx) >= Math.abs(dy)) height = width / aspectRatio;
      else width = height * aspectRatio;
    }
    const size = constrainSize(width, height, lock);
    applyImageSize(resizing.img, size.w, size.h);
  }
  function handleResizeEnd() {
    if (!resizing) return;
    if (!lockRatioInput.checked) rememberAspectRatio(resizing.img);
    resizing = null;
    detachResizeListeners();
    commitStructuralChange();
  }
  function applyFromInputs(driver) {
    if (!selectedImage || isReadOnly()) return;
    const img = selectedImage.querySelector("img");
    if (!img) return;
    history.flushPending();
    const lock = lockRatioInput.checked;
    let w = parseFloat(widthInput.value) || MIN_SIZE;
    let h = parseFloat(heightInput.value) || MIN_SIZE;
    if (lock) {
      if (driver === "width") h = w / aspectRatio;
      else w = h * aspectRatio;
    }
    const size = constrainSize(w, h, lock);
    applyImageSize(img, size.w, size.h);
    if (!lock) rememberAspectRatio(img);
    commitStructuralChange();
  }
  editor.addEventListener("mousedown", handleResizeStart, { signal });
  editor.addEventListener("touchstart", handleResizeStart, { passive: false, signal });
  document.addEventListener("mousedown", (e) => {
    if (!editor.contains(e.target) && !toolbar.contains(e.target)) deselectImage();
  }, { signal });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") deselectImage();
  }, { signal });
  widthInput.addEventListener("change", () => applyFromInputs("width"), { signal });
  heightInput.addEventListener("change", () => applyFromInputs("height"), { signal });
  function destroy() {
    if (resizing) {
      resizing = null;
      detachResizeListeners();
    }
    deselectImage();
  }
  return {
    getSelected: () => selectedImage,
    ensureHandles,
    buildImageContent,
    applyImageSize,
    selectImage,
    deselectImage,
    insertImage,
    destroy
  };
}

// src/blocks.js
function truthyFlag(value) {
  return value === true || value === "true";
}
function bookmarkPart(className, text) {
  const el = document.createElement("div");
  el.className = className;
  el.textContent = text;
  return el;
}
function createBlockManager({
  editor,
  dom,
  caret,
  image,
  pluginsByType,
  notesMode,
  trackBlockIds,
  isDestroyed,
  isReadOnly,
  applyReadOnlyState,
  emitChange,
  commitStructuralChange,
  refreshToolbarState,
  getHistory,
  getStructureObserver,
  setSilence,
  setComposing,
  clearChangeTimer
}) {
  function buildBookmarkContent(data = {}) {
    const url = safeUrl(data.url) || "";
    const title = data.title ? String(data.title) : url;
    const desc = data.desc ? String(data.desc) : "";
    const card = document.createElement("div");
    if (url) card.dataset.url = url;
    if (title) card.dataset.title = title;
    if (desc) card.dataset.desc = desc;
    card.append(
      bookmarkPart("bm-domain", domainInitial(url || "#")),
      bookmarkPart("bm-title", title || "Bookmark")
    );
    if (desc) card.append(bookmarkPart("bm-desc", desc));
    if (url) card.append(bookmarkPart("bm-url", url));
    return card;
  }
  function isKnownBuiltinType(blockType) {
    return blockType === "divider" || blockType === "image" || blockType === "bookmark" || blockType === "toggle" || Boolean(PLAIN_BLOCK_TAGS[blockType]) || Boolean(BLOCK_MARKERS[blockType]);
  }
  function resolveBlockType(blockType) {
    if (pluginsByType.has(blockType) || isKnownBuiltinType(blockType)) return blockType;
    return "paragraph";
  }
  function buildContent(blockType, html, data = {}, text = "") {
    const plugin = pluginsByType.get(blockType);
    if (plugin && plugin.build) {
      return plugin.build({
        type: blockType,
        html: html || "",
        text: text || "",
        data: data || {},
        notify: emitChange
      });
    }
    const type = resolveBlockType(blockType);
    if (type === "divider") {
      return document.createElement("hr");
    }
    if (type === "image") {
      return image.buildImageContent(data);
    }
    if (type === "bookmark") {
      return buildBookmarkContent(data);
    }
    const safeHtml = sanitizeHtmlFragment(html || "");
    const el = document.createElement(PLAIN_BLOCK_TAGS[type] || "div");
    if (PLAIN_BLOCK_TAGS[type]) {
      const inner = unwrapOuterTag(safeHtml, PLAIN_BLOCK_TAGS[type]);
      el.innerHTML = inner || "<br>";
      return el;
    }
    if (type === "toggle") {
      const title = document.createElement("div");
      title.className = "toggle-title";
      const arrow = markerSpan("toggle-arrow", "▾");
      arrow.setAttribute("contenteditable", "false");
      arrow.title = "Collapse/expand";
      title.append(arrow, document.createTextNode(ZWSP));
      title.insertAdjacentHTML("beforeend", safeHtml);
      if (notesMode) {
        el.append(title);
        return el;
      }
      const body = document.createElement("div");
      body.className = "toggle-body";
      const bodySource = data && data.bodyHtml != null ? data.bodyHtml : "";
      body.innerHTML = bodySource ? sanitizeHtmlFragment(bodySource) : "<br>";
      el.append(title, body);
      return el;
    }
    const marker = BLOCK_MARKERS[type]();
    marker.setAttribute("contenteditable", "false");
    el.append(marker, document.createTextNode(ZWSP));
    el.insertAdjacentHTML("beforeend", safeHtml);
    return el;
  }
  function dressContent(blockType, el) {
    el.classList.add("block-content");
    el.setAttribute("contenteditable", dom.isAtomic({ nodeType: 1, dataset: { blockType } }) || isReadOnly() ? "false" : "true");
    return el;
  }
  function wrapContent(blockType, contentEl) {
    const wrapper = document.createElement("div");
    wrapper.className = "block-wrapper";
    wrapper.dataset.blockType = blockType;
    Object.assign(wrapper.dataset, BLOCK_DATA[blockType] || {});
    wrapper.append(dressContent(blockType, contentEl));
    return wrapper;
  }
  function buildBlock(blockType, html, extra) {
    const info = extra || {};
    const type = resolveBlockType(blockType);
    const wrapper = wrapContent(type, buildContent(type, html, info.data, info.text));
    if (info.id) wrapper.dataset.blockId = info.id;
    else if (trackBlockIds) wrapper.dataset.blockId = newId();
    return wrapper;
  }
  function convertBlock(blockType, { caret: caretPos = "end", block = dom.currentBlock() } = {}) {
    if (!block || dom.isAtomic(block)) return null;
    getHistory().flushPending();
    const type = resolveBlockType(blockType);
    const html = dom.blockContentHtml(block);
    const oldContent = contentOf(block);
    const newContent = dressContent(type, buildContent(type, html));
    BLOCK_STATE_ATTRS.forEach((key) => {
      delete block.dataset[key];
    });
    delete block.dataset.path;
    block.dataset.blockType = type;
    Object.assign(block.dataset, BLOCK_DATA[type] || {});
    if (oldContent) oldContent.replaceWith(newContent);
    else block.prepend(newContent);
    if (caretPos === "start") caret.placeCaretAtContentStart(block);
    else caret.placeCaretAtEnd(block);
    commitStructuralChange();
    return block;
  }
  function indentBlock(wrapper) {
    if (!wrapper) return false;
    const prev = wrapper.previousElementSibling;
    if (!prev || !prev.classList.contains("block-wrapper") || dom.isAtomic(prev)) return false;
    getHistory().flushPending();
    const snapshot = caret.snapshotCaret();
    childrenOf(prev, true).appendChild(wrapper);
    if (isCollapsed(prev)) {
      prev.dataset.collapsed = "false";
      const arrow = prev.querySelector(":scope > .block-content .toggle-arrow");
      if (arrow) arrow.textContent = "▾";
    }
    caret.restoreCaret(snapshot, wrapper);
    commitStructuralChange();
    return true;
  }
  function outdentBlock(wrapper) {
    if (!wrapper || !isNested(wrapper)) return false;
    getHistory().flushPending();
    const box = wrapper.parentElement;
    const parent = box.parentElement;
    const snapshot = caret.snapshotCaret();
    const following = [];
    let next = wrapper.nextElementSibling;
    while (next) {
      following.push(next);
      next = next.nextElementSibling;
    }
    parent.after(wrapper);
    if (following.length) childrenOf(wrapper, true).append(...following);
    pruneChildren(parent);
    caret.restoreCaret(snapshot, wrapper);
    commitStructuralChange();
    return true;
  }
  function insertBlockNode(node) {
    const target = dom.currentBlock();
    const trailing = buildBlock("paragraph", "");
    if (target && target.dataset.blockType === "paragraph" && dom.isBlockEmpty(target)) {
      const box = childrenOf(target);
      target.replaceWith(node, trailing);
      if (box && box.children.length) trailing.appendChild(box);
    } else if (target) {
      target.after(node, trailing);
    } else {
      editor.append(node, trailing);
    }
    return trailing;
  }
  function appendAfter(block, next) {
    const box = childrenOf(block);
    if (box && box.children.length && !isCollapsed(block)) box.prepend(next);
    else block.after(next);
    caret.placeCaretAtContentStart(next);
    commitStructuralChange();
    return next;
  }
  function mergeIntoPrevious(block, prev) {
    const parts = dom.editableParts(prev);
    const target = parts[parts.length - 1] || contentContainer(prev);
    const source = dom.blockContentHtml(block);
    if (!target) return false;
    const holder = document.createElement("div");
    holder.innerHTML = source;
    if (target.lastChild && target.lastChild.nodeName === "BR") target.lastChild.remove();
    const seam = document.createTextNode("");
    target.append(seam, ...Array.from(holder.childNodes));
    const box = childrenOf(block);
    if (box && box.children.length) {
      childrenOf(prev, true).append(...Array.from(box.children));
    }
    const parentBox = block.parentElement;
    block.remove();
    if (parentBox && parentBox.classList.contains("block-children") && !parentBox.children.length) {
      parentBox.remove();
    }
    if (dom.isBlockEmpty(prev) && !target.querySelector("br")) {
      target.appendChild(document.createElement("br"));
    }
    caret.focusEditable(target);
    const range = document.createRange();
    range.setStart(seam, 0);
    range.collapse(true);
    caret.setCaret(range);
    commitStructuralChange();
    return true;
  }
  function removeAtomicBlock(atomic) {
    if (contentOf(atomic) === image.getSelected()) image.deselectImage();
    const parentBox = atomic.parentElement;
    const box = childrenOf(atomic);
    if (box && box.children.length) atomic.replaceWith(...Array.from(box.children));
    else atomic.remove();
    if (parentBox && parentBox.classList.contains("block-children") && !parentBox.children.length) {
      parentBox.remove();
    }
    commitStructuralChange();
  }
  function toggleCollapse(block = dom.currentBlock()) {
    if (!block) return false;
    const box = childrenOf(block);
    const hasChildren = !!box && box.children.length > 0;
    if (block.dataset.blockType !== "toggle" && !hasChildren) return false;
    getHistory().flushPending();
    const collapsed = isCollapsed(block);
    block.dataset.collapsed = collapsed ? "false" : "true";
    const arrow = block.querySelector(":scope > .block-content .toggle-arrow");
    if (arrow) arrow.textContent = collapsed ? "▾" : "▸";
    const sel = window.getSelection();
    if (!collapsed && box && sel && sel.rangeCount && box.contains(sel.getRangeAt(0).startContainer)) {
      caret.placeCaretAtEnd(block);
    }
    commitStructuralChange();
    return true;
  }
  function stripStructuralWhitespace(scope) {
    Array.from(scope.childNodes).forEach((node) => {
      if (node.nodeType === Node.TEXT_NODE && !node.data.trim()) node.remove();
      else if (node.nodeType === Node.COMMENT_NODE) node.remove();
    });
  }
  function normalizeContainer(scope) {
    stripStructuralWhitespace(scope);
    Array.from(scope.childNodes).forEach((node) => {
      if (node.nodeType === Node.ELEMENT_NODE && node.classList.contains("block-wrapper")) {
        stripStructuralWhitespace(node);
        const box = childrenOf(node);
        if (box) normalizeContainer(box);
        return;
      }
      if (node.nodeType === Node.TEXT_NODE || node.nodeType === Node.COMMENT_NODE) {
        node.remove();
        return;
      }
      const wrapper = buildBlock("paragraph", "");
      const content = contentOf(wrapper);
      content.innerHTML = "";
      node.replaceWith(wrapper);
      content.appendChild(node);
    });
  }
  function migrateToTree(root) {
    Array.from(root.querySelectorAll("[data-block-type]")).forEach((el) => {
      if (el.classList.contains("block-wrapper")) return;
      if (el.closest(".block-content")) return;
      const type = el.dataset.blockType;
      const wrapper = document.createElement("div");
      wrapper.className = "block-wrapper";
      wrapper.dataset.blockType = type;
      BLOCK_STATE_ATTRS.forEach((key) => {
        if (el.dataset[key] != null) wrapper.dataset[key] = el.dataset[key];
      });
      el.replaceWith(wrapper);
      delete el.dataset.blockType;
      wrapper.appendChild(dressContent(type, el));
    });
    normalizeContainer(root);
  }
  function hydrate(root) {
    migrateToTree(root);
    root.querySelectorAll(".block-wrapper").forEach((wrapper) => {
      if (trackBlockIds && !wrapper.dataset.blockId) wrapper.dataset.blockId = newId();
      const type = wrapper.dataset.blockType || "paragraph";
      const content = contentOf(wrapper);
      if (!content) {
        wrapper.prepend(dressContent(type, buildContent(type, "")));
        return;
      }
      dressContent(type, content);
      pruneChildren(wrapper);
    });
    root.querySelectorAll(".editor-image").forEach(image.ensureHandles);
    root.querySelectorAll(MARKER_SELECTOR).forEach((marker) => {
      marker.setAttribute("contenteditable", "false");
      const next = marker.nextSibling;
      if (!next || next.nodeType !== Node.TEXT_NODE || !next.data.startsWith(ZWSP)) {
        marker.after(document.createTextNode(ZWSP));
      }
    });
    root.querySelectorAll('[data-block-type="toggle"]').forEach((toggle) => {
      const arrow = toggle.querySelector(".toggle-arrow");
      if (arrow) arrow.textContent = toggle.dataset.collapsed === "true" ? "▸" : "▾";
    });
    root.querySelectorAll('[data-block-type="task"]').forEach((task) => {
      const box = task.querySelector('input[type="checkbox"]');
      if (!box) return;
      box.checked = task.dataset.checked === "true";
      box.toggleAttribute("checked", box.checked);
    });
  }
  function getCleanHtml() {
    dom.scheduleRenumber();
    const clone = editor.cloneNode(true);
    clone.querySelectorAll(".resize-handle").forEach((n) => n.remove());
    clone.querySelectorAll(".editor-image").forEach((n) => n.classList.remove("selected"));
    clone.querySelectorAll(".block-children").forEach((n) => {
      if (!n.children.length) n.remove();
    });
    clone.querySelectorAll("[contenteditable]").forEach((n) => n.removeAttribute("contenteditable"));
    return clone.innerHTML.replace(/\u200b/g, "").trim();
  }
  function getBlocks(scope = editor) {
    return Array.from(scope.children).filter((el) => el.classList && el.classList.contains("block-wrapper")).map((el) => {
      const type = el.dataset.blockType || "paragraph";
      const plugin = pluginsByType.get(type);
      const read = plugin && plugin.read ? plugin.read(el) || {} : {};
      const content = contentOf(el);
      let data = read.data != null ? read.data : null;
      let htmlOverride = read.html;
      if (data == null && content) {
        if (type === "image") {
          data = {
            url: content.dataset.url || "",
            width: content.dataset.width ? Number(content.dataset.width) : void 0,
            height: content.dataset.height ? Number(content.dataset.height) : void 0
          };
        } else if (type === "bookmark") {
          data = {
            url: content.dataset.url || "",
            title: content.dataset.title || "",
            desc: content.dataset.desc || ""
          };
        } else if (type === "toggle" && !notesMode) {
          const titleEl = content.querySelector(":scope > .toggle-title");
          const bodyEl = content.querySelector(":scope > .toggle-body");
          if (titleEl) htmlOverride = dom.cleanPartHtml(titleEl);
          if (bodyEl) {
            const bodyHtml = dom.cleanPartHtml(bodyEl);
            if (bodyHtml) data = { bodyHtml };
          }
        }
      }
      const node = {
        id: el.dataset.blockId || null,
        type,
        html: htmlOverride != null ? htmlOverride : dom.blockContentHtml(el),
        text: read.text != null ? read.text : plainText(content),
        data,
        children: []
      };
      if (el.dataset.checked != null) node.checked = el.dataset.checked === "true";
      if (el.dataset.collapsed != null) node.collapsed = el.dataset.collapsed === "true";
      if (el.dataset.path != null) node.number = el.dataset.path;
      if (content && content.dataset.url) node.url = content.dataset.url;
      if (content && content.dataset.title) node.title = content.dataset.title;
      if (content && content.dataset.desc) node.desc = content.dataset.desc;
      const box = childrenOf(el);
      if (box) node.children = getBlocks(box);
      return node;
    });
  }
  function getRichTextJson(scope = editor) {
    return Array.from(scope.children).filter((el) => el.classList && el.classList.contains("block-wrapper")).map((el) => {
      const type = el.dataset.blockType || "paragraph";
      const content = contentOf(el);
      const node = { type, html: "", children: [] };
      if (type === "toggle" && content && !notesMode) {
        const title = content.querySelector(":scope > .toggle-title");
        const body = content.querySelector(":scope > .toggle-body");
        node.html = dom.cleanPartHtml(title);
        node.bodyHtml = dom.cleanPartHtml(body);
      } else {
        node.html = dom.blockContentHtml(el);
      }
      if (el.dataset.checked != null) node.checked = el.dataset.checked === "true";
      if (el.dataset.collapsed != null) node.collapsed = el.dataset.collapsed === "true";
      if (el.dataset.path != null) node.number = el.dataset.path;
      if (content) {
        if (content.dataset.url) node.url = content.dataset.url;
        if (content.dataset.title) node.title = content.dataset.title;
        if (content.dataset.desc) node.desc = content.dataset.desc;
        if (content.dataset.width) node.width = Number(content.dataset.width);
        if (content.dataset.height) node.height = Number(content.dataset.height);
      }
      const box = childrenOf(el);
      if (box) node.children = getRichTextJson(box);
      return node;
    });
  }
  function getJson(scope = editor) {
    dom.scheduleRenumber();
    return trackBlockIds ? getBlocks(scope) : getRichTextJson(scope);
  }
  function blockFromData(block) {
    if (!block || typeof block !== "object") return buildBlock("paragraph", "");
    const rawType = block.type || "paragraph";
    const type = resolveBlockType(rawType);
    const data = { ...block.data || {} };
    if (block.url != null && data.url == null) data.url = block.url;
    if (block.title != null && data.title == null) data.title = block.title;
    if (block.desc != null && data.desc == null) data.desc = block.desc;
    if (block.width != null && data.width == null) data.width = block.width;
    if (block.height != null && data.height == null) data.height = block.height;
    if (block.bodyHtml != null && data.bodyHtml == null) data.bodyHtml = block.bodyHtml;
    if (type === "image") {
      const url = safeUrl(data.url || block.html, { allowDataImage: true });
      if (!url) return buildBlock("paragraph", "", { id: block.id });
      data.url = url;
    }
    const isToggleWithBody = type === "toggle" && data.bodyHtml != null;
    const hasHtml = block.html != null && (block.html !== "" || isToggleWithBody);
    const html = hasHtml ? sanitizeHtmlFragment(block.html) : escapeHtml(block.text || "").replace(/\n/g, "<br>") || (PLAIN_BLOCK_TAGS[type] ? "<br>" : "");
    const wrapper = buildBlock(type, html, { id: block.id, data, text: block.text || "" });
    if (block.checked != null) wrapper.dataset.checked = truthyFlag(block.checked) ? "true" : "false";
    if (block.collapsed != null) wrapper.dataset.collapsed = truthyFlag(block.collapsed) ? "true" : "false";
    if (Array.isArray(block.children) && block.children.length) {
      const box = childrenOf(wrapper, true);
      block.children.forEach((child) => box.append(blockFromData(child)));
    }
    return wrapper;
  }
  function setBlocks(blocks, { resetHistory = false } = {}) {
    if (isDestroyed()) return;
    const history = getHistory();
    if (!resetHistory && history.hasPending() && !history.isApplying()) history.recordNow();
    if (!resetHistory && !history.isApplying()) history.refreshCurrentCaret();
    setSilence(true);
    setComposing(false);
    image.deselectImage();
    const list = Array.isArray(blocks) && blocks.length ? blocks : [{ type: "paragraph", text: "" }];
    const frag = document.createDocumentFragment();
    list.forEach((b) => frag.append(blockFromData(b)));
    sanitize(frag);
    hydrate(frag);
    editor.replaceChildren(frag);
    if (isReadOnly()) applyReadOnlyState();
    if (!editor.querySelector(":scope > .block-wrapper")) editor.append(buildBlock("paragraph", ""));
    dom.scheduleRenumber();
    refreshToolbarState();
    const observer = getStructureObserver();
    if (observer) observer.takeRecords();
    clearChangeTimer();
    setSilence(false);
    if (resetHistory) history.clear();
    else if (!history.isApplying()) history.recordNow();
  }
  function setHtml(html, { resetHistory = false } = {}) {
    if (isDestroyed()) return;
    const history = getHistory();
    if (!resetHistory && history.hasPending() && !history.isApplying()) history.recordNow();
    if (!resetHistory && !history.isApplying()) history.refreshCurrentCaret();
    setSilence(true);
    setComposing(false);
    const template = document.createElement("template");
    template.innerHTML = String(html == null ? "" : html);
    sanitize(template.content);
    hydrate(template.content);
    image.deselectImage();
    editor.replaceChildren(template.content);
    if (isReadOnly()) applyReadOnlyState();
    if (!editor.querySelector(":scope > .block-wrapper")) editor.append(buildBlock("paragraph", ""));
    dom.scheduleRenumber();
    refreshToolbarState();
    const observer = getStructureObserver();
    if (observer) observer.takeRecords();
    clearChangeTimer();
    setSilence(false);
    if (resetHistory) history.clear();
    else if (!history.isApplying()) history.recordNow();
  }
  return {
    buildContent,
    buildBlock,
    convertBlock,
    indentBlock,
    outdentBlock,
    insertBlockNode,
    appendAfter,
    mergeIntoPrevious,
    removeAtomicBlock,
    toggleCollapse,
    hydrate,
    getCleanHtml,
    getBlocks,
    getJson,
    setBlocks,
    setJson: setBlocks,
    setHtml
  };
}

// src/keyboard.js
var PLUGIN_EDITABLE_SELECTOR = '[data-mgl-editable="true"], .mgl-cell';
var PLAIN_BR_PASTE_SELECTOR = '[data-mgl-paste="plain-br"], .mgl-cell';
function createKeyboardHandlers({
  editor,
  dom,
  caret,
  blocks,
  history,
  historyEnabled,
  notesMode,
  isReadOnly,
  isComposingNow,
  commitStructuralChange,
  refreshToolbarState,
  signal
}) {
  function insertBreak() {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return false;
    history.flushPending();
    if (!sel.isCollapsed) {
      const range = sel.getRangeAt(0);
      if (dom.blockOf(range.startContainer) !== dom.blockOf(range.endContainer)) return false;
      document.execCommand("delete");
    }
    const block = dom.currentBlock();
    if (!block || dom.isAtomic(block) || !block.dataset.blockType) return false;
    const type = block.dataset.blockType;
    if (notesMode) {
      const tail2 = caret.extractTailFromTarget(contentContainer(block));
      const next = blocks.buildBlock(NOTES_INHERIT.has(type) ? type : "paragraph", tail2);
      block.after(next);
      caret.placeCaretAtContentStart(next);
      commitStructuralChange();
      return true;
    }
    if (type === "toggle") {
      const body = block.querySelector(":scope > .block-content .toggle-body");
      const caretNode = window.getSelection().getRangeAt(0).startContainer;
      if (body && !body.contains(caretNode) && caretNode !== body) {
        block.dataset.collapsed = "false";
        const arrow = block.querySelector(":scope > .block-content .toggle-arrow");
        if (arrow) arrow.textContent = "▾";
        caret.placeCaretInPart(body, true);
      } else {
        const tail2 = caret.extractTailFromTarget(body);
        blocks.appendAfter(block, blocks.buildBlock("paragraph", tail2));
      }
      return true;
    }
    if (dom.isBlockEmpty(block) && isNested(block) && blocks.outdentBlock(block)) return true;
    if (CONTINUING.has(type) && type !== "paragraph" && dom.isBlockEmpty(block)) {
      blocks.convertBlock("paragraph", { caret: "start", block });
      return true;
    }
    const tail = caret.extractTailFromTarget(contentContainer(block));
    blocks.appendAfter(block, blocks.buildBlock(CONTINUING.has(type) ? type : "paragraph", tail));
    return true;
  }
  function handleEnter(e) {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return;
    if (!sel.isCollapsed) {
      const range = sel.getRangeAt(0);
      if (dom.blockOf(range.startContainer) !== dom.blockOf(range.endContainer)) return;
    }
    const block = dom.currentBlock();
    if (!block || dom.isAtomic(block) || !block.dataset.blockType) return;
    e.preventDefault();
    insertBreak();
  }
  function deleteAtBoundary() {
    const block = dom.currentBlock();
    if (!block || dom.isAtomic(block) || !block.dataset.blockType) return false;
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount || !sel.isCollapsed) return false;
    const part = dom.activeEditablePart(block);
    if (!notesMode && part && part.classList.contains("toggle-body")) {
      if (!caret.caretAtStartOf(part)) return false;
      const title = contentContainer(block);
      if (title) caret.placeCaretInPart(title, true);
      return true;
    }
    if (!caret.caretAtContentStart(block) && !dom.isBlockEmpty(block)) return false;
    history.flushPending();
    if (notesMode) {
      const prev = dom.prevBlock(block);
      if (!prev) return false;
      if (dom.isAtomic(prev)) blocks.removeAtomicBlock(prev);
      else blocks.mergeIntoPrevious(block, prev);
      return true;
    }
    if (block.dataset.blockType !== "paragraph") {
      blocks.convertBlock("paragraph", { caret: "start", block });
      return true;
    }
    if (!block.previousElementSibling) {
      if (isNested(block)) return Boolean(blocks.outdentBlock(block));
      return false;
    }
    const visualPrev = dom.prevBlock(block);
    if (!visualPrev) return false;
    if (dom.isAtomic(visualPrev)) blocks.removeAtomicBlock(visualPrev);
    else blocks.mergeIntoPrevious(block, visualPrev);
    return true;
  }
  function handleBackspace(e) {
    if (deleteAtBoundary()) e.preventDefault();
  }
  function handleVerticalArrow(e) {
    if (e.altKey || e.metaKey || e.ctrlKey) return;
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return;
    const block = dom.currentBlock();
    if (!block || dom.isAtomic(block)) return;
    const parts = dom.editableParts(block);
    const node = sel.focusNode || sel.getRangeAt(0).startContainer;
    const index = parts.findIndex((part) => part === node || part.contains(node));
    if (index === -1) return;
    const forward = e.key === "ArrowDown";
    if (!e.shiftKey && sel.isCollapsed) {
      if (forward && caret.caretAtEndOf(parts[index])) {
        if (index + 1 < parts.length) {
          e.preventDefault();
          caret.placeCaretInPart(parts[index + 1], false);
          return;
        }
        const next = dom.stepToEditable(block, dom.nextBlock);
        if (next) {
          e.preventDefault();
          caret.placeCaretAtContentStart(next);
        }
        return;
      }
      if (!forward && caret.caretAtStartOf(parts[index])) {
        if (index > 0) {
          e.preventDefault();
          caret.placeCaretInPart(parts[index - 1], true);
          return;
        }
        const prev = dom.stepToEditable(block, dom.prevBlock);
        if (prev) {
          e.preventDefault();
          caret.placeCaretAtEnd(prev);
          return;
        }
        if (parts[index].querySelector(DIRECT_MARKER_SELECTOR)) e.preventDefault();
        return;
      }
    }
    if (typeof sel.modify !== "function") return;
    e.preventDefault();
    sel.modify(e.shiftKey ? "extend" : "move", forward ? "forward" : "backward", "character");
    if (!forward && !e.shiftKey && isBeforeMarker(parts[index], sel.focusNode, sel.focusOffset)) {
      caret.placeCaretAtContentStart(block);
    }
    refreshToolbarState();
  }
  function handleHorizontalArrow(e) {
    if (e.altKey || e.metaKey || e.ctrlKey) return;
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return;
    const block = dom.currentBlock();
    if (!block || dom.isAtomic(block)) return;
    const forward = e.key === "ArrowRight";
    const node = sel.focusNode || sel.getRangeAt(0).startContainer;
    const part = dom.editableParts(block).find((p) => p === node || p.contains(node));
    if (!part) return;
    const jump = () => {
      const target = dom.stepToEditable(block, forward ? dom.nextBlock : dom.prevBlock);
      if (!target) return false;
      if (forward) caret.placeCaretAtContentStart(target);
      else caret.placeCaretAtEnd(target);
      return true;
    };
    const caretRect = caret.caretClientRect();
    const cols = caret.columnRects(part);
    const atBoundaryCol = dom.isBlockEmpty(block) || (forward ? caret.caretAtEndOf(part) : caret.caretAtStartOf(part)) || caretRect && cols.length && (forward ? caretRect.left >= Math.max(...cols.map((r) => r.left)) - 2 : caretRect.left <= Math.min(...cols.map((r) => r.left)) + 2);
    if (!e.shiftKey && sel.isCollapsed && atBoundaryCol) {
      if (notesMode && jump()) {
        e.preventDefault();
        return;
      }
      if (typeof sel.modify === "function") {
        e.preventDefault();
      }
      return;
    }
    if (typeof sel.modify !== "function") return;
    e.preventDefault();
    const beforeNode = sel.focusNode;
    const beforeOffset = sel.focusOffset;
    sel.modify(e.shiftKey ? "extend" : "move", forward ? "forward" : "backward", "line");
    if (!forward && !e.shiftKey && isBeforeMarker(part, sel.focusNode, sel.focusOffset)) {
      caret.placeCaretAtContentStart(block);
    }
    if (!e.shiftKey && notesMode && sel.focusNode === beforeNode && sel.focusOffset === beforeOffset) {
      jump();
    }
    refreshToolbarState();
  }
  function handleJumpKey(e) {
    if (e.shiftKey || e.altKey) return false;
    if (e.target && e.target.closest && e.target.closest("input, textarea")) return false;
    const cur = dom.currentBlock();
    if (cur && dom.isAtomic(cur)) return false;
    const mod = e.metaKey || e.ctrlKey;
    const { key } = e;
    let target = null;
    let atEnd = false;
    if (mod && (key === "Home" || key === "ArrowLeft")) {
      target = dom.visibleEditableBlocks()[0];
    } else if (mod && (key === "End" || key === "ArrowRight")) {
      target = dom.visibleEditableBlocks().at(-1);
      atEnd = true;
    } else if (!mod && key === "Home" || mod && key === "ArrowUp") {
      target = cur;
    } else if (!mod && key === "End" || mod && key === "ArrowDown") {
      target = cur;
      atEnd = true;
    } else {
      return false;
    }
    e.preventDefault();
    if (!target) return true;
    if (atEnd) caret.placeCaretAtEnd(target);
    else caret.placeCaretAtContentStart(target);
    return true;
  }
  function insertTextAtRange(range, text, { multilineBr = false } = {}) {
    range.deleteContents();
    const frag = document.createDocumentFragment();
    let lastNode = null;
    if (multilineBr) {
      const parts = text.split("\n");
      parts.forEach((part, idx) => {
        if (idx > 0) {
          lastNode = document.createElement("br");
          frag.appendChild(lastNode);
        }
        if (part) {
          lastNode = document.createTextNode(part);
          frag.appendChild(lastNode);
        }
      });
    } else {
      lastNode = document.createTextNode(text);
      frag.appendChild(lastNode);
    }
    if (!lastNode) return;
    range.insertNode(frag);
    const nextRange = document.createRange();
    if (lastNode.nodeType === Node.TEXT_NODE) {
      nextRange.setStart(lastNode, lastNode.data.length);
    } else {
      nextRange.setStartAfter(lastNode);
    }
    nextRange.collapse(true);
    caret.setCaret(nextRange);
  }
  function handlePaste(e) {
    if (isReadOnly()) {
      e.preventDefault();
      return;
    }
    const targetEl = e.target && e.target.nodeType === Node.ELEMENT_NODE ? e.target : e.target && e.target.parentElement;
    if (targetEl && targetEl.closest("input, textarea")) return;
    const cell = targetEl && targetEl.closest(PLAIN_BR_PASTE_SELECTOR);
    const inCell = !!cell && editor.contains(cell);
    const targetBlock = targetEl ? dom.blockOf(targetEl) : null;
    if (!inCell && targetBlock && dom.isAtomic(targetBlock)) return;
    e.preventDefault();
    const clipboard = e.clipboardData || window.clipboardData;
    const raw = clipboard ? clipboard.getData("text/plain") : "";
    if (!raw) return;
    const text = raw.replace(/\r\n?/g, "\n");
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount || !editor.contains(sel.anchorNode)) return;
    const range = sel.getRangeAt(0);
    if (inCell) {
      history.flushPending();
      insertTextAtRange(range, text, { multilineBr: true });
      commitStructuralChange();
      return;
    }
    const startBlock = dom.blockOf(range.startContainer);
    const endBlock = dom.blockOf(range.endContainer);
    if (!startBlock || dom.isAtomic(startBlock) || startBlock !== endBlock) return;
    const toggleBody = !notesMode && startBlock.querySelector(":scope > .block-content .toggle-body");
    if (toggleBody && (toggleBody === range.startContainer || toggleBody.contains(range.startContainer))) {
      history.flushPending();
      insertTextAtRange(range, text, { multilineBr: true });
      commitStructuralChange();
      return;
    }
    const lines = text.split("\n");
    if (lines.length === 1) {
      if (!historyEnabled) {
        document.execCommand("insertText", false, lines[0]);
        dom.repairBlockMarker(startBlock, caret.fixCaretAfterMarker);
        commitStructuralChange();
        return;
      }
      history.flushPending();
      insertTextAtRange(range, lines[0]);
      dom.repairBlockMarker(startBlock, caret.fixCaretAfterMarker);
      commitStructuralChange();
      return;
    }
    history.flushPending();
    if (!range.collapsed) {
      if (!historyEnabled) document.execCommand("delete");
      else {
        range.deleteContents();
        range.collapse(true);
      }
    }
    const target = contentContainer(startBlock);
    const tail = caret.extractTailFromTarget(target, { keepSpaces: true });
    if (!historyEnabled) {
      if (lines[0]) {
        if (target.childNodes.length === 1 && target.firstChild.nodeName === "BR") {
          target.firstChild.remove();
          caret.placeCaretInPart(target, true);
        }
        document.execCommand("insertText", false, lines[0]);
      }
    } else {
      if (target.childNodes.length === 1 && target.firstChild.nodeName === "BR") {
        target.firstChild.remove();
      }
      if (lines[0]) {
        target.appendChild(document.createTextNode(lines[0]));
      }
      if (!target.childNodes.length) {
        target.appendChild(document.createElement("br"));
      }
    }
    dom.repairBlockMarker(startBlock, caret.fixCaretAfterMarker);
    const type = startBlock.dataset.blockType || "paragraph";
    const inheritSet = notesMode ? NOTES_INHERIT : CONTINUING;
    const nextType = inheritSet.has(type) ? type : "paragraph";
    let cursorBlock = startBlock;
    let caretAnchor = null;
    const expandedChildren = !notesMode && !isCollapsed(startBlock) ? childrenOf(startBlock) : null;
    for (let i = 1; i < lines.length; i++) {
      const isLast = i === lines.length - 1;
      const next = blocks.buildBlock(nextType, escapeHtml(lines[i]));
      if (i === 1 && expandedChildren && expandedChildren.children.length) {
        expandedChildren.prepend(next);
      } else {
        cursorBlock.after(next);
      }
      cursorBlock = next;
      if (isLast) {
        const lastTarget = contentContainer(next);
        if (!lines[i] && !tail) {
          caretAnchor = { emptyBlock: next };
        } else {
          if (lastTarget.lastChild && lastTarget.lastChild.nodeName === "BR") {
            lastTarget.lastChild.remove();
          }
          const seam = document.createTextNode("");
          lastTarget.appendChild(seam);
          if (tail) {
            const holder = document.createElement("div");
            holder.innerHTML = sanitizeHtmlFragment(tail);
            lastTarget.append(...Array.from(holder.childNodes));
          }
          if (!lastTarget.childNodes.length) {
            lastTarget.appendChild(document.createElement("br"));
          }
          caretAnchor = { target: lastTarget, seam };
        }
      }
    }
    if (caretAnchor) {
      if (caretAnchor.emptyBlock) {
        caret.placeCaretAtContentStart(caretAnchor.emptyBlock);
      } else {
        caret.focusEditable(caretAnchor.target);
        const endRange = document.createRange();
        endRange.setStart(caretAnchor.seam, 0);
        endRange.collapse(true);
        caret.setCaret(endRange);
      }
    }
    commitStructuralChange();
  }
  editor.addEventListener("keydown", (e) => {
    if (isReadOnly() || e.isComposing || e.keyCode === 229 || isComposingNow()) return;
    if (e.target.closest && e.target.closest(`${PLUGIN_EDITABLE_SELECTOR}, input, textarea`)) return;
    if (notesMode && (e.metaKey || e.ctrlKey) && e.key === ".") {
      e.preventDefault();
      blocks.toggleCollapse();
      return;
    }
    if (notesMode && handleJumpKey(e)) return;
    if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
      handleHorizontalArrow(e);
      return;
    }
    if (e.key === "Tab") {
      e.preventDefault();
      const block = dom.currentBlock();
      if (!block) return;
      if (e.shiftKey) blocks.outdentBlock(block);
      else blocks.indentBlock(block);
      return;
    }
    if (e.key === "Enter") {
      if (e.shiftKey) {
        e.preventDefault();
        document.execCommand("insertLineBreak");
        return;
      }
      handleEnter(e);
      return;
    }
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      handleVerticalArrow(e);
      return;
    }
    if (e.key === "Backspace") handleBackspace(e);
  }, { signal });
  editor.addEventListener("paste", handlePaste, { signal });
  return {
    insertBreak,
    deleteAtBoundary
  };
}

// src/core.js
var PLUGIN_EDITABLE_SELECTOR2 = '[data-mgl-editable="true"], .mgl-cell, .mgl-code-block__pre';
var PLUGIN_CONTROL_SELECTOR = "input, textarea, select, [data-mgl-control]";
function createEditorCore(containerSelector, options = {}) {
  const container = typeof containerSelector === "string" ? document.querySelector(containerSelector) : containerSelector;
  if (!container) {
    console.error("Editor container not found!");
    return null;
  }
  const notesMode = options.mode === "notes";
  const historyEnabled = options.history !== false;
  const trackBlockIds = options.trackBlockIds !== false;
  const showPrintButton = Boolean(options.showPrintButton ?? options.showPrint ?? false);
  const initialHtml = options.initialHtml != null ? options.initialHtml : "<br>";
  const isExternalComposing = typeof options.isComposing === "function" ? options.isComposing : () => false;
  const onHistoryApply = typeof options.onHistoryApply === "function" ? options.onHistoryApply : null;
  const plugins = Array.isArray(options.plugins) ? options.plugins : [];
  const pluginsByType = new Map(plugins.map((plugin) => [plugin.type, plugin]));
  const atomicTypes = /* @__PURE__ */ new Set(["image", "divider", "bookmark"]);
  injectEditorStyles();
  plugins.forEach((plugin) => {
    if (plugin.atomic) atomicTypes.add(plugin.type);
    injectPluginStyle(plugin);
  });
  const historyButtonsHtml = historyEnabled ? `<div class="toolbar-group">
               <button type="button" data-action="undo" title="Undo (Ctrl/⌘+Z)" disabled>Undo</button>
               <button type="button" data-action="redo" title="Redo (Ctrl/⌘+⇧+Z)" disabled>Redo</button>
           </div>
           <div class="toolbar-sep"></div>` : "";
  const pluginGroupHtml = plugins.some((p) => p.label !== false) ? `<div class="toolbar-sep"></div>
           <div class="toolbar-group plugin-toolbar"></div>` : '<div class="toolbar-group plugin-toolbar" style="display:none"></div>';
  const printBtnHtml = showPrintButton ? `<button type="button" data-action="print-html" style="margin-left: auto; background:var(--mgl-accent); color:#fff; border:none;">Print HTML</button>` : "";
  container.innerHTML = `
        <div class="mgl-editor-scope">
            <div class="editor-container">
                <div class="toolbar">
                    ${historyButtonsHtml}
                    <div class="toolbar-group">
                        <button type="button" data-cmd="bold" title="Bold"><b>B</b></button>
                        <button type="button" data-cmd="italic" title="Italic"><i>I</i></button>
                        <button type="button" data-cmd="underline" title="Underline"><u>U</u></button>
                        <button type="button" data-action="link" title="Link">Link</button>
                    </div>
                    <div class="toolbar-sep"></div>
                    <div class="toolbar-group">
                        <button type="button" data-block="paragraph" title="Paragraph">Text</button>
                        <button type="button" data-block="heading-1" title="Heading 1">H1</button>
                        <button type="button" data-block="heading-2" title="Heading 2">H2</button>
                        <button type="button" data-block="heading-3" title="Heading 3">H3</button>
                    </div>
                    <div class="toolbar-sep"></div>
                    <div class="toolbar-group">
                        <button type="button" data-block="list-item" title="Bullet list">• List</button>
                        <button type="button" data-block="ordered-list-item" title="Numbered list">1. List</button>
                        <button type="button" data-block="task" title="Task">Task</button>
                        <button type="button" data-block="blockquote" title="Quote">Quote</button>
                    </div>
                    <div class="toolbar-sep"></div>
                    <div class="toolbar-group">
                        <button type="button" data-action="indent" title="Indent (Tab)">&raquo;</button>
                        <button type="button" data-action="outdent" title="Outdent (Shift+Tab)">&laquo;</button>
                    </div>
                    <div class="toolbar-sep"></div>
                    <div class="toolbar-group">
                        <button type="button" data-block="image" title="Image">Image</button>
                        <button type="button" data-block="divider" title="Divider">Divider</button>
                        <button type="button" data-block="bookmark" title="Bookmark">Bookmark</button>
                        <button type="button" data-block="callout" title="Callout">Callout</button>
                        <button type="button" data-block="toggle" title="Toggle">Toggle</button>
                    </div>
                    ${pluginGroupHtml}
                    <div class="image-size-controls">
                        <label>W <input type="number" class="img-width" min="40" step="1"></label>
                        <label>H <input type="number" class="img-height" min="40" step="1"></label>
                        <label title="Keep aspect ratio">
                            <input type="checkbox" class="img-lock-ratio" checked> Lock
                        </label>
                    </div>
                    ${printBtnHtml}
                </div>
                <div class="editor-content" contenteditable="false" lang="mn-Mong" spellcheck="false"><div class="block-wrapper" data-block-type="paragraph"><p class="block-content" contenteditable="true">${initialHtml}</p></div></div>
            </div>
        </div>
    `;
  const editor = container.querySelector(".editor-content");
  const toolbar = container.querySelector(".toolbar");
  const sizeControls = container.querySelector(".image-size-controls");
  const widthInput = container.querySelector(".img-width");
  const heightInput = container.querySelector(".img-height");
  const lockRatioInput = container.querySelector(".img-lock-ratio");
  const ac = new AbortController();
  const { signal } = ac;
  let readOnly = Boolean(options.readOnly);
  let silence = false;
  let composing = false;
  let destroyed = false;
  let changeTimer = 0;
  let structureObserver = null;
  const isComposingNow = () => composing || Boolean(isExternalComposing());
  function clearChangeTimer() {
    clearTimeout(changeTimer);
    changeTimer = 0;
  }
  function notifyHostChange() {
    if (silence || composing || destroyed || typeof options.onChange !== "function") return;
    clearTimeout(changeTimer);
    changeTimer = setTimeout(() => {
      if (!silence && !composing && !destroyed) options.onChange(blocks.getJson(editor));
    }, 250);
  }
  function emitChange() {
    if (silence || composing || destroyed) return;
    history.scheduleRecord();
    notifyHostChange();
  }
  function commitStructuralChange() {
    dom.scheduleRenumber();
    history.recordNow();
    notifyHostChange();
  }
  function refreshToolbarState() {
    if (destroyed) return;
    const sel = window.getSelection();
    const inEditor = !!sel && editor.contains(sel.anchorNode);
    const block = inEditor ? dom.currentBlock() : null;
    const type = block && block.nodeType === Node.ELEMENT_NODE ? block.dataset.blockType : null;
    toolbar.querySelectorAll("button[data-cmd]").forEach((btn) => {
      let on = false;
      try {
        on = inEditor && document.queryCommandState(btn.dataset.cmd);
      } catch {
        on = false;
      }
      btn.classList.toggle("active", !!on);
    });
    toolbar.querySelectorAll("button[data-block]").forEach((btn) => {
      btn.classList.toggle("active", !!type && btn.dataset.block === type);
    });
    if (history) history.updateButtons();
  }
  const dom = createDomHelpers({
    editor,
    atomicTypes,
    notesMode,
    getStructureObserver: () => structureObserver,
    isDestroyed: () => destroyed
  });
  const caret = createCaretHelpers({
    editor,
    dom,
    onCaretChange: refreshToolbarState
  });
  let blocks = null;
  let image = null;
  const history = createHistory({
    container,
    editor,
    toolbar,
    dom,
    caret,
    enabled: historyEnabled,
    isReadOnly: () => readOnly,
    isDestroyed: () => destroyed,
    isComposingNow,
    getSelectedImage: () => image ? image.getSelected() : null,
    getSnapshotBlocks: () => blocks.getBlocks(editor),
    applyBlocks: (list) => blocks.setBlocks(list),
    onHistoryApply,
    notifyHostChange,
    getStructureObserver: () => structureObserver,
    getSilence: () => silence,
    setSilence: (v) => {
      silence = v;
    },
    signal
  });
  image = createImageManager({
    editor,
    toolbar,
    sizeControls,
    widthInput,
    heightInput,
    lockRatioInput,
    options,
    isReadOnly: () => readOnly,
    isDestroyed: () => destroyed,
    history,
    commitStructuralChange,
    notifyHostChange,
    signal
  });
  function applyReadOnlyState() {
    editor.querySelectorAll(".block-wrapper > .block-content").forEach((el) => {
      const wrapper = el.parentElement;
      el.setAttribute("contenteditable", dom.isAtomic(wrapper) || readOnly ? "false" : "true");
    });
    editor.querySelectorAll(PLUGIN_EDITABLE_SELECTOR2).forEach((el) => {
      el.setAttribute("contenteditable", readOnly ? "false" : "true");
    });
    editor.querySelectorAll(PLUGIN_CONTROL_SELECTOR).forEach((el) => {
      el.disabled = readOnly;
    });
    plugins.forEach((plugin) => {
      if (typeof plugin.setReadOnly !== "function") return;
      editor.querySelectorAll(`.block-wrapper[data-block-type="${plugin.type}"]`).forEach((w) => {
        plugin.setReadOnly(w, readOnly);
      });
    });
    if (readOnly) image.deselectImage();
  }
  function setReadOnly(value) {
    if (destroyed) return;
    readOnly = Boolean(value);
    applyReadOnlyState();
    history.updateButtons();
  }
  blocks = createBlockManager({
    editor,
    dom,
    caret,
    image,
    pluginsByType,
    notesMode,
    trackBlockIds,
    isDestroyed: () => destroyed,
    isReadOnly: () => readOnly,
    applyReadOnlyState,
    emitChange,
    commitStructuralChange,
    refreshToolbarState,
    getHistory: () => history,
    getStructureObserver: () => structureObserver,
    setSilence: (v) => {
      silence = v;
    },
    setComposing: (v) => {
      composing = v;
    },
    clearChangeTimer
  });
  const keyboard = createKeyboardHandlers({
    editor,
    dom,
    caret,
    blocks,
    history,
    historyEnabled,
    notesMode,
    isReadOnly: () => readOnly,
    isComposingNow,
    commitStructuralChange,
    refreshToolbarState,
    signal
  });
  function execCmd(command, value = null) {
    caret.focusEditable(contentContainer(dom.currentBlock()));
    document.execCommand(command, false, value);
    refreshToolbarState();
  }
  function insertLink() {
    const input = typeof options.onRequestLink === "function" ? options.onRequestLink() : prompt("Enter link URL (http:// or https://):", "https://");
    if (input === null || input === void 0) return;
    const url = safeUrl(input);
    if (!url) {
      if (typeof options.onRequestLink !== "function") {
        alert("Only http, https, mailto and tel links are allowed.");
      }
      return;
    }
    execCmd("createLink", url);
  }
  const blockInserters = {
    divider() {
      history.flushPending();
      caret.placeCaretAtContentStart(blocks.insertBlockNode(blocks.buildBlock("divider", "")));
      commitStructuralChange();
    },
    bookmark() {
      let url;
      let title;
      let desc;
      if (typeof options.onRequestBookmark === "function") {
        const res = options.onRequestBookmark();
        if (!res || !res.url) return;
        url = safeUrl(res.url);
        if (!url) return;
        title = res.title || url;
        desc = res.desc || "";
      } else {
        const input = prompt("Enter bookmark URL:", "https://");
        if (input === null) return;
        url = safeUrl(input);
        if (!url) {
          alert("Only http, https, mailto and tel links are allowed.");
          return;
        }
        title = prompt("Title (optional):", url) || url;
        desc = prompt("Description (optional):", "") || "";
      }
      history.flushPending();
      const node = blocks.buildBlock("bookmark", "", { data: { url, title, desc } });
      caret.placeCaretAtContentStart(blocks.insertBlockNode(node));
      commitStructuralChange();
    },
    image() {
      image.insertImage(
        blocks.insertBlockNode,
        (url) => blocks.buildBlock("image", "", { data: { url } }),
        caret.placeCaretAtContentStart
      );
    }
  };
  CONVERTIBLE.forEach((type) => {
    blockInserters[type] = () => blocks.convertBlock(type);
  });
  plugins.forEach((plugin) => {
    blockInserters[plugin.type] = () => {
      history.flushPending();
      const data = typeof plugin.defaultData === "function" ? plugin.defaultData() : plugin.defaultData || {};
      const node = blocks.buildBlock(plugin.type, "", { data });
      caret.placeCaretAtContentStart(blocks.insertBlockNode(node));
      commitStructuralChange();
    };
    if (plugin.label === false) return;
    const btn = document.createElement("button");
    btn.type = "button";
    btn.dataset.block = plugin.type;
    btn.title = plugin.title || plugin.label || plugin.type;
    btn.textContent = plugin.label || plugin.type;
    toolbar.querySelector(".plugin-toolbar").appendChild(btn);
  });
  function printHtml() {
    const html = blocks.getCleanHtml();
    console.log("------------------- Editor content -------------------");
    console.log(html);
    alert("HTML has been printed to the console (F12)");
  }
  toolbar.addEventListener("mousedown", (e) => {
    if (e.target.closest("button")) e.preventDefault();
  }, { signal });
  toolbar.addEventListener("click", (e) => {
    const btn = e.target.closest("button");
    if (!btn) return;
    if (btn.dataset.action === "print-html") {
      printHtml();
      return;
    }
    if (readOnly) return;
    if (btn.dataset.action === "undo") {
      history.undo();
      return;
    }
    if (btn.dataset.action === "redo") {
      history.redo();
      return;
    }
    history.flushPending();
    if (btn.dataset.cmd) {
      execCmd(btn.dataset.cmd);
      commitStructuralChange();
      return;
    }
    if (btn.dataset.action === "link") {
      insertLink();
      commitStructuralChange();
      return;
    }
    if (btn.dataset.action === "indent") {
      blocks.indentBlock(dom.currentBlock());
      refreshToolbarState();
      return;
    }
    if (btn.dataset.action === "outdent") {
      blocks.outdentBlock(dom.currentBlock());
      refreshToolbarState();
      return;
    }
    if (btn.dataset.block && blockInserters[btn.dataset.block]) {
      blockInserters[btn.dataset.block]();
      refreshToolbarState();
    }
  }, { signal });
  editor.addEventListener("click", (e) => {
    const arrow = e.target.closest(".toggle-arrow");
    if (arrow) {
      const toggle = arrow.closest('[data-block-type="toggle"]');
      if (!toggle) return;
      const collapsed = toggle.dataset.collapsed === "true";
      if (readOnly) {
        history.withoutHistory(() => {
          toggle.dataset.collapsed = collapsed ? "false" : "true";
          arrow.textContent = collapsed ? "▾" : "▸";
        });
        notifyHostChange();
      } else {
        history.flushPending();
        toggle.dataset.collapsed = collapsed ? "false" : "true";
        arrow.textContent = collapsed ? "▾" : "▸";
        commitStructuralChange();
      }
      e.preventDefault();
      return;
    }
    if (e.target.matches('input[type="checkbox"]')) {
      if (readOnly) {
        e.preventDefault();
        return;
      }
      history.flushPending();
      const task = e.target.closest('[data-block-type="task"]');
      if (task) task.dataset.checked = e.target.checked ? "true" : "false";
      e.target.toggleAttribute("checked", e.target.checked);
      commitStructuralChange();
      return;
    }
    const card = e.target.closest(".editor-image");
    if (card && editor.contains(card)) {
      if (readOnly) return;
      e.preventDefault();
      image.selectImage(card);
      return;
    }
    image.deselectImage();
    if (e.target === editor || e.target.classList.contains("block-children") || e.target.classList.contains("block-wrapper")) {
      const sel = window.getSelection();
      if (sel && !sel.isCollapsed && editor.contains(sel.anchorNode)) return;
      const block = e.target === editor ? dom.lastBlock() : dom.blockOf(e.target);
      if (block && !dom.isAtomic(block)) caret.placeCaretAtEnd(block);
    }
  }, { signal });
  editor.addEventListener("compositionstart", () => {
    composing = true;
  }, { signal });
  editor.addEventListener("compositionend", () => {
    composing = false;
    if (!silence && !history.isApplying()) dom.repairAllMarkers(caret.fixCaretAfterMarker);
    emitChange();
  }, { signal });
  editor.addEventListener("input", (e) => {
    const block = dom.blockOf(e.target) || dom.currentBlock();
    if (!composing && !silence && !history.isApplying() && block && dom.repairBlockMarker(block, caret.fixCaretAfterMarker)) {
      dom.scheduleRenumber();
    }
    emitChange();
  }, { signal });
  document.addEventListener("selectionchange", refreshToolbarState, { signal });
  structureObserver = new MutationObserver((mutations) => {
    if (!composing && !silence && !history.isApplying()) {
      const touched = /* @__PURE__ */ new Set();
      mutations.forEach((m) => {
        const block = dom.blockOf(m.target);
        if (block) touched.add(block);
      });
      let repaired = false;
      touched.forEach((block) => {
        if (dom.repairBlockMarker(block, caret.fixCaretAfterMarker)) repaired = true;
      });
      if (repaired) structureObserver.takeRecords();
    }
    dom.scheduleRenumber();
    emitChange();
  });
  structureObserver.observe(editor, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ["data-block-type", "data-checked", "data-collapsed"]
  });
  blocks.hydrate(editor);
  dom.scheduleRenumber();
  refreshToolbarState();
  const pluginCleanups = [];
  plugins.forEach((plugin) => {
    if (typeof plugin.attach === "function") {
      const detach = plugin.attach(editor, { notify: emitChange });
      if (typeof detach === "function") pluginCleanups.push(detach);
    }
  });
  history.clear();
  if (readOnly) applyReadOnlyState();
  function destroy() {
    if (destroyed) return;
    destroyed = true;
    clearChangeTimer();
    history.destroy();
    image.destroy();
    if (structureObserver) {
      structureObserver.disconnect();
      structureObserver = null;
    }
    pluginCleanups.splice(0).forEach((fn) => fn());
    ac.abort();
    container.replaceChildren();
  }
  return {
    getHtml: blocks.getCleanHtml,
    setHtml: blocks.setHtml,
    getJson: () => blocks.getJson(editor),
    setJson: blocks.setJson,
    getBlocks: () => {
      dom.scheduleRenumber();
      return blocks.getBlocks(editor);
    },
    setBlocks: blocks.setBlocks,
    undo: history.undo,
    redo: history.redo,
    canUndo: history.canUndo,
    canRedo: history.canRedo,
    clearHistory: history.clear,
    withoutHistory: history.withoutHistory,
    indent: () => blocks.indentBlock(dom.currentBlock()),
    outdent: () => blocks.outdentBlock(dom.currentBlock()),
    insertBreak: keyboard.insertBreak,
    deleteAtBoundary: keyboard.deleteAtBoundary,
    toggleCollapse: () => blocks.toggleCollapse(),
    setBlockType: (type) => CONVERTIBLE.includes(type) ? !!blocks.convertBlock(type) : false,
    insertBlock: (type) => {
      if (!blockInserters[type]) return false;
      blockInserters[type]();
      refreshToolbarState();
      return true;
    },
    isNotesMode: () => notesMode,
    setReadOnly,
    isReadOnly: () => readOnly,
    focus: () => {
      const block = dom.visibleEditableBlocks()[0] || editor.querySelector(":scope > .block-wrapper");
      if (block && !dom.isAtomic(block)) caret.placeCaretAtEnd(block);
    },
    destroy
  };
}

// src/index.js
function createMongolianEditor(container, options = {}) {
  return createEditorCore(container, {
    mode: "richtext",
    history: false,
    trackBlockIds: false,
    showPrintButton: true,
    initialHtml: "Type traditional Mongolian here...",
    plugins: [],
    ...options
  });
}
export {
  createEditorCore,
  createMongolianEditor
};
