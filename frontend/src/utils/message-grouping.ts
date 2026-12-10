import type { ChatMessage } from "@/stores/useChatStore"

const GROUPING_THRESHOLD_MS = 300_000

export type TimelineItem =
  | { kind: "date"; id: string; date: string }
  | { kind: "message"; id: string; message: ChatMessage; showHeader: boolean }

export function formatLocalDate(iso: string): string {
  const d = new Date(iso)
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, "0")
  const day = String(d.getDate()).padStart(2, "0")
  return `${y}-${m}-${day}`
}

export function formatLocalTime(iso: string): string {
  const d = new Date(iso)
  const h = String(d.getHours()).padStart(2, "0")
  const m = String(d.getMinutes()).padStart(2, "0")
  return `${h}:${m}`
}

export function buildTimeline(messages: ChatMessage[]): TimelineItem[] {
  const items: TimelineItem[] = []
  let prevDate = ""
  let prevUserId: string | null = null
  let prevTimeMs = 0

  for (const msg of messages) {
    const date = formatLocalDate(msg.inserted_at)
    const timeMs = new Date(msg.inserted_at).getTime()
    const dateChanged = date !== prevDate

    if (dateChanged) {
      items.push({ kind: "date", id: `date-${date}-${msg.id}`, date })
      prevDate = date
    }

    const showHeader =
      dateChanged ||
      prevUserId === null ||
      prevUserId !== msg.user_id ||
      timeMs - prevTimeMs > GROUPING_THRESHOLD_MS

    items.push({ kind: "message", id: msg.id, message: msg, showHeader })
    prevUserId = msg.user_id
    prevTimeMs = timeMs
  }

  return items
}
