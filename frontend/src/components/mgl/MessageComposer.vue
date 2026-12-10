<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue"
import { createMongolianEditor } from "@/vendor/mongolian-editor.js"
import { MglIME, createCustomAdapter, measureCaretRect } from "@/vendor/mgl-web-ime/mgl-web-ime.js"
import { imeProvider } from "@/utils/ime.js"
import { attachVirtualKeyboard, suppressSystemKeyboard } from "@/utils/ime-keyboard.js"
import { deleteAtomicIsland, insertUprightText, islandJustDeleted, wrapEmojis } from "@/utils/emoji.js"
import {
  caretIndex,
  placeRange,
  serializedLength,
  serializeText,
  textBeforeCaret,
} from "@/utils/editor-selection"
import { uploadFile, xamtApi, type MemberSearchDto } from "@/api/xamt"
import { usePreferencesStore } from "@/stores/usePreferencesStore"
import { useAudioRecorder } from "@/composables/useAudioRecorder"
import MglInput from "@/components/mgl/MglInput.vue"

const props = defineProps<{
  serverId: string
  channelId: string
  replyTo?: { id: string; authorName: string; excerpt: string } | null
  editingMessage?: { id: string; html: string } | null
  disabled?: boolean
}>()

const emit = defineEmits<{
  send: [
    payload: {
      content_html?: string
      content_json?: unknown
      content_type: "rich_text" | "gallery" | "audio"
      images?: Array<{ thumb: string; original: string }>
      url?: string
      duration?: number
      reply_to_id?: string | null
    },
  ]
  saveEdit: [payload: { messageId: string; contentHtml: string }]
  cancelEdit: []
  sendPoll: [
    payload: {
      question: string
      options: string[]
      allow_multiple: boolean
      results_open: boolean
    },
  ]
  typing: [active: boolean]
  cancelReply: []
}>()

const prefs = usePreferencesStore()
const voice = useAudioRecorder(60)

const editorHostRef = ref<HTMLElement | null>(null)
const fileInputRef = ref<HTMLInputElement | null>(null)
const uploadedImages = ref<Array<{ thumb: string; original: string }>>([])
const uploading = ref(false)

const pollMode = ref(false)
const pollQuestion = ref("")
const pollOptions = ref<string[]>(["", ""])
const pollAllowMultiple = ref(false)
const pollResultsOpen = ref(true)

const MENTION_QUERY_RE = /(^|[^\w])@([a-zA-Z0-9_]{0,32})$/
const mentionOpen = ref(false)
const mentionQuery = ref("")
const mentionMembers = ref<MemberSearchDto[]>([])
const mentionSelected = ref(0)
const mentionStyle = ref<Record<string, string>>({})
let mentionTimer: number | null = null
let mentionReqSeq = 0

let editor: any = null
let adapter: any = null
let ime: any = null
let detachKeyboard: (() => void) | null = null
let typingTimer: number | null = null
let isTyping = false

function editorRoot(): HTMLElement | null {
  return editorHostRef.value?.querySelector(".editor-content") || editorHostRef.value
}

function activeEditable(): HTMLElement | null {
  const root = editorRoot()
  if (!root) return null
  const sel = window.getSelection()
  if (sel && sel.rangeCount > 0) {
    const node = sel.anchorNode
    const el = node?.nodeType === 1 ? (node as HTMLElement) : node?.parentElement
    const block = el?.closest?.(".block-content") as HTMLElement | null
    if (block && root.contains(block)) return block
  }
  return (root.querySelector(".block-content") as HTMLElement | null) || root
}

