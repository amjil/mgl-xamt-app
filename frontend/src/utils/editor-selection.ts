export function serializedLength(node: Node | null): number {
  if (!node) return 0
  if (node.nodeType === Node.TEXT_NODE) return (node as Text).data.length
  if (node.nodeName === "BR") return 1
  let length = 0
  for (const child of node.childNodes) length += serializedLength(child)
  return length
}

export function serializeText(root: Node | null): string {
  if (!root) return ""
  if (root.nodeType === Node.TEXT_NODE) return (root as Text).data
  if (root.nodeName === "BR") return "\n"
  let text = ""
  for (const child of root.childNodes) text += serializeText(child)
  return text
}

export function caretIndex(root: Node, container: Node, offset: number): number {
  const range = document.createRange()
  try {
    range.setStart(root, 0)
    range.setEnd(container, offset)
  } catch {
    return serializedLength(root)
  }
  return serializedLength(range.cloneContents())
}

function beforeNode(node: Node): { node: Node; offset: number } {
  const parent = node.parentNode!
  return { node: parent, offset: Array.prototype.indexOf.call(parent.childNodes, node) }
}

function endPoint(root: Node): { node: Node; offset: number } {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  let last: Text | null = null
  while (walker.nextNode()) last = walker.currentNode as Text
  if (last) return { node: last, offset: last.data.length }
  return { node: root, offset: root.childNodes.length }
}

function pointFromIndex(root: Node, index: number): { node: Node; offset: number } {
  let left = Math.max(0, index)

  function visit(node: Node): { node: Node; offset: number } | null {
    if (node.nodeType === Node.TEXT_NODE) {
      const textNode = node as Text
      if (left <= textNode.data.length) return { node: textNode, offset: left }
      left -= textNode.data.length
      return null
    }
    if (node.nodeName === "BR") {
      if (left <= 0) return beforeNode(node)
      left -= 1
      return null
    }
    if (node.nodeType === Node.ELEMENT_NODE) {
      for (const child of node.childNodes) {
        const hit = visit(child)
        if (hit) return hit
      }
    }
    return null
  }

  return visit(root) || endPoint(root)
}

export function placeRange(el: HTMLElement, start: number, end: number): void {
  const from = pointFromIndex(el, start)
  const to = pointFromIndex(el, end)
  const range = document.createRange()
  range.setStart(from.node, from.offset)
  range.setEnd(to.node, to.offset)
  const sel = window.getSelection()
  if (!sel) return
  sel.removeAllRanges()
  sel.addRange(range)
}

export function textBeforeCaret(el: HTMLElement): string {
  const sel = window.getSelection()
  if (!sel || sel.rangeCount === 0) return el.innerText || ""
  const range = sel.getRangeAt(0)
  if (!el.contains(range.commonAncestorContainer)) return el.innerText || ""
  const pre = range.cloneRange()
  pre.selectNodeContents(el)
  pre.setEnd(range.startContainer, range.startOffset)
  return pre.toString()
}
