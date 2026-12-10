import { apiRequest, getStoredToken, ApiError } from "./client"
import type { WsMessage, WsUser } from "@/ws/protocol"

export interface ServerDto {
  id: string
  name: string
  slug: string
  description: string | null
  icon: string | null
  visibility: "public" | "private"
  owner_id: string
  viewer_permissions: number | null
  channels?: ChannelDto[]
}

export interface ChannelDto {
  id: string
  server_id: string
  name: string
  slug: string
  type: "text" | "announcement"
  position: number
  has_unread?: boolean
}

export interface MemberSearchDto {
  server_id: string
  user_id: string
  role: string
  user: WsUser | null
}

export interface PollOptionDto {
  id: string
  text: string
  votes_count: number
  position: number
}

export interface PollDto {
  id: string
  message_id: string
  question: string
  allow_multiple: boolean
  results_open: boolean
  options: PollOptionDto[]
  selected_option_ids: string[]
}

export interface PollDetailsDto extends Omit<PollDto, "selected_option_ids"> {
  total_votes: number
  author_id: string
  options: Array<
    PollOptionDto & {
      voters: Array<{
        id: string
        username: string
        display_name: string | null
        avatar: string | null
        status_emoji: string | null
        status_text: string | null
      }>
    }
  >
}

export interface MessagesPageDto {
  messages: Array<
    WsMessage & {
      is_bookmarked_by_me: boolean
      reactions: Record<string, string[]>
      poll: PollDto | null
    }
  >
  has_more: boolean
  has_newer: boolean
}

export interface BotInstallationDto {
  id: string
  server_id: string
  status: "enabled" | "disabled"
  granted_scopes: string[]
  allowed_channel_ids: string[]
  subscribed_events: string[]
  token_prefix: string | null
  bot: {
    id: string
    name: string
    description: string | null
    avatar_url: string | null
    webhook_url: string
    signing_secret: string
  }
}

export interface BotDeliveryEventDto {
  id: string
  event_type: string
  status: "pending" | "processing" | "delivered" | "failed" | "dead"
  retry_count: number
  execution_result: {
    http_status?: number
    duration_ms?: number
    error?: string
    response_snippet?: string
  }
  delivered_at: string | null
  inserted_at: string
}

export interface LocatedMessageDto extends WsMessage {
  channel?: { id: string; name: string; slug: string }
  server?: { id: string; name: string; slug: string }
}

export interface InvitePreviewDto {
  code: string
  usable: boolean
  server: ServerDto
}

export interface UserProfileDto {
  user: WsUser
  bio: string | null
  inserted_at: string
  mutual_servers: Array<{ id: string; name: string; slug: string; icon: string | null }>
  recent_messages: Array<{
    id: string
    plain_text: string
    inserted_at: string
    channel: { id: string; name: string; slug: string }
    server: { id: string; name: string; slug: string }
  }>
}

export interface InviteDto {
  id: string
  code: string
  uses: number
  max_uses: number | null
  expires_at: string | null
  inserted_at: string
}

export interface ServerMemberDto {
  server_id: string
  user_id: string
  role: "owner" | "admin" | "member"
  nickname: string | null
  permissions: number
  joined_at: string
  user: WsUser | null
}

export interface AdminUserDetailDto {
  user: WsUser
  bio: string | null
  servers: Array<{ id: string; name: string; slug: string }>
}

export async function uploadFile<T>(
  file: File,
  kind: "avatar" | "gallery" | "audio",
  serverId?: string
): Promise<T> {
  const form = new FormData()
  form.append("file", file)
  form.append("kind", kind)
  if (serverId) form.append("server_id", serverId)

  const headers: Record<string, string> = { Accept: "application/json" }
  const token = getStoredToken()
  if (token) headers["Authorization"] = `Bearer ${token}`

  const resp = await fetch("/api/v1/uploads", { method: "POST", headers, body: form })
  const json = await resp.json().catch(() => ({ ok: false, error: "invalid_response" }))

  if (!resp.ok || !json.ok) {
    throw new ApiError(resp.status, json.error || `http_${resp.status}`, json.details)
  }
  return json.data as T
}

