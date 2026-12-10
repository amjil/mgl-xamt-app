<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"

let activeStopper: (() => void) | null = null

const props = defineProps<{
  messageId: string
  src: string
  duration?: number | null
  own: boolean
}>()

const audioRef = ref<HTMLAudioElement | null>(null)
const playing = ref(false)
const progress = ref(0)
const effectiveDuration = ref(props.duration || 30)
const played = ref(props.own || localStorage.getItem(`xamt:voice-played:${props.messageId}`) === "1")

function stop() {
  if (audioRef.value) {
    audioRef.value.pause()
    audioRef.value.currentTime = 0
  }
  playing.value = false
  progress.value = 0
  if (activeStopper === stop) activeStopper = null
}

function toggle() {
  if (playing.value) {
    stop()
    return
  }
  if (!audioRef.value) return
  if (activeStopper && activeStopper !== stop) activeStopper()
  activeStopper = stop

  audioRef.value
    .play()
    .then(() => {
      playing.value = true
      if (!props.own) {
        played.value = true
        try {
          localStorage.setItem(`xamt:voice-played:${props.messageId}`, "1")
        } catch {
          /* ignore quota errors */
        }
      }
    })
    .catch(stop)
}

function onTimeUpdate() {
  const el = audioRef.value
  if (!el || !playing.value || !Number.isFinite(el.duration) || el.duration <= 0) return
  progress.value = Math.max(0, Math.min(1, el.currentTime / el.duration))
}

function onLoadedMeta() {
  if (props.duration) return
  const d = audioRef.value?.duration
  if (d && Number.isFinite(d) && d > 0) {
    effectiveDuration.value = Math.max(1, Math.min(60, Math.round(d)))
  }
}

onMounted(() => {
  if (props.duration) effectiveDuration.value = Math.max(1, Math.min(60, props.duration))
})

onBeforeUnmount(stop)
</script>

<template>
  <div
    :class="['xamt-message__audio', played && 'is-played']"
    :style="{ '--voice-duration': String(effectiveDuration), '--voice-progress': String(progress) }"
  >
    <audio
      ref="audioRef"
      class="xamt-voice-bar__media"
      preload="metadata"
      :src="src"
      @ended="stop"
      @timeupdate="onTimeUpdate"
      @loadedmetadata="onLoadedMeta"
    />
    <button
      type="button"
      :class="['xamt-voice-bar', playing && 'is-playing']"
      :aria-pressed="playing"
      @click="toggle"
    >
      <span class="xamt-voice-bar__progress" aria-hidden="true" />
      <span class="xamt-voice-bar__play">▶</span>
      <span class="xamt-voice-bar__stop">■</span>
    </button>
    <span v-if="!own && !played" class="xamt-voice-bar__unread" aria-hidden="true" />
  </div>
</template>
