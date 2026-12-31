/// <reference types="vite-plugin-pwa/client" />
/// <reference types="vite/client" />

declare module "mgl-common-ui" {
  export interface MnSelectApi {
    destroy(): void
    sync(): void
    open(): void
    close(): void
  }
  export function initVisualViewport(): void
  export function install(options?: Record<string, unknown>): void
  export function wrapEmoji(text: string): string
  export function enhanceSelect(
    select: HTMLSelectElement,
    options?: { portal?: boolean }
  ): MnSelectApi
}

declare module "mgl-web-ime" {
  export class MglIME {
    constructor(opts: Record<string, unknown> & { shouldHandle?: (ev: Event) => boolean })
    profile: "desktop" | "mobile"
    keyboardEl?: HTMLElement & { visible?: boolean }
    candidatesEl?: HTMLElement & { visible?: boolean }
    enable(): void
    disable(): void
    setKeyboardMode(mode: string): void
    setMode(mode: "mongol" | "latin"): void
    showKeyboard(): void
    hideKeyboard(): void
    syncMobileChrome(): void
    toggleEmojiPicker(anchor?: Element): void
    getState(): {
      enabled: boolean
      mode: "mongol" | "latin"
      composing: boolean
      composition: string
      keyboardVisible: boolean
      candidateVisible: boolean
    }
    on(event: string, handler: (payload: unknown) => void): () => void
    destroy(): void
    core: {
      commitCurrent?(opts?: { addSpaceAfter?: boolean }): Promise<void> | void
      dismissComposition?(): void
      cancelComposition?: () => void
      enable(): void
      disable(): void
      getState(): unknown
    }
  }

  export function createCustomAdapter(methods: Record<string, unknown>): unknown
  export function measureCaretRect(
    range: Range | null,
    fallbackEl?: Element | null
  ): DOMRect | null
}

interface ImportMetaEnv {
  readonly VITE_XAMT_API_URL: string
  readonly VITE_MESSAGING_URL: string
  readonly VITE_STORAGE_URL: string
  readonly VITE_IME_BASE_URL: string
  readonly VITE_NOTIFICATION_BASE_URL: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