function buildAdapter() {
  return createCustomAdapter({
    getElement: () => activeEditable(),
    focus: () => activeEditable()?.focus?.(),
    blur: () => activeEditable()?.blur?.(),
    getText: () => serializeText(activeEditable()),
    getSelection: () => {
      const el = activeEditable()
      const sel = window.getSelection()
      if (!el || !sel || sel.rangeCount === 0) {
        const len = serializedLength(el)
        return { start: len, end: len }
      }
      const range = sel.getRangeAt(0)
      if (!el.contains(range.commonAncestorContainer) && el !== range.commonAncestorContainer) {
        const len = serializedLength(el)
        return { start: len, end: len }
      }
      const start = caretIndex(el, range.startContainer, range.startOffset)
      const end = range.collapsed ? start : caretIndex(el, range.endContainer, range.endOffset)
      return { start, end }
    },
    setSelection: ({ start, end }: { start: number; end?: number }) => {
      const el = activeEditable()
      if (el) placeRange(el, start, end ?? start)
    },
    insertText: (text: string) => {
      activeEditable()?.focus?.()
      if (text === "\n" || text === "\r\n") {
        if (editor?.insertBreak?.() === true) return
        document.execCommand("insertLineBreak")
        return
      }
      insertUprightText(text)
    },
    deleteBackward: () => {
      activeEditable()?.focus?.()
      if (deleteAtomicIsland("backward")) return
      if (editor?.deleteAtBoundary?.() === true) return
      document.execCommand("delete")
    },
    deleteForward: () => {
      activeEditable()?.focus?.()
      if (deleteAtomicIsland("forward")) return
      document.execCommand("forwardDelete")
    },
    replaceSelection: (text: string) => {
      activeEditable()?.focus?.()
      insertUprightText(text)
    },
    getCaretRect: () => {
      const el = activeEditable()
      const sel = window.getSelection()
      const range = sel?.rangeCount ? sel.getRangeAt(0) : null
      const inside =
        range &&
        el &&
        (el === range.commonAncestorContainer || el.contains(range.commonAncestorContainer))
      if (!inside) return measureCaretRect(null, el)
      const caret = range.collapsed ? range : range.cloneRange()
      if (!range.collapsed) caret.collapse(true)
      return measureCaretRect(caret, el)
    },
  })
}

function mountIme() {
  const host = editorHostRef.value
  if (!host || ime) return
  if (!adapter) adapter = buildAdapter()

  ime = new MglIME({
    adapter,
    target: host,
    profile: "auto",
    keyboard: "auto",
    provider: imeProvider(),
    mount: document.body,
  })

  if (ime.keyboardMode === "virtual") suppressSystemKeyboard(host)
  detachKeyboard = attachVirtualKeyboard(ime)
}

function unmountIme() {
  detachKeyboard?.()
  detachKeyboard = null
  ime?.destroy?.()
  ime = null

  editorHostRef.value?.querySelectorAll("[contenteditable]").forEach((node) => {
    node.removeAttribute("inputmode")
    node.removeAttribute("virtualkeyboardpolicy")
  })
}

function closeMention() {
  mentionOpen.value = false
  mentionQuery.value = ""
  mentionMembers.value = []
  mentionSelected.value = 0
  if (mentionTimer) window.clearTimeout(mentionTimer)
}

function scanMention() {
  const st = ime?.getState?.()
  if (st?.composing || st?.candidateVisible) {
    closeMention()
    return
  }
  const el = activeEditable()
  if (!el) return

  const match = textBeforeCaret(el).match(MENTION_QUERY_RE)
  if (!match) {
    closeMention()
    return
  }

  const q = match[2]
  mentionQuery.value = q
  mentionOpen.value = true
  updateMentionPosition()

  if (mentionTimer) window.clearTimeout(mentionTimer)
  const run = async () => {
    const req = ++mentionReqSeq
    const rows = await xamtApi.searchMembers(props.serverId, q, 8)
    if (req !== mentionReqSeq || !mentionOpen.value) return
    mentionMembers.value = rows.filter((r) => r.user)
    mentionSelected.value = 0
  }

  if (q === "") void run()
  else mentionTimer = window.setTimeout(run, 150)
}

function updateMentionPosition() {
  if (ime?.keyboardMode === "virtual") {
    mentionStyle.value = {
      left: "8px",
      right: "8px",
      bottom: "calc(var(--xamt-ime-kb, 0px) + 8px)",
    }
    return
  }
  const rect = adapter?.getCaretRect?.()
  if (!rect) return
  const left = Math.max(8, Math.min(rect.right + 8, window.innerWidth - 220))
  const top = Math.max(8, Math.min(rect.top, window.innerHeight - 180))
  mentionStyle.value = { left: `${left}px`, top: `${top}px` }
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
}

function pickMention(member: MemberSearchDto) {
  const user = member.user
  const el = activeEditable()
  if (!user || !el || !adapter) {
    closeMention()
    return
  }

  const queryLen = 1 + mentionQuery.value.length
  const sel = adapter.getSelection()
  const start = Math.max(0, (sel?.start || 0) - queryLen)
  adapter.focus()
  adapter.setSelection({ start, end: sel?.end || start })

  const label = escapeHtml((user.display_name || user.username).trim())
  const html = `<span class="xamt-mention mongol-text" contenteditable="false" data-mention-id="${escapeHtml(user.id)}" data-mention-username="${escapeHtml(user.username)}">@${label}</span>\u200b`
  document.execCommand("insertHTML", false, html)
  closeMention()
}

