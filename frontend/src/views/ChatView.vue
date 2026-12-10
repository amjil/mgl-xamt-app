<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import { xamtApi, type ChannelDto, type PollDetailsDto, type ServerDto } from "@/api/xamt"
import { useAuthStore } from "@/stores/useAuthStore"
import { useChatStore, type ChatMessage } from "@/stores/useChatStore"
import { useRealtimeStore } from "@/stores/useRealtimeStore"
import { usePreferencesStore, type XamtTheme } from "@/stores/usePreferencesStore"
import { buildTimeline } from "@/utils/message-grouping"
import MglInput from "@/components/mgl/MglInput.vue"
import MessageComposer from "@/components/mgl/MessageComposer.vue"
import MessageItem from "@/components/chat/MessageItem.vue"
import MediaLightbox from "@/components/chat/MediaLightbox.vue"
import ChatModals from "@/components/chat/ChatModals.vue"
import BotManagerModal from "@/components/bots/BotManagerModal.vue"
import ChannelFormModal from "@/components/server/ChannelFormModal.vue"
import ServerSettingsModal from "@/components/server/ServerSettingsModal.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const PERM_MANAGE_MESSAGES = 1 << 2
const PERM_KICK_MEMBERS = 1 << 3
const PERM_MANAGE_CHANNELS = 1 << 5
const PERM_MANAGE_SERVER = 1 << 6

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const chat = useChatStore()
const realtime = useRealtimeStore()
const prefs = usePreferencesStore()

const messageListRef = ref<HTMLElement | null>(null)
const channelFilter = ref("")
const replyTarget = ref<{ id: string; authorName: string; excerpt: string } | null>(null)
const editingTarget = ref<{ id: string; html: string } | null>(null)
const deletingTarget = ref<ChatMessage | null>(null)
const showPinned = ref(false)
const showBotManager = ref(false)
const pollDetails = ref<PollDetailsDto | null>(null)
const lightbox = ref<{
  images: Array<{ thumb: string; original: string }>
  index: number
} | null>(null)
const mobilePanel = ref<"messages" | "channels" | "members">("messages")

let readObserver: IntersectionObserver | null = null
let lastAckedAt = ""

const timeline = computed(() => buildTimeline(chat.messages))

const canManageMessages = computed(() => {
  const perms = chat.activeServer?.viewer_permissions ?? 0
  return (perms & PERM_MANAGE_MESSAGES) === PERM_MANAGE_MESSAGES
})

const canManageServer = computed(() => {
  const perms = chat.activeServer?.viewer_permissions ?? 0
  return (
    chat.activeServer?.owner_id === auth.user?.id ||
    (perms & PERM_MANAGE_SERVER) === PERM_MANAGE_SERVER
  )
})

const canKickMembers = computed(
  () => ((chat.activeServer?.viewer_permissions ?? 0) & PERM_KICK_MEMBERS) !== 0
)
const canManageChannels = computed(
  () => ((chat.activeServer?.viewer_permissions ?? 0) & PERM_MANAGE_CHANNELS) !== 0
)

const showChannelModal = ref(false)
const editingChannel = ref<ChannelDto | null>(null)
const showServerSettings = ref(false)

function openCreateChannel() {
  editingChannel.value = null
  showChannelModal.value = true
}

function openRenameChannel(ch: ChannelDto) {
  editingChannel.value = ch
  showChannelModal.value = true
}

async function handleChannelSaved(ch: ChannelDto) {
  if (!chat.activeServer) return
  chat.channels = await xamtApi.listChannels(chat.activeServer.id)
  if (!editingChannel.value) {
    switchChannel(ch.slug)
  } else if (chat.activeChannel?.id === ch.id) {
    chat.activeChannel = ch
  }
}

async function handleMoveChannel(ch: ChannelDto, dir: "up" | "down") {
  chat.channels = await xamtApi.moveChannel(ch.id, dir)
}

