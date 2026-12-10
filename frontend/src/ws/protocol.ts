export type Topic = `server:${string}` | `channel:${string}`

export type ClientFrame =
  | { op: "auth"; token: string }
  | { op: "ping" }
  | { op: "subscribe"; topic: Topic }
  | { op: "unsubscribe"; topic: Topic }
  | { op: "typing"; channel_id: string; active: boolean }
  | { op: "read_ack"; channel_id: string; message_id: string; inserted_at: string }

export interface WsUser {
  id: string
  username: string
  display_name: string
  avatar: string | null
  status_emoji: string | null
  status_text: string | null
  global_role: "user" | "creator" | "admin"
  is_bot: boolean
}

export interface WsBotAction {
  action_key: string
  label: string
  style: "primary" | "danger" | "soft"
  payload: Record<string, unknown>
}

export interface WsMessage {
  id: string
  channel_id: string
  user_id: string
  author: WsUser | null
  content_type: "plain_text" | "rich_text" | "audio" | "gallery" | "poll"
  content_html: string
  plain_text: string
  content: Record<string, unknown> & {
    actions?: WsBotAction[]
    action_resolution?: {
      action_key: string
      label: string
      actor_username: string
      resolved_at: string
    }
    metadata?: Record<string, unknown>
  }
  link_preview: Record<string, unknown> | null
  reply_to_id: string | null
  reply_to: {
    id: string
    user_id: string
    author: WsUser | null
    excerpt: string
    deleted_at: string | null
  } | null
  mentioned_user_ids: string[]
  is_pinned: boolean
  deleted_at: string | null
  inserted_at: string
  updated_at: string
}

export interface WsPresenceUser {
  id: string
  username: string | null
  display_name: string
  avatar: string | null
  status_emoji: string | null
  status_text: string | null
  global_role: string
}

export interface WsTypingEntry {
  user_id: string
  display_name: string
}

export interface WsEventMap {
  "message.created": WsMessage
  "message.updated": WsMessage
  "message.deleted": WsMessage
  "reaction.changed": { message_id: string; summary: Record<string, string[]> }
  "poll.updated": {
    channel_id: string
    message_id: string
    user_id: string
    poll: {
      id: string
      options: Array<{ id: string; text: string; votes_count: number; position: number }>
      selected_option_ids: string[]
    }
  }
  "message.pinned": { message_id: string; is_pinned: boolean }
  "presence.state": { online: WsPresenceUser[]; typing: WsTypingEntry[] }
  "presence.diff": { joins: WsPresenceUser[]; leaves: WsPresenceUser[] }
  "typing.diff": { joins: WsTypingEntry[]; leaves: WsTypingEntry[] }
  "status.changed": { user_id: string; emoji: string | null; text: string | null }
  "member.joined": Record<string, unknown>
  "member.updated": Record<string, unknown>
  "member.removed": { server_id: string; user_id: string }
  "channels.changed": { server_id?: string }
}

export type WsEventType = keyof WsEventMap

export type ServerFrame =
  | { op: "auth_ok"; user_id: string }
  | { op: "pong" }
  | { op: "subscribed"; topic: string }
  | { op: "unsubscribed"; topic: string }
  | { op: "error"; code: string; message: string }
  | {
      [K in WsEventType]: {
        op: "event"
        topic: string
        type: K
        data: WsEventMap[K]
      }
    }[WsEventType]
