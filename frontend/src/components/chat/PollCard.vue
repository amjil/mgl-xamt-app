<script setup lang="ts">
import { computed } from "vue"
import type { PollDto } from "@/api/xamt"

const props = defineProps<{
  poll: PollDto
  canViewDetails: boolean
}>()

const emit = defineEmits<{
  vote: [optionId: string]
  openDetails: [pollId: string]
}>()

const totalVotes = computed(() =>
  props.poll.options.reduce((sum, opt) => sum + opt.votes_count, 0)
)

function percentOf(votes: number): number {
  if (totalVotes.value <= 0) return 0
  return Math.round((votes / totalVotes.value) * 100)
}
</script>

<template>
  <div class="xamt-poll" :data-poll-id="poll.id">
    <div class="xamt-poll__head">
      <h4 class="xamt-poll__question mongol-text">{{ poll.question }}</h4>
      <button
        v-if="canViewDetails"
        type="button"
        class="xamt-poll__details"
        title="Poll details"
        @click="emit('openDetails', poll.id)"
      >
        👥
      </button>
    </div>

    <div class="xamt-poll__options">
      <div
        v-for="opt in poll.options"
        :key="opt.id"
        :class="['xamt-poll__option', poll.selected_option_ids.includes(opt.id) && 'is-selected']"
      >
        <button type="button" class="xamt-poll__btn" @click="emit('vote', opt.id)">
          <div class="xamt-poll__bar" :style="{ '--poll-pct': `${percentOf(opt.votes_count)}%` }" />
          <span class="xamt-poll__option-text mongol-text">{{ opt.text }}</span>
        </button>
        <span class="xamt-poll__percent">{{ percentOf(opt.votes_count) }}%</span>
      </div>
    </div>

    <div class="xamt-poll__footer">
      <span class="mongol-text">{{ poll.allow_multiple ? "Multiple answers" : "Single answer" }}</span>
      <span class="xamt-poll__total">
        <span class="mongol-text">Total</span>
        <span class="poll-total-count">{{ totalVotes }}</span>
      </span>
    </div>
  </div>
</template>