function handleKeydown(event: KeyboardEvent) {
  if (!mentionOpen.value) return
  if (!["ArrowDown", "ArrowUp", "Enter", "Tab", "Escape"].includes(event.key)) return

  event.preventDefault()
  event.stopPropagation()
  if (event.key === "Escape") {
    closeMention()
    return
  }
  const len = mentionMembers.value.length
  if (len === 0) return

  if (event.key === "ArrowDown") {
    mentionSelected.value = (mentionSelected.value + 1) % len
  } else if (event.key === "ArrowUp") {
    mentionSelected.value = (mentionSelected.value - 1 + len) % len
  } else {
    pickMention(mentionMembers.value[mentionSelected.value])
  }
}

function handleInput() {
  scanMention()
  if (!isTyping) {
    isTyping = true
    emit("typing", true)
  }
  if (typingTimer) window.clearTimeout(typingTimer)
  typingTimer = window.setTimeout(() => {
    isTyping = false
    emit("typing", false)
  }, 2000)
}

function handleBeforeInput(event: InputEvent) {
  if (event.inputType === "deleteContentBackward") {
    if (islandJustDeleted() || deleteAtomicIsland("backward")) event.preventDefault()
  } else if (event.inputType === "deleteContentForward") {
    if (islandJustDeleted() || deleteAtomicIsland("forward")) event.preventDefault()
  }
}

async function handleImageFiles(files: File[]) {
  const imageFiles = files
    .filter((f) => f.type.startsWith("image/"))
    .slice(0, 10 - uploadedImages.value.length)
  if (imageFiles.length === 0) return

  uploading.value = true
  try {
    for (const file of imageFiles) {
      const uploaded = await uploadFile<{ thumb: string; original: string }>(
        file,
        "gallery",
        props.serverId
      )
      uploadedImages.value.push(uploaded)
    }
  } finally {
    uploading.value = false
  }
}

function handlePaste(event: ClipboardEvent) {
  const files = Array.from(event.clipboardData?.files || []).filter((f) =>
    f.type.startsWith("image/")
  )
  if (files.length === 0) return
  event.preventDefault()
  event.stopImmediatePropagation()
  void handleImageFiles(files)
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ""
  void handleImageFiles(files)
}

function clearEditor() {
  editor?.setHtml(
    '<div class="block-wrapper" data-block-type="paragraph"><p class="block-content" contenteditable="true"><br></p></div>'
  )
  ime?.core?.cancelComposition?.()
  uploadedImages.value = []
  closeMention()
  if (isTyping) {
    isTyping = false
    emit("typing", false)
  }
}

function submit() {
  if (props.disabled || uploading.value || !editor) return
  const html = editor.getHtml() as string
  const json = editor.getJson()
  const plain = (editorRoot()?.innerText || "").replace(/[\s\u200B-\u200D\uFEFF]/g, "")

  if (props.editingMessage) {
    if (!plain) return
    emit("saveEdit", { messageId: props.editingMessage.id, contentHtml: html })
    clearEditor()
    return
  }

  if (!plain && uploadedImages.value.length === 0) return

  if (uploadedImages.value.length > 0) {
    emit("send", {
      content_html: html,
      content_json: { type: "gallery", blocks: json },
      content_type: "gallery",
      images: [...uploadedImages.value],
      reply_to_id: props.replyTo?.id ?? null,
    })
  } else {
    emit("send", {
      content_html: html,
      content_json: { type: "rich_text", blocks: json },
      content_type: "rich_text",
      reply_to_id: props.replyTo?.id ?? null,
    })
  }

  clearEditor()
}

async function handleSendVoice() {
  const uploaded = await voice.upload(props.serverId)
  if (!uploaded) return
  emit("send", {
    content_type: "audio",
    url: uploaded.url,
    duration: uploaded.duration,
    reply_to_id: props.replyTo?.id ?? null,
  })
}

function submitPoll() {
  const question = pollQuestion.value.trim()
  const options = pollOptions.value.map((o) => o.trim()).filter(Boolean)
  if (!question || options.length < 2) return
  emit("sendPoll", {
    question,
    options,
    allow_multiple: pollAllowMultiple.value,
    results_open: pollResultsOpen.value,
  })
  pollMode.value = false
  pollQuestion.value = ""
  pollOptions.value = ["", ""]
}

function formatCountdown(sec: number): string {
  const m = Math.floor(sec / 60)
  const s = sec % 60
  return `${m}:${String(s).padStart(2, "0")}`
}

