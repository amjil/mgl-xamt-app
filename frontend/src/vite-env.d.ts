/// <reference types="vite/client" />

declare module "*.vue" {
  import type { DefineComponent } from "vue"
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

declare module "@/vendor/mgl-web-ime/mgl-web-ime.js" {
  export class MglIME {
    constructor(options: Record<string, unknown>)
    keyboardMode?: string
    core?: { cancelComposition?: () => void; setProvider?: (provider: unknown) => void }
    destroy?: () => void
    getState?: () => { composition?: boolean; candidates?: unknown[] }
  }

  export function createCustomAdapter(options: Record<string, unknown>): unknown
  export function measureCaretRect(range: Range | null, el: HTMLElement | null): DOMRect | null
  export class CandidateProvider {
    getCandidates(input: string, context?: Record<string, unknown>): Promise<string[]>
    getNextWords?(word: string): Promise<string[]>
  }
  export class LocalCandidateProvider extends CandidateProvider {}
  export class RemoteCandidateProvider extends CandidateProvider {
    constructor(options: Record<string, unknown>)
  }
}

declare module "@/vendor/mongolian-editor.js" {
  export function createMongolianEditor(
    container: HTMLElement,
    options?: Record<string, unknown>
  ): {
    getHtml: () => string
    getJson: () => unknown
    setHtml: (html: string) => void
    insertBreak?: () => boolean
    deleteAtBoundary?: () => boolean
    destroy?: () => void
  }
  export function createEditorCore(
    container: HTMLElement,
    options?: Record<string, unknown>
  ): unknown
}

declare module "@/vendor/mgl-common-ui/index.js" {
  export function initVisualViewport(): void
  export function install(options: Record<string, unknown>): void
  export function bindSurface(el: Element): void
  export function bindDrag(el: Element): void
}

declare module "@/utils/ime.js" {
  export function imeProvider(): unknown
  export function imeBaseUrl(): string | null
  export function adoptImeElements(root?: ParentNode): void
}

declare module "@/utils/ime-keyboard.js" {
  export function attachVirtualKeyboard(
    ime: unknown,
    options?: { eager?: boolean }
  ): () => void
  export function suppressSystemKeyboard(root: HTMLElement): void
  export function preferVirtualIme(): boolean
  export function dismissVirtualIme(ime: unknown): void
}

declare module "@/utils/ime-emoji.js" {
  export function attachFieldEmojiTrigger(
    ime: unknown,
    input: HTMLElement,
    options?: { label?: string }
  ): () => void
  export function syncDesktopImeClass(ime: unknown): void
}

declare module "@/utils/emoji.js" {
  export function emojiRichText(text: string): string
  export function insertUprightText(text: string): void
  export function deleteAtomicIsland(direction?: "backward" | "forward"): boolean
  export function islandJustDeleted(withinMs?: number): boolean
  export function wrapEmojis(root: Node | null): void
}

declare module "@/utils/viewport.js" {
  export function trackImeKeyboard(): void
  export function initVisualViewport(): void
}

declare module "@/utils/clipboard.js" {
  export function copyText(text: string): Promise<void>
}
