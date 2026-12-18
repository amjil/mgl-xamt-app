import { onBeforeUnmount, onMounted, ref, type Ref } from "vue"
import { MglIME } from "mgl-web-ime"

const STORAGE_KEY = "xamt_use_builtin_ime"

interface MglImeInstance {
  profile: "desktop" | "mobile"
  keyboardEl?: HTMLElement & { visible?: boolean }
  candidatesEl?: HTMLElement & { visible?: boolean }
  core: { dismissComposition: () => void }
  enable: () => void
  disable: () => void
  setMode: (mode: "mongol" | "latin") => void
  setKeyboardMode: (mode: "auto" | "system" | "virtual") => void
  showKeyboard: () => void
  hideKeyboard: () => void
  syncMobileChrome: () => void
  toggleEmojiPicker: (anchor?: Element) => void
  getState: () => {
    enabled: boolean
    mode: "mongol" | "latin"
    composing: boolean
    composition: string
    keyboardVisible: boolean
    candidateVisible: boolean
  }
  on: (event: string, fn: (detail: any) => void) => () => void
  destroy: () => void
}

export function useMglIme(
  targetRef: Ref<HTMLTextAreaElement | null>,
  opts: { baseUrl: string; onSend: () => void }
) {
  const useBuiltinIme = ref(localStorage.getItem(STORAGE_KEY) !== "false")
  const mode = ref<"mongol" | "latin">("mongol")
  const isMobileProfile = ref(false)
  const keyboardVisible = ref(false)

  let ime: MglImeInstance | null = null
  let overlayObserver: ResizeObserver | null = null
  let rafId = 0

  function syncKeyboardOffset(): void {
    const root = document.documentElement
    if (!ime || ime.profile !== "mobile" || !useBuiltinIme.value || !keyboardVisible.value) {
      root.style.setProperty("--xamt-kb-h", "0px")
      root.classList.remove("xamt-kb-open")
      return
    }

    const kbH = ime.keyboardEl?.visible ? ime.keyboardEl.offsetHeight || 280 : 0
    const candH = ime.candidatesEl?.visible ? ime.candidatesEl.offsetHeight : 0
    // Leave 14px breathing room (8px MglIME gap + 6px visual margin) when the candidate bar is visible.
    const total = kbH > 0 ? kbH + (candH > 0 ? candH + 14 : 0) : 0

    root.style.setProperty("--xamt-kb-h", `${total}px`)
    root.classList.toggle("xamt-kb-open", total > 0)
  }

  function scheduleSyncOffset(): void {
    if (rafId) cancelAnimationFrame(rafId)
    rafId = requestAnimationFrame(() => {
      rafId = 0
      ime?.syncMobileChrome()
      syncKeyboardOffset()
    })
  }

  function showKeyboard(): void {
    if (!ime || ime.profile !== "mobile" || !useBuiltinIme.value) return
    ime.showKeyboard()
    keyboardVisible.value = true
    scheduleSyncOffset()
  }

  function hideKeyboard(): void {
    if (!ime) return
    ime.core.dismissComposition()
    if (ime.profile === "mobile") {
      ime.hideKeyboard()
      keyboardVisible.value = false
      syncKeyboardOffset()
    }
    targetRef.value?.blur()
  }

  function toggleKeyboard(): void {
    if (keyboardVisible.value) {
      hideKeyboard()
    } else {
      targetRef.value?.focus()
      showKeyboard()
    }
  }

  function applyPreference(): void {
    if (!ime) return
    if (useBuiltinIme.value) {
      ime.enable()
      ime.setKeyboardMode("auto")
      // Keep the virtual keyboard collapsed until the user explicitly focuses the composer.
      if (ime.profile === "mobile") {
        ime.hideKeyboard()
        keyboardVisible.value = false
      }
    } else {
      ime.disable()
      ime.setKeyboardMode("system")
      keyboardVisible.value = false
    }
    syncKeyboardOffset()
  }

  function toggleBuiltinIme(): void {
    useBuiltinIme.value = !useBuiltinIme.value
    localStorage.setItem(STORAGE_KEY, String(useBuiltinIme.value))
    applyPreference()
  }

  function onGlobalKeydown(e: KeyboardEvent): void {
    if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === "m") {
      e.preventDefault()
      toggleBuiltinIme()
    }
  }

  function onComposerKeydown(e: KeyboardEvent): void {
    if (e.key !== "Enter" || e.shiftKey || e.isComposing) return
    const state = ime?.getState()
    // Let MglIME commit active phonetic composition before sending.
    if (useBuiltinIme.value && state?.composing && state.composition.length > 0) {
      return
    }
    e.preventDefault()
    e.stopImmediatePropagation()
    ime?.core.dismissComposition()
    opts.onSend()
  }

  function onComposerFocus(): void {
    if (isMobileProfile.value && useBuiltinIme.value) {
      showKeyboard()
    }
  }

  const onKbShow = () => {
    keyboardVisible.value = true
    scheduleSyncOffset()
  }

  const onKbHide = () => {
    keyboardVisible.value = false
    syncKeyboardOffset()
  }

  onMounted(() => {
    const el = targetRef.value
    if (!el) return

    // Bind Enter-to-send before MglIME registers its window capture listener.
    el.addEventListener("keydown", onComposerKeydown, true)
    el.addEventListener("focus", onComposerFocus)
    window.addEventListener("keydown", onGlobalKeydown, true)

    ime = new MglIME({
      target: el,
      profile: "auto",
      keyboard: useBuiltinIme.value ? "auto" : "system",
      baseUrl: opts.baseUrl,
      mount: document.body,
    }) as unknown as MglImeInstance

    isMobileProfile.value = ime.profile === "mobile"

    ime.on("mgl-ime-mode-change", ({ mode: next }: { mode: "mongol" | "latin" }) => {
      mode.value = next
    })
    ime.on("state", () => {
      if (isMobileProfile.value && keyboardVisible.value) {
        scheduleSyncOffset()
      }
    })

    ime.keyboardEl?.addEventListener("mgl-ime-keyboard-show", onKbShow)
    ime.keyboardEl?.addEventListener("mgl-ime-keyboard-hide", onKbHide)

    if (typeof ResizeObserver !== "undefined") {
      overlayObserver = new ResizeObserver(() => {
        if (isMobileProfile.value && keyboardVisible.value) {
          syncKeyboardOffset()
        }
      })
      if (ime.keyboardEl) overlayObserver.observe(ime.keyboardEl)
      if (ime.candidatesEl) overlayObserver.observe(ime.candidatesEl)
    }

    // Start in reading mode on mobile instead of popping up the keyboard on page load.
    applyPreference()
  })

  onBeforeUnmount(() => {
    if (rafId) cancelAnimationFrame(rafId)
    targetRef.value?.removeEventListener("keydown", onComposerKeydown, true)
    targetRef.value?.removeEventListener("focus", onComposerFocus)
    window.removeEventListener("keydown", onGlobalKeydown, true)
    ime?.keyboardEl?.removeEventListener("mgl-ime-keyboard-show", onKbShow)
    ime?.keyboardEl?.removeEventListener("mgl-ime-keyboard-hide", onKbHide)
    overlayObserver?.disconnect()
    overlayObserver = null
    ime?.destroy()
    ime = null

    const root = document.documentElement
    root.style.setProperty("--xamt-kb-h", "0px")
    root.classList.remove("xamt-kb-open")
  })

  return {
    useBuiltinIme,
    mode,
    isMobileProfile,
    keyboardVisible,
    toggleBuiltinIme,
    toggleMode: () => ime?.setMode(mode.value === "mongol" ? "latin" : "mongol"),
    toggleEmojiPicker: (anchor?: Element) => ime?.toggleEmojiPicker(anchor),
    showKeyboard,
    hideKeyboard,
    toggleKeyboard,
  }
}