watch(
  () => props.editingMessage,
  (editing) => {
    if (!editor) return
    if (editing) {
      pollMode.value = false
      editor.setHtml(editing.html)
      wrapEmojis(editorRoot())
      editor.focus()
    } else {
      clearEditor()
    }
  }
)

watch(
  () => prefs.imeMode,
  (mode) => {
    if (mode === "builtin") mountIme()
    else unmountIme()
  }
)

onMounted(() => {
  const host = editorHostRef.value
  if (!host) return

  editor = createMongolianEditor(host)
  editor.setHtml(
    '<div class="block-wrapper" data-block-type="paragraph"><p class="block-content" contenteditable="true"></p></div>'
  )
  adapter = buildAdapter()

  host.addEventListener("input", handleInput)
  host.addEventListener("keydown", handleKeydown, true)
  host.addEventListener("beforeinput", handleBeforeInput as EventListener, true)
  host.addEventListener("paste", handlePaste, true)

  if (prefs.imeMode === "builtin") mountIme()
})

onBeforeUnmount(() => {
  if (typingTimer) window.clearTimeout(typingTimer)
  closeMention()
  unmountIme()
  const host = editorHostRef.value
  host?.removeEventListener("input", handleInput)
  host?.removeEventListener("keydown", handleKeydown, true)
  host?.removeEventListener("beforeinput", handleBeforeInput as EventListener, true)
  host?.removeEventListener("paste", handlePaste, true)
  editor?.destroy?.()
})
</script>

