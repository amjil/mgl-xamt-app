<script setup lang="ts">
import { computed, ref } from "vue"
import type { ChatMessage } from "@/stores/useChatStore"
import { formatLocalTime } from "@/utils/message-grouping"
import VoicePlayer from "./VoicePlayer.vue"
import PollCard from "./PollCard.vue"
import LinkEmbedCard from "./LinkEmbedCard.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const ALLOWED_EMOJIS = ["👍", "❤️", "😂", "🎉"]
const LONG_TEXT_THRESHOLD = 400

const props = defineProps<{
  message: ChatMessage
  showHeader: boolean
  currentUserId: string
  editingMessageId: string | null
  canManageMessages: boolean
}>()

const emit = defineEmits<{
  reply: [msg: ChatMessage]
  edit: [msg: ChatMessage]
  delete: [msg: ChatMessage]
  togglePin: [messageId: string]
  toggleBookmark: [messageId: string]
  toggleReaction: [payload: { messageId: string; emoji: string }]
  votePoll: [payload: { pollId: string; optionId: string }]
  openPollDetails: [pollId: string]
  openLightbox: [payload: { images: Array<{ thumb: string; original: string }>; index: number }]
  jumpToMessage: [messageId: string]
  triggerBotAction: [payload: { messageId: string; actionKey: string }]
}>()

const expanded = ref(false)
const menuRef = ref<HTMLDetailsElement | null>(null)

const isMine = computed(() => props.message.user_id === props.currentUserId)
const isEdited = computed(
  () =>
    new Date(props.message.updated_at).getTime() > new Date(props.message.inserted_at).getTime()
)
const isMentioned = computed(() => props.message.mentioned_user_ids.includes(props.currentUserId))

const galleryImages = computed(() => {
  if (props.message.content_type !== "gallery") return null
  const imgs = props.message.content.images
  return Array.isArray(imgs) && imgs.length > 0
    ? (imgs as Array<{ thumb: string; original: string }>)
    : null
})

const audioSrc = computed(() =>
  props.message.content_type === "audio" && typeof props.message.content.url === "string"
    ? props.message.content.url
    : null
)

const isCollapsible = computed(
  () =>
    !audioSrc.value &&
    !galleryImages.value &&
    props.message.content_type !== "poll" &&
    props.message.plain_text.length > LONG_TEXT_THRESHOLD
)

const decoratedHtml = computed(() => {
  const html = props.message.content_html || ""
  if (!props.currentUserId) return html
  return html.replaceAll(
    `data-mention-id="${props.currentUserId}"`,
    `data-mention-id="${props.currentUserId}" data-you="true"`
  )
})

const reactionEntries = computed(() => {
  const map = props.message.reactions || {}
  return ALLOWED_EMOJIS.filter((e) => (map[e]?.length ?? 0) > 0).map((e) => ({
    emoji: e,
    users: map[e],
  }))
})

const pickerEmojis = computed(() => {
  const map = props.message.reactions || {}
  return ALLOWED_EMOJIS.filter((e) => (map[e]?.length ?? 0) === 0)
})

function closeMenu() {
  menuRef.value?.removeAttribute("open")
}

function onBookmark() {
  closeMenu()
  emit("toggleBookmark", props.message.id)
}

function onReply() {
  closeMenu()
  emit("reply", props.message)
}

function onEdit() {
  closeMenu()
  emit("edit", props.message)
}

function onTogglePin() {
  closeMenu()
  emit("togglePin", props.message.id)
}

function onDelete() {
  closeMenu()
  emit("delete", props.message)
}

function galleryCountAttr(total: number): string {
  return total > 8 ? "overflow" : String(Math.max(1, total))
}
</script>

