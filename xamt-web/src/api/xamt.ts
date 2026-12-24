export interface UserProfile {
  user_id: string
  username: string
  display_name: string
  avatar_url: string
  status: string
  is_admin?: boolean
}

export interface SessionInfo {
  user: UserProfile
  access_token: string
  expires_at: string
}

export interface XamtServer {
  server_id: string
  name: string
  description: string
  icon_image_id?: string
  owner_id: string
  my_role: "owner" | "admin" | "member"
  created_at: string
}

export interface XamtChannel {
  channel_id: string
  server_id: string
  messaging_conversation_id: string
  name: string
  topic: string
  position: number
  created_at: string
}

export interface ChannelIntegration {
  integration_id: string
  channel_id: string
  event_subject: string
  enabled: boolean
  created_at: string
}

export interface AvailableEventSubject {
  subject: string
  label: string
  stream: string
  admin_only?: boolean
}

export interface ChannelIndexItem {
  server_id: string
  channel_id: string
  name: string
  messaging_conversation_id: string
}

export interface ChannelNotifyPayload {
  type: "message.new" | "message.reply" | "message.mention"
  recipient_user_ids?: string[]
  exclude_user_ids?: string[]
  message_id: string
  actor_name: string
  excerpt: string
}

export interface ServerInvite {
  code: string
  server_id: string
  max_uses: number
  uses: number
  expires_at?: string
}

export interface ServerMember {
  user_id: string
  username: string
  display_name: string
  nickname?: string
  avatar_url: string
  role: "owner" | "admin" | "member"
  joined_at: string
}

export interface ReplyRef {
  message_id: string
  sender_id: string
  author_name: string
  excerpt: string
}

export type ReactionsMap = Record<string, string[]>

const DEFAULT_HOST = typeof window !== "undefined" ? window.location.hostname : "127.0.0.1"
const API_BASE = (import.meta.env.VITE_XAMT_API_URL || `http://${DEFAULT_HOST}:4002`).replace(/\/+$/, "")

export function getLoginRedirectUrl(next = "/"): string {
  return `${API_BASE}/auth/login?next=${encodeURIComponent(next)}`
}

export async function fetchSession(): Promise<SessionInfo | null> {
  const res = await fetch(`${API_BASE}/api/v1/auth/session`, {
    method: "GET",
    credentials: "include",
  })
  if (res.status === 401) return null
  if (!res.ok) throw new Error(`Session check failed: HTTP ${res.status}`)
  return (await res.json()) as SessionInfo
}

export async function logoutSession(): Promise<void> {
  await fetch(`${API_BASE}/api/v1/auth/logout`, {
    method: "POST",
    credentials: "include",
  })
}

export class XamtApiClient {
  constructor(private readonly getToken: () => Promise<string>) {}