<template>
  <div
    :class="['xamt-composer-wrap', pollMode && 'xamt-composer-wrap--poll']"
    :data-has-uploads="String(uploadedImages.length > 0)"
    :data-editing-id="editingMessage?.id"
    :data-reply-to-id="replyTo?.id"
  >
    <div v-if="replyTo && !editingMessage" class="xamt-reply-bar">
      <span class="xamt-quote__mark">↳</span>
      <span class="xamt-quote__author mongol-text">{{ replyTo.authorName }}</span>
      <span class="xamt-quote__text mongol-text">{{ replyTo.excerpt }}</span>
      <button type="button" class="xamt-icon-btn" @click="emit('cancelReply')">✕</button>
    </div>

    <section v-if="uploadedImages.length > 0" class="xamt-upload-preview">
      <div
        v-for="(img, idx) in uploadedImages"
        :key="img.original"
        class="xamt-upload-preview__item"
      >
        <img :src="img.thumb" alt="" class="xamt-upload-preview__img" />
        <button
          type="button"
          class="xamt-upload-preview__cancel"
          @click="uploadedImages.splice(idx, 1)"
        >
          ✕
        </button>
      </div>
    </section>

    <input
      ref="fileInputRef"
      type="file"
      accept="image/*"
      multiple
      class="hidden"
      @change="onFileChange"
    />

    <form
      v-if="pollMode"
      class="xamt-form xamt-form--vertical xamt-poll-composer"
      @submit.prevent="submitPoll"
    >
      <div class="xamt-poll-composer__head">
        <span class="xamt-poll-composer__title mongol-text">Create a poll</span>
      </div>

      <label class="xamt-field">
        <span class="xamt-field__label mongol-text">Question</span>
        <MglInput
          v-model="pollQuestion"
          placeholder="Ask a question…"
          input-class="xamt-input mongol-input"
        />
      </label>

      <div class="xamt-poll-composer__options">
        <p class="xamt-poll-composer__label mongol-text">Options</p>
        <div v-for="(_, i) in pollOptions" :key="i" class="xamt-poll-composer__option-row">
          <MglInput
            v-model="pollOptions[i]"
            :placeholder="`Option ${i + 1}`"
            input-class="xamt-input mongol-input"
          />
          <button
            v-if="i >= 2"
            type="button"
            class="xamt-icon-btn"
            @click="pollOptions.splice(i, 1)"
          >
            ✕
          </button>
        </div>
        <button
          v-if="pollOptions.length < 10"
          type="button"
          class="xamt-btn xamt-btn--soft xamt-poll-composer__add mongol-text"
          @click="pollOptions.push('')"
        >
          + Add option
        </button>
      </div>

      <label class="xamt-field">
        <span class="xamt-field__label mongol-text">
          <input v-model="pollAllowMultiple" type="checkbox" class="xamt-checkbox" />
          Allow multiple
        </span>
      </label>

      <label class="xamt-field">
        <span class="xamt-field__label mongol-text">
          <input v-model="pollResultsOpen" type="checkbox" class="xamt-checkbox" />
          Open results
        </span>
      </label>

      <div class="xamt-poll-composer__actions">
        <button type="button" class="xamt-btn xamt-btn--soft mongol-text" @click="pollMode = false">
          Cancel
        </button>
        <button type="submit" class="xamt-btn xamt-btn--primary mongol-text">Send poll</button>
      </div>
    </form>

    <div v-else class="xamt-composer__field">
      <div id="message-composer">
        <div ref="editorHostRef" class="xamt-composer__editor mn-surface" />
      </div>

      <div class="xamt-composer__toolbar">
        <button
          type="button"
          class="xamt-btn xamt-btn--soft"
          :title="prefs.imeMode === 'builtin' ? 'Built-in Mongolian IME' : 'System IME'"
          @click="prefs.toggleImeMode()"
        >
          {{ prefs.imeMode === "builtin" ? "ᠮ" : "OS" }}
        </button>

        <button
          type="button"
          class="xamt-btn xamt-btn--soft"
          :disabled="Boolean(editingMessage)"
          title="Create poll"
          @click="pollMode = true"
        >
          📊
        </button>

        <button
          type="button"
          class="xamt-btn xamt-btn--soft"
          :disabled="uploading || Boolean(editingMessage)"
          title="Upload image"
          @click="fileInputRef?.click()"
        >
          🖼
        </button>

        <div id="voice-chrome" :class="{ 'is-voice-active': voice.state.value !== 'idle' }">
          <button
            type="button"
            :class="[
              'xamt-btn xamt-btn--soft xamt-record-btn',
              voice.state.value === 'recording' && 'is-recording',
              voice.state.value === 'review' && 'is-reviewing',
            ]"
            :disabled="Boolean(editingMessage) || voice.state.value === 'uploading'"
            title="Voice message"
            @click="voice.state.value === 'recording' ? voice.stop() : voice.start()"
          >
            {{ voice.state.value === "recording" ? "■" : "🎤" }}
          </button>

          <div
            class="xamt-voice__panel"
            :data-state="voice.state.value === 'uploading' ? 'review' : voice.state.value"
          >
            <div class="xamt-voice__countdown">
              <span class="xamt-voice__dot" />
              <span class="xamt-voice__time">{{ formatCountdown(voice.remainingSeconds.value) }}</span>
            </div>

            <div class="xamt-voice__review">
              <audio
                v-if="voice.previewUrl.value"
                :src="voice.previewUrl.value"
                class="xamt-voice__preview"
                controls
              />
              <p v-if="voice.errorMessage.value" class="text-xs text-[var(--xamt-error)]">
                {{ voice.errorMessage.value }}
              </p>
              <div class="xamt-voice__actions">
                <button
                  type="button"
                  class="xamt-btn xamt-btn--soft"
                  :disabled="voice.state.value === 'uploading'"
                  @click="voice.discard()"
                >
                  Discard
                </button>
                <button
                  type="button"
                  class="xamt-btn xamt-btn--primary"
                  :disabled="voice.state.value === 'uploading'"
                  @click="handleSendVoice"
                >
                  {{ voice.state.value === "uploading" ? "Sending…" : "Send" }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <button
          v-if="editingMessage"
          type="button"
          class="xamt-btn xamt-btn--soft"
          title="Cancel edit"
          @click="emit('cancelEdit')"
        >
          ✕
        </button>

        <button
          type="button"
          class="xamt-btn xamt-btn--primary"
          :disabled="disabled || uploading"
          :title="editingMessage ? 'Save' : 'Send'"
          @click="submit"
        >
          {{ editingMessage ? "✓" : "➤" }}
        </button>
      </div>
    </div>

    <Teleport to="body">
      <div
        v-if="mentionOpen && mentionMembers.length > 0"
        id="mention-picker"
        class="xamt-mention-picker mongol-text"
        role="listbox"
        :style="mentionStyle"
      >
        <button
          v-for="(m, idx) in mentionMembers"
          :key="m.user_id"
          type="button"
          role="option"
          :aria-selected="idx === mentionSelected"
          :class="['xamt-mention-picker__row', idx === mentionSelected && 'is-selected']"
          @pointerdown.prevent="pickMention(m)"
        >
          <span class="xamt-mention-picker__name mongol-text">
            {{ m.user?.display_name || m.user?.username }}
          </span>
          <span class="xamt-mention-picker__handle mongol-text">@{{ m.user?.username }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>
