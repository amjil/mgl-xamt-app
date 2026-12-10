<script setup lang="ts">
import { ref, watch } from "vue"
import type { PollDetailsDto } from "@/api/xamt"
import type { WsMessage } from "@/ws/protocol"
import MglInput from "@/components/mgl/MglInput.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const props = defineProps<{
  showPinned: boolean
  pinnedMessages: WsMessage[]
  canManageMessages: boolean
  pollDetails: PollDetailsDto | null
  deletingMessage: WsMessage | null
}>()

const emit = defineEmits<{
  closePinned: []
  unpin: [messageId: string]
  closePollDetails: []
  cancelDelete: []
  confirmDelete: [payload: { messageId: string; reason: string }]
}>()

const deleteReason = ref("")

watch(
  () => props.deletingMessage,
  () => {
    deleteReason.value = ""
  }
)
</script>

<template>
  <div
    v-if="showPinned"
    id="pinned-messages-drawer"
    class="xamt-modal"
    @keydown.esc="emit('closePinned')"
  >
    <div class="xamt-modal-backdrop" @click="emit('closePinned')" />
    <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10 xamt-pinned-drawer">
      <div class="xamt-bot-pane !flex-row justify-between items-center">
        <h2 class="text-lg font-bold tracking-wider mongol-text">Pinned messages</h2>
        <button type="button" class="xamt-icon-btn" @click="emit('closePinned')">✕</button>
      </div>

      <div class="xamt-bot-pane">
        <p v-if="pinnedMessages.length === 0" class="xamt-pinned-drawer__empty mongol-text">
          No pinned messages yet
        </p>
        <div v-else class="xamt-pinned-drawer__list">
          <article v-for="msg in pinnedMessages" :key="msg.id" class="xamt-pinned-card h-full">
            <button
              v-if="canManageMessages"
              type="button"
              class="xamt-pinned-card__unpin"
              title="Unpin"
              @click="emit('unpin', msg.id)"
            >
              −
            </button>
            <div class="xamt-pinned-card__body">
              <header class="xamt-pinned-card__meta">
                <strong class="xamt-pinned-card__name mongol-text">
                  <UprightText :text="msg.author?.display_name || '?'" />
                </strong>
              </header>
              <div class="xamt-pinned-card__content mongol-text" v-html="msg.content_html" />
            </div>
          </article>
        </div>
      </div>
    </div>
  </div>

  <div
    v-if="pollDetails"
    id="poll-details-drawer"
    class="xamt-modal"
    @keydown.esc="emit('closePollDetails')"
  >
    <div class="xamt-modal-backdrop" @click="emit('closePollDetails')" />
    <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10 xamt-poll-details">
      <div class="xamt-bot-pane !flex-row justify-between items-center">
        <h2 class="text-lg font-bold tracking-wider mongol-text">Poll details</h2>
        <button type="button" class="xamt-icon-btn" @click="emit('closePollDetails')">✕</button>
      </div>

      <div class="xamt-bot-pane">
        <p class="xamt-poll-details__question mongol-text font-bold">{{ pollDetails.question }}</p>
        <p class="xamt-poll-details__meta">
          <span class="mongol-text">Total: {{ pollDetails.total_votes }}</span>
        </p>
      </div>

      <div class="xamt-bot-pane">
        <section
          v-for="opt in pollDetails.options"
          :key="opt.id"
          class="xamt-poll-details__option h-full"
        >
          <header class="xamt-poll-details__option-head">
            <h3 class="xamt-poll-details__option-text mongol-text">{{ opt.text }}</h3>
            <span class="xamt-poll-details__option-count">{{ opt.votes_count }}</span>
          </header>
          <p v-if="opt.voters.length === 0" class="xamt-poll-details__empty mongol-text">
            No votes yet
          </p>
          <ul v-else class="xamt-poll-details__voters">
            <li v-for="v in opt.voters" :key="v.id" class="xamt-poll-details__voter">
              <span class="xamt-poll-details__name mongol-text">
                <UprightText :text="v.display_name || v.username" />
              </span>
            </li>
          </ul>
        </section>
      </div>
    </div>
  </div>

  <div
    v-if="deletingMessage"
    id="delete-reason-drawer"
    class="xamt-modal"
    @keydown.esc="emit('cancelDelete')"
  >
    <div class="xamt-modal-backdrop" @click="emit('cancelDelete')" />
    <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10">
      <div class="xamt-bot-pane !flex-row justify-between items-center">
        <h2 class="text-lg font-bold tracking-wider mongol-text">Delete message</h2>
        <button type="button" class="xamt-icon-btn" @click="emit('cancelDelete')">✕</button>
      </div>

      <form
        @submit.prevent="
          emit('confirmDelete', { messageId: deletingMessage.id, reason: deleteReason })
        "
      >
        <div class="xamt-bot-pane">
          <p class="xamt-delete-reason__preview mongol-text">
            {{ deletingMessage.plain_text.slice(0, 80) }}
          </p>
          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">Reason (optional)</span>
            <MglInput v-model="deleteReason" />
          </label>
          <div class="flex flex-row items-center gap-3 h-full">
            <button
              type="submit"
              class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
            >
              Delete
            </button>
            <button
              type="button"
              class="xamt-btn h-full px-2.5 text-xs mongol-text"
              @click="emit('cancelDelete')"
            >
              Cancel
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
</template>
