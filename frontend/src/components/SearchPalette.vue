<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"
import { useRouter } from "vue-router"
import { xamtApi, type LocatedMessageDto } from "@/api/xamt"
import { useAuthStore } from "@/stores/useAuthStore"
import MglInput from "@/components/mgl/MglInput.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const router = useRouter()
const auth = useAuthStore()

const open = ref(false)
const query = ref("")
const results = ref<LocatedMessageDto[]>([])
const loading = ref(false)
let debounceTimer: number | null = null
let reqSeq = 0

function openPalette() {
  if (!auth.isAuthenticated) return
  open.value = true
  query.value = ""
  results.value = []
  void nextTick(() => {
    const el = document.getElementById("global-search-q")
    el?.focus({ preventScroll: true })
  })
}

function closePalette() {
  open.value = false
  query.value = ""
  results.value = []
}

function onKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === "k") {
    if (!auth.isAuthenticated) return
    event.preventDefault()
    if (open.value) closePalette()
    else openPalette()
    return
  }
  if (event.key === "Escape" && open.value) {
    event.preventDefault()
    closePalette()
  }
}

function jumpToResult(msg: LocatedMessageDto) {
  closePalette()
  if (!msg.server?.slug || !msg.channel?.slug) return
  void router.push({
    name: "chat",
    params: { serverSlug: msg.server.slug, channelSlug: msg.channel.slug },
    query: { highlight: msg.id },
  })
}

watch(query, (val) => {
  if (debounceTimer) window.clearTimeout(debounceTimer)
  const trimmed = val.trim()
  if (!trimmed) {
    results.value = []
    loading.value = false
    return
  }

  loading.value = true
  debounceTimer = window.setTimeout(async () => {
    const seq = ++reqSeq
    try {
      const hits = await xamtApi.searchMessages(trimmed)
      if (seq === reqSeq) results.value = hits
    } finally {
      if (seq === reqSeq) loading.value = false
    }
  }, 300)
})

onMounted(() => {
  window.addEventListener("keydown", onKeydown)
  window.addEventListener("xamt:open_search", openPalette)
})

onBeforeUnmount(() => {
  if (debounceTimer) window.clearTimeout(debounceTimer)
  window.removeEventListener("keydown", onKeydown)
  window.removeEventListener("xamt:open_search", openPalette)
})
</script>

<template>
  <Teleport to="body">
    <div v-if="open" id="search-palette" class="xamt-search-palette" role="presentation">
      <button
        type="button"
        class="xamt-search-palette__backdrop"
        aria-label="Close search"
        @click="closePalette"
      />

      <div
        id="search-palette-panel"
        class="xamt-search-palette__panel"
        role="dialog"
        aria-modal="true"
      >
        <form class="xamt-search-palette__form" @submit.prevent>
          <span class="xamt-search-palette__icon" aria-hidden="true">🔍</span>
          <label class="xamt-search-palette__field">
            <MglInput
              id="global-search-q"
              v-model="query"
              :multiline="true"
              placeholder="Search"
              input-class="xamt-input mongol-input xamt-search-palette__input"
            />
          </label>
          <kbd class="xamt-search-palette__kbd">ESC</kbd>
        </form>

        <div id="global-search-results" class="xamt-search-palette__results">
          <p
            v-if="!loading && results.length === 0 && query.trim()"
            class="xamt-search-palette__empty"
          >
            No results for "{{ query }}"
          </p>

          <button
            v-for="msg in results"
            :key="msg.id"
            :id="`global-search-hit-${msg.id}`"
            type="button"
            class="xamt-search-result"
            @click="jumpToResult(msg)"
          >
            <div class="xamt-search-result__meta">
              <span class="xamt-search-result__author mongol-text">
                <UprightText :text="msg.author?.display_name || '?'" />
              </span>
              <div class="xamt-search-result__source">
                <span v-if="msg.channel" class="xamt-search-result__channel mongol-text">
                  #{{ msg.channel.name }}
                </span>
                <time class="xamt-search-result__date" :datetime="msg.inserted_at">
                  {{ msg.inserted_at.slice(0, 10) }}
                </time>
              </div>
            </div>
            <div class="xamt-search-result__content mongol-text" v-html="msg.content_html" />
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
