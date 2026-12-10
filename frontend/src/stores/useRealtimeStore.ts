import { defineStore } from "pinia"
import { ref } from "vue"
import { WsClient, type ConnectionState } from "@/ws/WsClient"
import type { WsMessage, WsPresenceUser, WsTypingEntry } from "@/ws/protocol"

export const useRealtimeStore = defineStore("realtime", () => {
  const status = ref<ConnectionState>("disconnected")
  const onlineByChannel = ref<Record<string, WsPresenceUser[]>>({})
  const typingByChannel = ref<Record<string, WsTypingEntry[]>>({})

  let client: WsClient | null = null

  function init(wsUrl: string, getToken: () => string | null, onUnauthorized: () => void) {
    if (client) return client

    client = new WsClient({
      url: wsUrl,
      getToken,
      onStateChange: (next) => {
        status.value = next
      },
      onAuthError: () => {
        onUnauthorized()
      },
    })

    client.on("presence.state", (data, topic) => {
      const channelId = topic.replace("channel:", "")
      onlineByChannel.value[channelId] = data.online
      typingByChannel.value[channelId] = data.typing
    })

    client.on("presence.diff", (data, topic) => {
      const channelId = topic.replace("channel:", "")
      const map = new Map((onlineByChannel.value[channelId] ?? []).map((u) => [u.id, u]))
      data.leaves.forEach((u) => map.delete(u.id))
      data.joins.forEach((u) => map.set(u.id, u))
      onlineByChannel.value[channelId] = Array.from(map.values())
    })

    client.on("typing.diff", (data, topic) => {
      const channelId = topic.replace("channel:", "")
      const map = new Map((typingByChannel.value[channelId] ?? []).map((t) => [t.user_id, t]))
      data.leaves.forEach((t) => map.delete(t.user_id))
      data.joins.forEach((t) => map.set(t.user_id, t))
      typingByChannel.value[channelId] = Array.from(map.values())
    })

    client.connect()
    return client
  }

  function joinChannel(
    channelId: string,
    handlers: {
      onMessageCreated?: (msg: WsMessage) => void
      onMessageUpdated?: (msg: WsMessage) => void
      onMessageDeleted?: (msg: WsMessage) => void
      onReactionChanged?: (payload: {
        message_id: string
        summary: Record<string, string[]>
      }) => void
      onPollUpdated?: (payload: {
        channel_id: string
        message_id: string
        user_id: string
        poll: {
          id: string
          options: Array<{ id: string; text: string; votes_count: number; position: number }>
          selected_option_ids: string[]
        }
      }) => void
      onMessagePinned?: (payload: { message_id: string; is_pinned: boolean }) => void
      onStatusChanged?: (payload: {
        user_id: string
        emoji: string | null
        text: string | null
      }) => void
    }
  ): () => void {
    if (!client) return () => {}

    const targetTopic = `channel:${channelId}` as const
    const offs: Array<() => void> = [client.subscribe(targetTopic)]

    if (handlers.onMessageCreated) {
      offs.push(
        client.on("message.created", (msg) => {
          if (msg.channel_id === channelId) handlers.onMessageCreated?.(msg)
        })
      )
    }
    if (handlers.onMessageUpdated) {
      offs.push(
        client.on("message.updated", (msg) => {
          if (msg.channel_id === channelId) handlers.onMessageUpdated?.(msg)
        })
      )
    }
    if (handlers.onMessageDeleted) {
      offs.push(
        client.on("message.deleted", (msg) => {
          if (msg.channel_id === channelId) handlers.onMessageDeleted?.(msg)
        })
      )
    }
    if (handlers.onReactionChanged) {
      offs.push(
        client.on("reaction.changed", (data, topic) => {
          if (topic === targetTopic) handlers.onReactionChanged?.(data)
        })
      )
    }
    if (handlers.onPollUpdated) {
      offs.push(
        client.on("poll.updated", (data) => {
          if (data.channel_id === channelId) handlers.onPollUpdated?.(data)
        })
      )
    }
    if (handlers.onMessagePinned) {
      offs.push(
        client.on("message.pinned", (data, topic) => {
          if (topic === targetTopic) handlers.onMessagePinned?.(data)
        })
      )
    }
    if (handlers.onStatusChanged) {
      offs.push(client.on("status.changed", (data) => handlers.onStatusChanged?.(data)))
    }

    return () => offs.forEach((fn) => fn())
  }

  function joinServer(
    serverId: string,
    handlers: {
      onChannelsChanged?: () => void
      onMemberRemoved?: (payload: { server_id: string; user_id: string }) => void
    }
  ): () => void {
    if (!client) return () => {}

    const targetTopic = `server:${serverId}` as const
    const offs: Array<() => void> = [client.subscribe(targetTopic)]

    if (handlers.onChannelsChanged) {
      offs.push(
        client.on("channels.changed", (data, topic) => {
          if (topic === targetTopic || topic === "server:*" || data.server_id === serverId) {
            handlers.onChannelsChanged?.()
          }
        })
      )
    }
    if (handlers.onMemberRemoved) {
      offs.push(
        client.on("member.removed", (data) => {
          if (data.server_id === serverId) handlers.onMemberRemoved?.(data)
        })
      )
    }

    return () => offs.forEach((fn) => fn())
  }

  function disconnect() {
    client?.disconnect()
  }

  return {
    status,
    onlineByChannel,
    typingByChannel,
    init,
    joinChannel,
    joinServer,
    disconnect,
    sendTyping: (channelId: string, active: boolean) => client?.sendTyping(channelId, active),
    sendReadAck: (channelId: string, messageId: string, insertedAt: string) =>
      client?.sendReadAck(channelId, messageId, insertedAt),
  }
})