  private async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const token = await this.getToken()
    const res = await fetch(`${API_BASE}${path}`, {
      method,
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
    if (!res.ok) {
      const text = await res.text().catch(() => "")
      throw new Error(`HTTP ${res.status}: ${text || res.statusText}`)
    }
    if (res.status === 204 || res.status === 202) return undefined as T
    return (await res.json()) as T
  }

  async listServers(): Promise<XamtServer[]> {
    const res = await this.request<{ items: XamtServer[] }>("GET", "/api/v1/servers")
    return res.items ?? []
  }

  createServer(name: string, description = ""): Promise<XamtServer> {
    return this.request<XamtServer>("POST", "/api/v1/servers", { name, description })
  }

  updateServer(serverId: string, name: string, description = ""): Promise<XamtServer> {
    return this.request<XamtServer>("PATCH", `/api/v1/servers/${serverId}`, { name, description })
  }

  archiveServer(serverId: string): Promise<void> {
    return this.request<void>("DELETE", `/api/v1/servers/${serverId}`)
  }

  updateMemberRole(serverId: string, userId: string, role: "admin" | "member"): Promise<void> {
    return this.request<void>("PATCH", `/api/v1/servers/${serverId}/members/${userId}`, { role })
  }

  updateMyNickname(serverId: string, nickname: string): Promise<{ nickname: string }> {
    return this.request<{ nickname: string }>("PATCH", `/api/v1/servers/${serverId}/members/me`, {
      nickname,
    })
  }

  removeMember(serverId: string, userId: string): Promise<void> {
    return this.request<void>("DELETE", `/api/v1/servers/${serverId}/members/${userId}`)
  }

  createInvite(serverId: string, maxUses = 0, ttlSeconds = 86400): Promise<ServerInvite> {
    return this.request<ServerInvite>("POST", `/api/v1/servers/${serverId}/invites`, {
      max_uses: maxUses,
      ttl_seconds: ttlSeconds,
    })
  }

  joinByInvite(code: string): Promise<{ server_id: string }> {
    return this.request<{ server_id: string }>("POST", `/api/v1/invites/${encodeURIComponent(code)}/join`)
  }

  async listMyChannels(): Promise<ChannelIndexItem[]> {
    const res = await this.request<{ items: ChannelIndexItem[] }>(
      "GET",
      "/api/v1/me/channels"
    )
    return res.items ?? []
  }

  async listChannels(serverId: string): Promise<XamtChannel[]> {
    const res = await this.request<{ items: XamtChannel[] }>("GET", `/api/v1/servers/${serverId}/channels`)
    return res.items ?? []
  }

  async notifyChannel(
    channelId: string,
    payload: ChannelNotifyPayload
  ): Promise<void> {
    await this.request<void>(
      "POST",
      `/api/v1/channels/${encodeURIComponent(channelId)}/notify`,
      payload
    )
  }

  async listMembers(serverId: string): Promise<ServerMember[]> {
    const res = await this.request<{ items: ServerMember[] }>(
      "GET",
      `/api/v1/servers/${serverId}/members`
    )
    return res.items ?? []
  }

  createChannel(serverId: string, name: string, topic = ""): Promise<XamtChannel> {
    return this.request<XamtChannel>("POST", `/api/v1/servers/${serverId}/channels`, { name, topic })
  }

  updateChannel(channelId: string, name: string, topic = ""): Promise<XamtChannel> {
    return this.request<XamtChannel>("PATCH", `/api/v1/channels/${channelId}`, { name, topic })
  }

  archiveChannel(channelId: string): Promise<void> {
    return this.request<void>("DELETE", `/api/v1/channels/${channelId}`)
  }

  async listIntegrations(channelId: string): Promise<ChannelIntegration[]> {
    const res = await this.request<{ items: ChannelIntegration[] }>(
      "GET",
      `/api/v1/channels/${channelId}/integrations`
    )
    return res.items ?? []
  }

  async listEventSubjects(): Promise<AvailableEventSubject[]> {
    const res = await this.request<{ items: AvailableEventSubject[] }>(
      "GET",
      "/api/v1/events/subjects"
    )
    return res.items ?? []
  }

  bindEventSubject(channelId: string, eventSubject: string): Promise<ChannelIntegration> {
    return this.request<ChannelIntegration>("POST", `/api/v1/channels/${channelId}/integrations`, {
      event_subject: eventSubject,
    })
  }

  unbindEventSubject(channelId: string, integrationId: string): Promise<void> {
    return this.request<void>("DELETE", `/api/v1/channels/${channelId}/integrations/${integrationId}`)
  }

  async batchUsers(userIds: string[]): Promise<UserProfile[]> {
    if (userIds.length === 0) return []
    const res = await this.request<{ items: UserProfile[] }>("POST", "/api/v1/users/batch", {
      user_ids: userIds,
    })
    return res.items ?? []
  }

  async batchReactions(channelId: string, messageIds: string[]): Promise<Record<string, ReactionsMap>> {
    if (messageIds.length === 0) return {}
    const res = await this.request<{ items: Record<string, ReactionsMap> }>(
      "POST",
      `/api/v1/channels/${channelId}/reactions/batch`,
      { message_ids: messageIds }
    )
    return res.items ?? {}
  }

  async toggleReaction(channelId: string, messageId: string, emoji: string): Promise<ReactionsMap> {
    const res = await this.request<{ reactions: ReactionsMap }>(
      "POST",
      `/api/v1/channels/${channelId}/messages/${messageId}/reactions/toggle`,
      { emoji }
    )
    return res.reactions ?? {}
  }

  getVapidKey(): Promise<{ enabled: boolean; public_key: string }> {
    return this.request<{ enabled: boolean; public_key: string }>("GET", "/api/v1/push/vapid-key")
  }

  savePushSubscription(payload: {
    endpoint: string
    expiration_time?: number | null
    p256dh: string
    auth: string
  }): Promise<{ id: string; status: string; subscribed: boolean }> {
    return this.request<{ id: string; status: string; subscribed: boolean }>(
      "POST",
      "/api/v1/push/subscriptions",
      payload
    )
  }

  deletePushSubscription(endpoint: string): Promise<{ subscribed: boolean }> {
    return this.request<{ subscribed: boolean }>("DELETE", "/api/v1/push/subscriptions", {
      endpoint,
    })
  }
}