async function handleDeleteChannel(ch: ChannelDto) {
  if (!chat.activeServer || !window.confirm("Delete this channel and all its messages?")) return
  await xamtApi.deleteChannel(ch.id)
  chat.channels = await xamtApi.listChannels(chat.activeServer.id)
  if (chat.activeChannel?.id === ch.id && chat.channels[0]) {
    switchChannel(chat.channels[0].slug)
  }
}

function handleServerUpdated(updated: ServerDto) {
  chat.activeServer = { ...chat.activeServer!, ...updated }
  const idx = chat.servers.findIndex((s) => s.id === updated.id)
  if (idx !== -1) chat.servers[idx] = { ...chat.servers[idx], ...updated }
}

const filteredChannels = computed(() => {
  const q = channelFilter.value.trim().toLowerCase()
  if (!q) return chat.channels
  return chat.channels.filter((c) => c.name.toLowerCase().includes(q) || c.slug.includes(q))
})

const onlineUsers = computed(() =>
  chat.activeChannel ? (realtime.onlineByChannel[chat.activeChannel.id] ?? []) : []
)

const typingUsers = computed(() => {
  if (!chat.activeChannel) return []
  return (realtime.typingByChannel[chat.activeChannel.id] ?? []).filter(
    (t) => t.user_id !== auth.user?.id
  )
})

async function scrollToLatest() {
  await nextTick()
  const el = messageListRef.value
  if (el) el.scrollLeft = el.scrollWidth
}

function observeLatestMessage() {
  readObserver?.disconnect()
  const container = messageListRef.value
  if (!container || !chat.activeChannel || chat.messages.length === 0) return

  const lastEl = container.querySelector(".xamt-message[data-message-id]:last-of-type")
  if (!lastEl) return

  readObserver = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting || !chat.activeChannel) continue
        const target = entry.target as HTMLElement
        const msgId = target.dataset.messageId
        const insertedAt = target.dataset.insertedAt
        if (!msgId || !insertedAt || (lastAckedAt && insertedAt <= lastAckedAt)) continue

        lastAckedAt = insertedAt
        realtime.sendReadAck(chat.activeChannel.id, msgId, insertedAt)
        chat.markChannelReadLocally(chat.activeChannel.id)
        readObserver?.unobserve(target)
      }
    },
    { root: container, threshold: 0.5 }
  )

  readObserver.observe(lastEl)
}

function handleMessageScroll() {
  const el = messageListRef.value
  if (!el || !chat.hasMore || chat.loadingOlder) return
  if (el.scrollLeft < 40) {
    const prevWidth = el.scrollWidth
    const prevLeft = el.scrollLeft
    chat.loadOlderMessages().then(async () => {
      await nextTick()
      const added = el.scrollWidth - prevWidth
      if (added > 0) el.scrollLeft = prevLeft + added
    })
  }
}

async function handleJumpToMessage(messageId: string) {
  let el = document.getElementById(`msg-${messageId}`)
  if (!el && chat.activeChannel) {
    await chat.selectChannel(chat.activeChannel, messageId)
    await nextTick()
    el = document.getElementById(`msg-${messageId}`)
  }
  if (!el) return
  el.scrollIntoView({ behavior: "smooth", block: "nearest", inline: "center" })
  el.classList.remove("is-highlighted")
  void el.offsetWidth
  el.classList.add("is-highlighted")
}

function handleDeleteRequest(msg: ChatMessage) {
  if (msg.user_id === auth.user?.id) {
    if (window.confirm("Delete this message?")) {
      void chat.deleteMessage(msg.id)
    }
  } else if (canManageMessages.value) {
    deletingTarget.value = msg
  }
}

async function handleOpenPinned() {
  await chat.loadPinned()
  showPinned.value = true
}

async function handleOpenPollDetails(pollId: string) {
  pollDetails.value = await xamtApi.getPollDetails(pollId)
}

function switchChannel(slug: string) {
  if (!chat.activeServer) return
  mobilePanel.value = "messages"
  router.push({ name: "chat", params: { serverSlug: chat.activeServer.slug, channelSlug: slug } })
}

