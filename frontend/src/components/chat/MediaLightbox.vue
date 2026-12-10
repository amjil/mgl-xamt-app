<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue"

const props = defineProps<{
  images: Array<{ thumb: string; original: string }>
  index: number
}>()

const emit = defineEmits<{
  close: []
  "update:index": [index: number]
}>()

let startX: number | null = null
let startY: number | null = null

function prev() {
  if (props.index > 0) emit("update:index", props.index - 1)
}

function next() {
  if (props.index < props.images.length - 1) emit("update:index", props.index + 1)
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Escape") emit("close")
  else if (e.key === "ArrowLeft") prev()
  else if (e.key === "ArrowRight") next()
}

function onPointerDown(e: PointerEvent) {
  if (e.pointerType === "mouse" && e.button !== 0) return
  startX = e.clientX
  startY = e.clientY
}

function onPointerUp(e: PointerEvent) {
  if (startX === null || startY === null) return
  const dx = e.clientX - startX
  const dy = e.clientY - startY
  startX = null
  startY = null
  if (Math.abs(dx) < 48 || Math.abs(dx) < Math.abs(dy)) return
  if (dx < 0) next()
  else prev()
}

onMounted(() => window.addEventListener("keydown", onKeydown))
onBeforeUnmount(() => window.removeEventListener("keydown", onKeydown))
</script>

<template>
  <div
    id="media-lightbox"
    class="xamt-lightbox"
    role="dialog"
    aria-modal="true"
    @pointerdown="onPointerDown"
    @pointerup="onPointerUp"
  >
    <button type="button" class="xamt-lightbox__close" aria-label="Close" @click="emit('close')">
      ✕
    </button>

    <img :src="images[index]?.original" alt="" class="xamt-lightbox__image" />

    <button
      v-if="index > 0"
      type="button"
      class="xamt-lightbox__nav xamt-lightbox__nav--prev"
      @click="prev"
    >
      ‹
    </button>
    <button
      v-if="index < images.length - 1"
      type="button"
      class="xamt-lightbox__nav xamt-lightbox__nav--next"
      @click="next"
    >
      ›
    </button>

    <div class="xamt-lightbox__counter">{{ index + 1 }} / {{ images.length }}</div>
  </div>
</template>