<template>
  <article
    :id="`msg-${message.id}`"
    :class="[
      'xamt-message group',
      isMentioned && 'xamt-message--mentioned',
      editingMessageId === message.id && 'xamt-message--editing',
      message.deleted_at && 'xamt-message--deleted',
      message.is_pinned && 'is-pinned',
      !showHeader && 'xamt-message--grouped',
    ]"
    :data-message-id="message.id"
    :data-inserted-at="message.inserted_at"
  >
    <div :class="['xamt-message__header', !showHeader && 'xamt-message__header--spacer']">
      <div v-if="showHeader" class="xamt-avatar-wrap">
        <img
          v-if="message.author?.avatar"
          :src="message.author.avatar"
          alt=""
          class="xamt-message__avatar xamt-avatar--img"
        />
        <div v-else class="xamt-message__avatar">
          {{ (message.author?.display_name || "?").slice(0, 1) }}
        </div>
        <span v-if="message.author?.status_emoji" class="xamt-status-badge">
          <span class="xamt-status-badge__emoji">{{ message.author.status_emoji }}</span>
          <span v-if="message.author.status_text" class="xamt-status-badge__tip mongol-text">
            {{ message.author.status_text }}
          </span>
        </span>
      </div>
    </div>

    <time class="xamt-message__time" :datetime="message.inserted_at">
      {{ formatLocalTime(message.inserted_at) }}
    </time>

    <div v-if="message.deleted_at" class="xamt-message__body">
      <header v-if="showHeader" class="xamt-message__meta">
        <strong class="xamt-message__username mongol-text">
          <UprightText :text="message.author?.display_name || '?'" />
        </strong>
      </header>
      <div class="xamt-message__tombstone mongol-text">This message was deleted</div>
    </div>

    <div v-else class="xamt-message__body">
      <button
        v-if="message.reply_to"
        type="button"
        class="xamt-quote xamt-reply-snippet"
        @click="emit('jumpToMessage', message.reply_to.id)"
      >
        <span class="xamt-quote__mark">↳</span>
        <span class="xamt-quote__author mongol-text">
          <UprightText :text="message.reply_to.author?.display_name || '?'" />
        </span>
        <span class="xamt-quote__text mongol-text">
          <UprightText
            :text="
              message.reply_to.deleted_at ? 'This message was deleted' : message.reply_to.excerpt
            "
          />
        </span>
      </button>

      <header v-if="showHeader || isEdited || message.is_pinned" class="xamt-message__meta">
        <strong
          v-if="showHeader"
          :class="[
            'xamt-message__username mongol-text',
            message.author?.global_role === 'admin' && 'xamt-role--admin',
            message.author?.global_role === 'creator' && 'xamt-role--creator',
          ]"
        >
          <UprightText :text="message.author?.display_name || '?'" />
        </strong>
        <span v-if="showHeader && message.author?.is_bot" class="xamt-role-badge">BOT</span>
        <span v-if="isEdited" class="xamt-message__edited">edited</span>
        <span v-if="message.is_pinned" class="xamt-message__pinned" title="Pinned">📌</span>
      </header>

      <div :class="['xamt-message__content mongol-text', isCollapsible && 'relative']">
        <VoicePlayer
          v-if="audioSrc"
          :message-id="message.id"
          :src="audioSrc"
          :duration="typeof message.content.duration === 'number' ? message.content.duration : null"
          :own="isMine"
        />

        <template v-else-if="galleryImages">
          <div v-if="message.content_html.trim()" v-html="decoratedHtml" />
          <div class="xamt-media-grid" :data-count="galleryCountAttr(galleryImages.length)">
            <button
              v-for="(img, idx) in galleryImages.slice(0, 8)"
              :key="idx"
              type="button"
              class="xamt-media-grid__cell"
              @click="emit('openLightbox', { images: galleryImages, index: idx })"
            >
              <img :src="img.thumb" alt="" loading="lazy" />
              <span v-if="galleryImages.length > 8 && idx === 7" class="xamt-media-grid__more">
                +{{ galleryImages.length - 8 }}
              </span>
            </button>
          </div>
        </template>

        <PollCard
          v-else-if="message.poll"
          :poll="message.poll"
          :can-view-details="message.poll.results_open || isMine"
          @vote="(optionId) => emit('votePoll', { pollId: message.poll!.id, optionId })"
          @open-details="(pollId) => emit('openPollDetails', pollId)"
        />

        <template v-else>
          <div
            :class="['xamt-text-body', isCollapsible && !expanded && 'xamt-text-collapsed']"
            v-html="decoratedHtml"
          />
          <div v-if="isCollapsible" :class="['xamt-read-more-mask', expanded && 'is-expanded']">
            <button type="button" class="xamt-btn-read-more" @click="expanded = !expanded">
              {{ expanded ? "Show less" : "Read more" }}
            </button>
          </div>
        </template>

        <div
          v-if="message.content.actions && message.content.actions.length > 0"
          class="flex flex-row items-center gap-2 mt-1 pt-1 border-l border-[var(--xamt-line)] pl-2"
        >
          <div
            v-if="message.content.action_resolution"
            class="px-1.5 py-2.5 rounded-xl bg-[var(--xamt-accent-soft)] text-xs font-bold text-[var(--xamt-accent)] mongol-text"
          >
            {{ message.content.action_resolution.label }} · @{{
              message.content.action_resolution.actor_username
            }}
          </div>
          <template v-else>
            <button
              v-for="act in message.content.actions"
              :key="act.action_key"
              type="button"
              :class="[
                'xamt-btn py-2.5 px-2 text-xs font-bold mongol-text',
                act.style === 'primary' && 'xamt-btn--primary',
                act.style === 'danger' && 'text-[var(--xamt-error)] border-[var(--xamt-error)]/40',
                act.style !== 'primary' && act.style !== 'danger' && 'xamt-btn--soft',
              ]"
              @click="
                emit('triggerBotAction', { messageId: message.id, actionKey: act.action_key })
              "
            >
              {{ act.label }}
            </button>
          </template>
        </div>

        <LinkEmbedCard v-if="message.link_preview" :preview="message.link_preview" />
      </div>

      <div class="xamt-reactions">
        <details ref="menuRef" class="xamt-message__menu">
          <summary class="xamt-message__menu-toggle" title="Message actions">⋮</summary>
          <div class="xamt-message__actions" role="toolbar">
            <button
              type="button"
              :class="['xamt-message__action', message.is_bookmarked_by_me && 'is-active']"
              title="Bookmark"
              @click="onBookmark"
            >
              {{ message.is_bookmarked_by_me ? "★" : "☆" }}
            </button>
            <button type="button" class="xamt-message__action" title="Reply" @click="onReply">
              ↩
            </button>
            <button
              v-if="isMine && !audioSrc && message.content_type !== 'poll'"
              type="button"
              class="xamt-message__action"
              title="Edit"
              @click="onEdit"
            >
              ✎
            </button>
            <button
              v-if="canManageMessages"
              type="button"
              class="xamt-message__action"
              :title="message.is_pinned ? 'Unpin' : 'Pin'"
              @click="onTogglePin"
            >
              📌
            </button>
            <button
              v-if="isMine || canManageMessages"
              type="button"
              class="xamt-message__action xamt-message__action--danger"
              title="Delete"
              @click="onDelete"
            >
              🗑
            </button>
          </div>
        </details>

        <button
          v-for="item in reactionEntries"
          :key="item.emoji"
          type="button"
          :class="['xamt-reaction', item.users.includes(currentUserId) && 'is-mine']"
          :data-digits="String(item.users.length).length"
          @click="emit('toggleReaction', { messageId: message.id, emoji: item.emoji })"
        >
          <span class="xamt-reaction__emoji">{{ item.emoji }}</span>
          <span class="xamt-reaction__count">{{ item.users.length }}</span>
        </button>

        <div v-if="pickerEmojis.length > 0" class="xamt-reaction-picker">
          <button
            v-for="emoji in pickerEmojis"
            :key="emoji"
            type="button"
            class="xamt-reaction xamt-reaction--add"
            @click="emit('toggleReaction', { messageId: message.id, emoji })"
          >
            <span class="xamt-reaction__emoji">{{ emoji }}</span>
          </button>
        </div>
      </div>
    </div>
  </article>
</template>
