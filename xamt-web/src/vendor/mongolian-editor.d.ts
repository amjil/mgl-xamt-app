export function createMongolianEditor(
  container: HTMLElement,
  options?: Record<string, unknown>
): {
  getHtml: () => string
  setHtml: (html: string) => void
  focus?: () => void
  destroy?: () => void
  insertBreak?: () => boolean
  deleteAtBoundary?: () => boolean
}
