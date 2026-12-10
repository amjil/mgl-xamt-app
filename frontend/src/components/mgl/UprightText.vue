<script setup lang="ts">
import { computed } from "vue"
import { emojiRichText } from "@/utils/emoji.js"

const props = defineProps<{
  text?: string | null
}>()

// emojiRichText escapes HTML entities before wrapping emoji runs in .xamt-emoji
const html = computed(() => emojiRichText(props.text || ""))
</script>

<template>
  <span v-html="html" />
</template>
