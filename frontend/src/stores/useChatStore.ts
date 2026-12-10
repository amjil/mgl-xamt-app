import { defineStore } from "pinia"
import { ref } from "vue"
import { xamtApi, type ChannelDto, type PollDto, type ServerDto } from "@/api/xamt"
import { ApiError, getStoredToken } from "@/api/client"
import {
  OfflineStore,
  flushPendingMessages,
  registerBackgroundSync,
  type QueuedMessageRecord,
} from "@/utils/offline-store"
import { useAuthStore } from "@/stores/useAuthStore"
import { useRealtimeStore } from "@/stores/useRealtimeStore"
import type { WsMessage } from "@/ws/protocol"

export type ChatMessage = WsMessage & {
  is_bookmarked_by_me?: boolean
  reactions?: Record<string, string[]>
  poll?: PollDto | null
}

export const useChatStore = defineStore("chat", () => {
  const servers = ref<ServerDto[]>([])
  const activeServer = ref<ServerDto | null>(null)
  const channels = ref<ChannelDto[]>([])
  const activeChannel = ref<ChannelDto | null>(null)
  const messages = ref<ChatMessage[]>([])
  const pinnedMessages = ref<WsMessage[]>([])
  const hasMore = ref(false)
  const hasNewer = ref(false)
  const loadingOlder = ref(false)
  const pendingMessages = ref<QueuedMessageRecord[]>([])
  const lastRejectedDraft = ref<string | null>(null)

  let leaveServerSub: (() => void) | null = null
  let leaveChannelSub: (() => void) | null = null
  let flushing = false

  async function refreshPending(channelId: string) {
    const auth = useAuthStore()
    pendingMessages.value = await OfflineStore.listByChannel(channelId, auth.user?.id)
  }

  async function flushOfflineQueue() {
    if (flushing || navigator.onLine === false) return
    const token = getStoredToken()
    if (!token) return

    flushing = true
    try {
      const res = await flushPendingMessages(token)
      if (res.rejected.length > 0) {
        lastRejectedDraft.value = res.rejected
          .map((m) => m.payload.content_html)
          .filter(Boolean)
          .join("")
      }
      if (activeChannel.value) {
        await refreshPending(activeChannel.value.id)
      }
      if (res.stalled && !res.unauthorized) {
        await registerBackgroundSync()
      }
    } finally {
      flushing = false
    }
  }

  async function loadServers() {
    servers.value = await xamtApi.listServers()
  }

  async function selectServerBySlug(serverSlug: string, channelSlug?: string, aroundId?: string) {
    if (servers.value.length === 0) await loadServers()
    const srv = servers.value.find((s) => s.slug === serverSlug) || null
    activeServer.value = srv
    if (!srv) return

    leaveServerSub?.()
    const realtime = useRealtimeStore()
    leaveServerSub = realtime.joinServer(srv.id, {
      onChannelsChanged: async () => {
        if (activeServer.value?.id === srv.id) {
          channels.value = await xamtApi.listChannels(srv.id)
        }
      },
      onMemberRemoved: ({ user_id }) => {
        const auth = useAuthStore()
        if (auth.user?.id === user_id) {
          cleanup()
          window.location.assign("/")
        }
      },
    })

    channels.value = await xamtApi.listChannels(srv.id)
    const target =
      (channelSlug ? channels.value.find((c) => c.slug === channelSlug) : null) ||
      channels.value[0] ||
      null

    if (target) {
      await selectChannel(target, aroundId)
    }
  }

  async function selectChannel(channel: ChannelDto, aroundId?: string) {
    leaveChannelSub?.()
    leaveChannelSub = null

    activeChannel.value = channel
    const page = await xamtApi.listMessages(channel.id, {
      limit: 50,
      around_id: aroundId,
    })
    messages.value = page.messages as ChatMessage[]
    hasMore.value = page.has_more
    hasNewer.value = page.has_newer
    await refreshPending(channel.id)

    const auth = useAuthStore()
    const realtime = useRealtimeStore()

    leaveChannelSub = realtime.joinChannel(channel.id, {
      onMessageCreated: (msg) => {
        if (hasNewer.value) return
        if (!messages.value.some((m) => m.id === msg.id)) {
          messages.value.push({
            ...msg,
            reactions: {},
            is_bookmarked_by_me: false,
            poll: null,
          })
        }
      },
      onMessageUpdated: (msg) => {
        const idx = messages.value.findIndex((m) => m.id === msg.id)
        if (idx !== -1) {
          messages.value[idx] = { ...messages.value[idx], ...msg }
        }
      },
      onMessageDeleted: (msg) => {
        const idx = messages.value.findIndex((m) => m.id === msg.id)
        if (idx !== -1) {
          messages.value[idx] = { ...messages.value[idx], ...msg }
        }
        pinnedMessages.value = pinnedMessages.value.filter((p) => p.id !== msg.id)
      },
      onReactionChanged: ({ message_id, summary }) => {
        const idx = messages.value.findIndex((m) => m.id === message_id)
        if (idx !== -1) {
          messages.value[idx] = { ...messages.value[idx], reactions: summary }
        }
      },
      onPollUpdated: ({ message_id, user_id, poll }) => {
        const idx = messages.value.findIndex((m) => m.id === message_id)
        if (idx === -1) return
        const prevPoll = messages.value[idx].poll
        if (!prevPoll) return
        const isMine = auth.user?.id === user_id
        messages.value[idx] = {
          ...messages.value[idx],
          poll: {
            ...prevPoll,
            options: poll.options,
            selected_option_ids: isMine
              ? poll.selected_option_ids
              : prevPoll.selected_option_ids,
          },
        }
      },
      onMessagePinned: ({ message_id, is_pinned }) => {
        const idx = messages.value.findIndex((m) => m.id === message_id)
        if (idx !== -1) {
          messages.value[idx] = { ...messages.value[idx], is_pinned }
        }
      },
      onStatusChanged: ({ user_id, emoji, text }) => {
        messages.value.forEach((msg) => {
          if (msg.author && msg.author.id === user_id) {
            msg.author.status_emoji = emoji
            msg.author.status_text = text
          }
        })
      },
    })
  }

  async function loadOlderMessages() {
    if (!activeChannel.value || !hasMore.value || loadingOlder.value || messages.value.length === 0) {
      return
    }
    loadingOlder.value = true
    try {
      const oldestId = messages.value[0].id
      const page = await xamtApi.listMessages(activeChannel.value.id, {
        before_id: oldestId,
        limit: 50,
      })
      messages.value = [...(page.messages as ChatMessage[]), ...messages.value]
      hasMore.value = page.has_more
    } finally {
      loadingOlder.value = false
    }
  }

  async function jumpToLatest() {
    if (!activeChannel.value) return
    await selectChannel(activeChannel.value)
  }

  async function sendMessage(payload: Parameters<typeof xamtApi.sendMessage>[1]) {
    if (!activeChannel.value) return
    const channelId = activeChannel.value.id
    const auth = useAuthStore()

    const isTextOnly =
      !payload.content_type ||
      payload.content_type === "rich_text" ||
      payload.content_type === "plain_text"

    if (navigator.onLine === false) {
      if (!isTextOnly) throw new Error("Can't send media uploads while offline")
      if (!auth.user) throw new Error("Not authenticated")

      const record = await OfflineStore.save({
        user_id: auth.user.id,
        channel_id: channelId,
        payload: {
          content_html: payload.content_html || "",
          content_json: payload.content_json,
          content_type: payload.content_type === "plain_text" ? "plain_text" : "rich_text",
          reply_to_id: payload.reply_to_id ?? null,
        },
      })
      pendingMessages.value.push(record)
      await registerBackgroundSync()
      return
    }

    try {
      await xamtApi.sendMessage(channelId, payload)
    } catch (err) {
      // Only queue on transport/network failures, not server validation errors (ApiError)
      if (!(err instanceof ApiError) && isTextOnly && auth.user) {
        const record = await OfflineStore.save({
          user_id: auth.user.id,
          channel_id: channelId,
          payload: {
            content_html: payload.content_html || "",
            content_json: payload.content_json,
            content_type: payload.content_type === "plain_text" ? "plain_text" : "rich_text",
            reply_to_id: payload.reply_to_id ?? null,
          },
        })
        pendingMessages.value.push(record)
        await registerBackgroundSync()
        return
      }
      throw err
    }
  }

  async function updateMessage(messageId: string, contentHtml: string) {
    const updated = await xamtApi.updateMessage(messageId, contentHtml)
    const idx = messages.value.findIndex((m) => m.id === updated.id)
    if (idx !== -1) messages.value[idx] = { ...messages.value[idx], ...updated }
  }

  async function deleteMessage(messageId: string, reason?: string) {
    const deleted = await xamtApi.deleteMessage(messageId, reason)
    const idx = messages.value.findIndex((m) => m.id === deleted.id)
    if (idx !== -1) messages.value[idx] = { ...messages.value[idx], ...deleted }
  }

  async function toggleReaction(messageId: string, emoji: string) {
    const res = await xamtApi.toggleReaction(messageId, emoji)
    const idx = messages.value.findIndex((m) => m.id === messageId)
    if (idx !== -1) messages.value[idx] = { ...messages.value[idx], reactions: res.summary }
  }

  async function togglePin(messageId: string) {
    const res = await xamtApi.togglePin(messageId)
    const idx = messages.value.findIndex((m) => m.id === messageId)
    if (idx !== -1) messages.value[idx] = { ...messages.value[idx], is_pinned: res.is_pinned }
    if (activeChannel.value) {
      pinnedMessages.value = await xamtApi.listPinned(activeChannel.value.id)
    }
  }

  async function loadPinned() {
    if (!activeChannel.value) return
    pinnedMessages.value = await xamtApi.listPinned(activeChannel.value.id)
  }

  async function toggleBookmark(messageId: string) {
    const res = await xamtApi.toggleBookmark(messageId)
    const idx = messages.value.findIndex((m) => m.id === messageId)
    if (idx !== -1) {
      messages.value[idx] = { ...messages.value[idx], is_bookmarked_by_me: res.is_bookmarked_by_me }
    }
  }

  async function createPoll(payload: {
    question: string
    options: string[]
    allow_multiple?: boolean
    results_open?: boolean
  }) {
    if (!activeChannel.value) return
    await xamtApi.createPoll(activeChannel.value.id, payload)
  }

  async function votePoll(pollId: string, optionId: string) {
    await xamtApi.votePoll(pollId, optionId)
  }

  async function triggerBotAction(messageId: string, actionKey: string) {
    const updated = await xamtApi.triggerBotAction(messageId, actionKey)
    const idx = messages.value.findIndex((m) => m.id === updated.id)
    if (idx !== -1) messages.value[idx] = { ...messages.value[idx], ...updated }
  }

  function markChannelReadLocally(channelId: string) {
    const idx = channels.value.findIndex((c) => c.id === channelId)
    if (idx !== -1 && channels.value[idx].has_unread) {
      channels.value[idx] = { ...channels.value[idx], has_unread: false }
    }
  }

  function cleanup() {
    leaveChannelSub?.()
    leaveServerSub?.()
    leaveChannelSub = null
    leaveServerSub = null
  }

  return {
    servers,
    activeServer,
    channels,
    activeChannel,
    messages,
    pinnedMessages,
    hasMore,
    hasNewer,
    loadingOlder,
    pendingMessages,
    lastRejectedDraft,
    refreshPending,
    flushOfflineQueue,
    loadServers,
    selectServerBySlug,
    selectChannel,
    loadOlderMessages,
    jumpToLatest,
    sendMessage,
    updateMessage,
    deleteMessage,
    toggleReaction,
    togglePin,
    loadPinned,
    toggleBookmark,
    createPoll,
    votePoll,
    triggerBotAction,
    markChannelReadLocally,
    cleanup,
  }
})