export const xamtApi = {
  // Auth
  getMglLoginUrl: (redirectUri: string) =>
    apiRequest<{ url: string; state: string; expires_at: string }>("/auth/mgl/url", {
      method: "POST",
      auth: false,
      body: { redirect_uri: redirectUri },
    }),

  exchangeMglCallback: (code: string, state: string) =>
    apiRequest<{ token: string; user: WsUser }>("/auth/mgl/callback", {
      method: "POST",
      auth: false,
      body: { code, state },
    }),

  me: () => apiRequest<{ user: WsUser; bio: string | null; mgl_identity: unknown }>("/me"),
  logout: () => apiRequest<{ revoked: boolean }>("/auth/session", { method: "DELETE" }),
  logoutAll: () => apiRequest<{ revoked_count: number }>("/auth/sessions", { method: "DELETE" }),

  updateProfile: (payload: {
    display_name?: string
    bio?: string
    avatar?: string | null
    status_emoji?: string | null
    status_text?: string | null
  }) =>
    apiRequest<{ user: WsUser; bio: string | null }>("/me/profile", {
      method: "PATCH",
      body: payload,
    }),

  getInvite: (code: string) =>
    apiRequest<InvitePreviewDto>(`/invites/${encodeURIComponent(code)}`),

  getUserProfile: (username: string) =>
    apiRequest<UserProfileDto>(`/users/${encodeURIComponent(username)}`),

  // Servers & channels
  listServers: () => apiRequest<ServerDto[]>("/servers"),
  discoverServers: (q = "") =>
    apiRequest<ServerDto[]>(`/servers/discover?q=${encodeURIComponent(q)}`),
  createServer: (payload: Partial<ServerDto>) =>
    apiRequest<ServerDto>("/servers", { method: "POST", body: payload }),
  joinServer: (serverId: string) =>
    apiRequest<ServerDto>(`/servers/${serverId}/join`, { method: "POST" }),
  redeemInvite: (code: string) =>
    apiRequest<ServerDto>(`/invites/${encodeURIComponent(code)}/redeem`, { method: "POST" }),
  updateServer: (serverId: string, payload: Partial<ServerDto>) =>
    apiRequest<ServerDto>(`/servers/${serverId}`, { method: "PATCH", body: payload }),

  listChannels: (serverId: string) => apiRequest<ChannelDto[]>(`/servers/${serverId}/channels`),
  createChannel: (serverId: string, name: string) =>
    apiRequest<ChannelDto>(`/servers/${serverId}/channels`, { method: "POST", body: { name } }),

  updateChannel: (channelId: string, payload: { name: string; type?: "text" | "announcement" }) =>
    apiRequest<ChannelDto>(`/channels/${channelId}`, { method: "PATCH", body: payload }),

  deleteChannel: (channelId: string) =>
    apiRequest<{ deleted: boolean }>(`/channels/${channelId}`, { method: "DELETE" }),

  moveChannel: (channelId: string, direction: "up" | "down") =>
    apiRequest<ChannelDto[]>(`/channels/${channelId}/move`, {
      method: "POST",
      body: { direction },
    }),

  listInvites: (serverId: string) => apiRequest<InviteDto[]>(`/servers/${serverId}/invites`),

  createInvite: (serverId: string, payload: { max_uses?: number; expires_at?: string } = {}) =>
    apiRequest<InviteDto>(`/servers/${serverId}/invites`, { method: "POST", body: payload }),

  deleteInvite: (serverId: string, inviteId: string) =>
    apiRequest<{ deleted: boolean }>(`/servers/${serverId}/invites/${inviteId}`, {
      method: "DELETE",
    }),

  listMembers: (serverId: string, limit = 50, offset = 0) =>
    apiRequest<ServerMemberDto[]>(
      `/servers/${serverId}/members?limit=${limit}&offset=${offset}`
    ),

  changeMemberRole: (serverId: string, userId: string, role: "admin" | "member") =>
    apiRequest<ServerMemberDto>(`/servers/${serverId}/members/${userId}/role`, {
      method: "PATCH",
      body: { role },
    }),

  kickMember: (serverId: string, userId: string) =>
    apiRequest<{ kicked: boolean }>(`/servers/${serverId}/members/${userId}`, {
      method: "DELETE",
    }),

  listAdminUsers: (q = "", limit = 100) =>
    apiRequest<WsUser[]>(`/admin/users?q=${encodeURIComponent(q)}&limit=${limit}`),

  getAdminUser: (userId: string) =>
    apiRequest<AdminUserDetailDto>(`/admin/users/${userId}`),

  updateAdminUser: (
    userId: string,
    payload: { username?: string; display_name?: string; bio?: string; global_role?: string }
  ) =>
    apiRequest<{ user: WsUser; bio: string | null }>(`/admin/users/${userId}`, {
      method: "PATCH",
      body: payload,
    }),

  // Messages & interactions
  listMessages: (
    channelId: string,
    params: { before_id?: string; around_id?: string; limit?: number } = {}
  ) => {
    const qs = new URLSearchParams()
    if (params.before_id) qs.set("before_id", params.before_id)
    if (params.around_id) qs.set("around_id", params.around_id)
    if (params.limit) qs.set("limit", String(params.limit))
    const suffix = qs.toString() ? `?${qs.toString()}` : ""
    return apiRequest<MessagesPageDto>(`/channels/${channelId}/messages${suffix}`)
  },

  sendMessage: (
    channelId: string,
    payload: {
      content_html?: string
      content_json?: unknown
      content_type?: "rich_text" | "plain_text" | "gallery" | "audio"
      images?: Array<{ thumb: string; original: string }>
      url?: string
      duration?: number
      reply_to_id?: string | null
    }
  ) => apiRequest<WsMessage>(`/channels/${channelId}/messages`, { method: "POST", body: payload }),

  updateMessage: (messageId: string, contentHtml: string) =>
    apiRequest<WsMessage>(`/messages/${messageId}`, {
      method: "PATCH",
      body: { content_html: contentHtml },
    }),

  deleteMessage: (messageId: string, reason?: string) =>
    apiRequest<WsMessage>(`/messages/${messageId}`, { method: "DELETE", body: { reason } }),

  toggleReaction: (messageId: string, emoji: string) =>
    apiRequest<{ message_id: string; summary: Record<string, string[]> }>(
      `/messages/${messageId}/reactions`,
      { method: "POST", body: { emoji } }
    ),

  togglePin: (messageId: string) =>
    apiRequest<{ message_id: string; is_pinned: boolean }>(`/messages/${messageId}/pin`, {
      method: "POST",
    }),

  toggleBookmark: (messageId: string) =>
    apiRequest<{ message_id: string; is_bookmarked_by_me: boolean }>(
      `/messages/${messageId}/bookmark`,
      { method: "POST" }
    ),

  triggerBotAction: (messageId: string, actionKey: string) =>
    apiRequest<WsMessage>(
      `/messages/${messageId}/bot-actions/${encodeURIComponent(actionKey)}`,
      { method: "POST" }
    ),

  // Polls, search, bookmarks, pinned
  createPoll: (
    channelId: string,
    payload: {
      question: string
      options: string[]
      allow_multiple?: boolean
      results_open?: boolean
    }
  ) => apiRequest<WsMessage>(`/channels/${channelId}/polls`, { method: "POST", body: payload }),

  votePoll: (pollId: string, optionId: string) =>
    apiRequest<unknown>(`/polls/${pollId}/vote`, { method: "POST", body: { option_id: optionId } }),

  searchMembers: (serverId: string, q = "", limit = 8) =>
    apiRequest<MemberSearchDto[]>(
      `/servers/${serverId}/members?q=${encodeURIComponent(q)}&limit=${limit}`
    ),

  getPollDetails: (pollId: string) =>
    apiRequest<PollDetailsDto>(`/polls/${pollId}/details`),

  searchMessages: (q: string, serverId?: string) => {
    const qs = new URLSearchParams({ q })
    if (serverId) qs.set("server_id", serverId)
    return apiRequest<LocatedMessageDto[]>(`/search/messages?${qs.toString()}`)
  },

  listBookmarks: () => apiRequest<LocatedMessageDto[]>("/bookmarks"),
  listPinned: (channelId: string) => apiRequest<WsMessage[]>(`/channels/${channelId}/pinned`),

  // Bot manager
  listBots: (serverId: string) => apiRequest<BotInstallationDto[]>(`/servers/${serverId}/bots`),
  createBot: (
    serverId: string,
    payload: { name: string; description?: string; webhook_url: string; avatar_url?: string }
  ) =>
    apiRequest<{ installation: BotInstallationDto; raw_token: string }>(
      `/servers/${serverId}/bots`,
      { method: "POST", body: payload }
    ),
  updateBotConfig: (serverId: string, instId: string, payload: Record<string, unknown>) =>
    apiRequest<BotInstallationDto>(`/servers/${serverId}/bots/${instId}`, {
      method: "PATCH",
      body: payload,
    }),

  rotateBotToken: (serverId: string, instId: string) =>
    apiRequest<{ raw_token: string; token_prefix: string }>(
      `/servers/${serverId}/bots/${instId}/rotate-token`,
      { method: "POST" }
    ),

  uninstallBot: (serverId: string, instId: string) =>
    apiRequest<{ uninstalled: boolean }>(`/servers/${serverId}/bots/${instId}`, {
      method: "DELETE",
    }),

  listBotDeliveries: (serverId: string, instId: string, limit = 30) =>
    apiRequest<BotDeliveryEventDto[]>(
      `/servers/${serverId}/bots/${instId}/deliveries?limit=${limit}`
    ),

  retryBotDelivery: (serverId: string, eventId: string) =>
    apiRequest<unknown>(`/servers/${serverId}/bots/deliveries/${eventId}/retry`, {
      method: "POST",
    }),
}