watch(
  () => [route.params.serverSlug, route.params.channelSlug, route.query.highlight] as const,
  async ([serverSlug, channelSlug, highlight]) => {
    if (!serverSlug) return
    lastAckedAt = ""
    replyTarget.value = null
    editingTarget.value = null
    await chat.selectServerBySlug(
      String(serverSlug),
      channelSlug ? String(channelSlug) : undefined,
      highlight ? String(highlight) : undefined
    )
    if (highlight) {
      await handleJumpToMessage(String(highlight))
    } else {
      await scrollToLatest()
    }
    observeLatestMessage()
  },
  { immediate: true }
)

watch(
  () => chat.messages.length,
  async (nextLen, prevLen = 0) => {
    const el = messageListRef.value
    if (el && nextLen > prevLen && !chat.loadingOlder) {
      const nearEnd = el.scrollWidth - el.clientWidth - el.scrollLeft < 160
      if (nearEnd) await scrollToLatest()
    }
    await nextTick()
    observeLatestMessage()
  }
)

onBeforeUnmount(() => {
  readObserver?.disconnect()
  chat.cleanup()
})

const themes: XamtTheme[] = ["steppe-light", "night-sky", "crimson-felt", "jade-meadow"]
</script>

<template>
  <div class="xamt-chat">
    <div :class="['xamt-app', `xamt-app--panel-${mobilePanel}`]">
      <button
        v-if="mobilePanel !== 'messages'"
        type="button"
        class="xamt-drawer-backdrop"
        @click="mobilePanel = 'messages'"
      />

      <aside class="xamt-rail xamt-rail--servers">
        <router-link to="/" class="xamt-brand-mark" title="Home">X</router-link>
        <div class="xamt-rail__theme">
          <div class="xamt-theme-palette">
            <button
              v-for="t in themes"
              :key="t"
              type="button"
              :class="[
                'xamt-theme-swatch',
                t === 'steppe-light' && 'xamt-theme-swatch--steppe',
                t === 'night-sky' && 'xamt-theme-swatch--night',
                t === 'crimson-felt' && 'xamt-theme-swatch--crimson',
                t === 'jade-meadow' && 'xamt-theme-swatch--jade',
                prefs.theme === t && 'is-active',
              ]"
              @click="prefs.applyTheme(t)"
            />
          </div>
        </div>
      </aside>

      <aside class="xamt-rail xamt-rail--channels">
        <div class="xamt-rail__pane xamt-rail__pane--top">
          <div class="xamt-rail__header">
            <h1 class="xamt-rail__title mongol-text">
              <UprightText :text="chat.activeServer?.name" />
            </h1>
            <button
              v-if="canManageServer || canKickMembers"
              id="open-server-settings"
              type="button"
              class="xamt-icon-btn"
              title="Server settings"
              @click="showServerSettings = true"
            >
              🏛
            </button>
            <button
              v-if="canManageChannels"
              id="open-create-channel"
              type="button"
              class="xamt-icon-btn"
              title="Create channel"
              @click="openCreateChannel"
            >
              +
            </button>
            <button
              v-if="canManageServer"
              id="open-bot-manager"
              type="button"
              class="xamt-icon-btn"
              title="Bot Manager"
              @click="showBotManager = true"
            >
              ⚙
            </button>
          </div>

          <div class="xamt-rail__section">
            <div class="xamt-channel-filter">
              <MglInput
                v-model="channelFilter"
                placeholder="Filter..."
                input-class="xamt-input mongol-input xamt-channel-filter__input"
              />
            </div>

            <nav class="xamt-channel-nav">
              <div
                v-for="ch in filteredChannels"
                :key="ch.id"
                :class="['xamt-channel-item', chat.activeChannel?.id === ch.id && 'is-active']"
              >
                <a
                  href="#"
                  :class="[
                    'xamt-channel-link',
                    chat.activeChannel?.id === ch.id && 'is-active',
                    ch.has_unread && 'has-unread',
                  ]"
                  @click.prevent="switchChannel(ch.slug)"
                >
                  <span class="xamt-channel-hash">#</span>
                  <span class="mongol-text">
                    <UprightText :text="ch.name" />
                  </span>
                  <span
                    v-if="ch.has_unread && chat.activeChannel?.id !== ch.id"
                    class="xamt-unread-dot"
                  />
                </a>
                <details v-if="canManageChannels" class="xamt-menu">
                  <summary class="xamt-icon-btn" aria-label="Channel actions">⋮</summary>
                  <div class="xamt-menu__list">
                    <button type="button" class="xamt-icon-btn" @click="handleMoveChannel(ch, 'up')">
                      ↑
                    </button>
                    <button
                      type="button"
                      class="xamt-icon-btn"
                      @click="handleMoveChannel(ch, 'down')"
                    >
                      ↓
                    </button>
                    <button type="button" class="xamt-icon-btn" @click="openRenameChannel(ch)">
                      ✎
                    </button>
                    <button type="button" class="xamt-icon-btn" @click="handleDeleteChannel(ch)">
                      🗑
                    </button>
                  </div>
                </details>
              </div>
            </nav>
          </div>
        </div>

        <div class="xamt-rail__pane xamt-rail__pane--members">
          <div class="xamt-rail__section">
            <h3 class="xamt-rail__section-head mongol-text">Online</h3>
            <ul class="xamt-member-list">
              <li v-for="u in onlineUsers" :key="u.id" class="xamt-member">
                <span class="xamt-presence is-online" />
                <span class="xamt-member__name mongol-text">
                  <UprightText :text="u.display_name" />
                </span>
              </li>
            </ul>
          </div>
        </div>
      </aside>

      <section class="xamt-main">
        <header class="xamt-main__header xamt-mobile-toolbar">
          <button
            type="button"
            class="xamt-mobile-nav__btn"
            @click="mobilePanel = mobilePanel === 'channels' ? 'messages' : 'channels'"
          >
            ☰
          </button>
          <h2 class="xamt-main__title">
            <span class="xamt-channel-hash">#</span>
            <span class="mongol-text">
              <UprightText :text="chat.activeChannel?.name" />
            </span>
          </h2>
          <button
            v-if="chat.activeChannel"
            id="toggle-pinned-drawer"
            type="button"
            class="xamt-icon-btn"
            title="Pinned messages"
            @click="handleOpenPinned"
          >
            📌
          </button>
          <button
            v-if="canManageServer"
            id="open-bot-manager-toolbar"
            type="button"
            class="xamt-icon-btn shrink-0"
            title="Manage Bots"
            @click="showBotManager = true"
          >
            ⚙
          </button>
          <button
            type="button"
            class="xamt-mobile-nav__btn"
            @click="mobilePanel = mobilePanel === 'members' ? 'messages' : 'members'"
          >
            👥
          </button>
        </header>

        <div class="xamt-chat-window">
          <div class="xamt-messages-region">
            <div
              ref="messageListRef"
              class="xamt-messages mn-surface"
              @scroll="handleMessageScroll"
            >
              <template v-for="item in timeline" :key="item.id">
                <div v-if="item.kind === 'date'" class="xamt-date-divider" role="separator">
                  <span class="xamt-date-divider__text">-- {{ item.date }} --</span>
                </div>
                <MessageItem
                  v-else
                  :message="item.message"
                  :show-header="item.showHeader"
                  :current-user-id="auth.user?.id || ''"
                  :editing-message-id="editingTarget?.id || null"
                  :can-manage-messages="canManageMessages"
                  @reply="
                    (msg) => {
                      editingTarget = null
                      replyTarget = {
                        id: msg.id,
                        authorName: msg.author?.display_name || '?',
                        excerpt: msg.plain_text.slice(0, 40),
                      }
                    }
                  "
                  @edit="
                    (msg) => {
                      replyTarget = null
                      editingTarget = { id: msg.id, html: msg.content_html }
                    }
                  "
                  @delete="handleDeleteRequest"
                  @toggle-pin="(id) => chat.togglePin(id)"
                  @toggle-bookmark="(id) => chat.toggleBookmark(id)"
                  @toggle-reaction="({ messageId, emoji }) => chat.toggleReaction(messageId, emoji)"
                  @vote-poll="({ pollId, optionId }) => chat.votePoll(pollId, optionId)"
                  @open-poll-details="handleOpenPollDetails"
                  @open-lightbox="
                    (payload) => {
                      lightbox = payload
                    }
                  "
                  @jump-to-message="handleJumpToMessage"
                  @trigger-bot-action="
                    ({ messageId, actionKey }) => chat.triggerBotAction(messageId, actionKey)
                  "
                />
              </template>

              <article
                v-for="pending in chat.pendingMessages"
                :key="pending.id"
                class="xamt-message xamt-message--pending group"
              >
                <div class="xamt-message__header xamt-message__header--spacer" aria-hidden="true" />
                <div class="xamt-message__body">
                  <div
                    class="xamt-message__content mongol-text"
                    v-html="pending.payload.content_html"
                  />
                  <div class="xamt-message__pending-status mongol-text">
                    <span>Waiting for network…</span>
                  </div>
                </div>
              </article>
            </div>

            <button
              v-if="chat.hasNewer"
              type="button"
              class="xamt-jump-latest is-visible mongol-text"
              @click="chat.jumpToLatest().then(scrollToLatest)"
            >
              Latest →
            </button>
          </div>

          <div v-if="typingUsers.length > 0" class="xamt-typing mongol-text">
            <template v-if="typingUsers.length === 1">
              <UprightText :text="typingUsers[0].display_name" />
              <span> is typing...</span>
            </template>
            <span v-else>Several people are typing...</span>
          </div>

          <MessageComposer
            v-if="chat.activeServer && chat.activeChannel"
            :server-id="chat.activeServer.id"
            :channel-id="chat.activeChannel.id"
            :reply-to="replyTarget"
            :editing-message="editingTarget"
            @send="
              (payload) => {
                replyTarget = null
                chat.sendMessage(payload).then(scrollToLatest)
              }
            "
            @save-edit="
              ({ messageId, contentHtml }) => {
                editingTarget = null
                chat.updateMessage(messageId, contentHtml)
              }
            "
            @cancel-edit="editingTarget = null"
            @send-poll="
              (payload) => {
                chat.createPoll(payload).then(scrollToLatest)
              }
            "
            @typing="
              (active) => chat.activeChannel && realtime.sendTyping(chat.activeChannel.id, active)
            "
            @cancel-reply="replyTarget = null"
          />
        </div>
      </section>
    </div>

    <ChatModals
      :show-pinned="showPinned"
      :pinned-messages="chat.pinnedMessages"
      :can-manage-messages="canManageMessages"
      :poll-details="pollDetails"
      :deleting-message="deletingTarget"
      @close-pinned="showPinned = false"
      @unpin="(id) => chat.togglePin(id)"
      @close-poll-details="pollDetails = null"
      @cancel-delete="deletingTarget = null"
      @confirm-delete="
        ({ messageId, reason }) => {
          deletingTarget = null
          chat.deleteMessage(messageId, reason)
        }
      "
    />

    <BotManagerModal
      v-if="chat.activeServer"
      :show="showBotManager"
      :server-id="chat.activeServer.id"
      :channels="chat.channels"
      @close="showBotManager = false"
    />

    <ChannelFormModal
      v-if="chat.activeServer"
      :show="showChannelModal"
      :server-id="chat.activeServer.id"
      :editing-channel="editingChannel"
      @close="showChannelModal = false"
      @saved="handleChannelSaved"
    />

    <ServerSettingsModal
      v-if="chat.activeServer"
      :show="showServerSettings"
      :server="chat.activeServer"
      :can-manage-server="canManageServer"
      :can-kick-members="canKickMembers"
      @close="showServerSettings = false"
      @updated="handleServerUpdated"
    />

    <MediaLightbox
      v-if="lightbox"
      :images="lightbox.images"
      :index="lightbox.index"
      @update:index="(i) => lightbox && (lightbox.index = i)"
      @close="lightbox = null"
    />
  </div>
</template>
