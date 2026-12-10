<script setup lang="ts">
import { onMounted, ref } from "vue"
import { useRouter } from "vue-router"
import { xamtApi, type LocatedMessageDto } from "@/api/xamt"
import UprightText from "@/components/mgl/UprightText.vue"

const router = useRouter()
const bookmarks = ref<LocatedMessageDto[]>([])

async function loadBookmarks() {
  bookmarks.value = await xamtApi.listBookmarks()
}

async function unsave(messageId: string) {
  await xamtApi.toggleBookmark(messageId)
  bookmarks.value = bookmarks.value.filter((m) => m.id !== messageId)
}

function jumpTo(msg: LocatedMessageDto) {
  if (!msg.server?.slug || !msg.channel?.slug) return
  void router.push({
    name: "chat",
    params: { serverSlug: msg.server.slug, channelSlug: msg.channel.slug },
    query: { highlight: msg.id },
  })
}

function openSearch() {
  window.dispatchEvent(new CustomEvent("xamt:open_search"))
}

onMounted(() => {
  void loadBookmarks()
})
</script>

<template>
  <main id="saved-page" class="xamt-home-canvas xamt-saved">
    <aside class="xamt-home-section">
      <header class="xamt-home-section__header">
        <div class="flex flex-row items-center gap-2">
          <router-link to="/" class="xamt-icon-btn" title="Back">←</router-link>
          <h1 class="font-bold text-base tracking-widest mongol-text">Saved</h1>
        </div>
        <button
          type="button"
          class="xamt-btn xamt-btn--soft py-2.5 px-2 text-xs font-bold"
          @click="openSearch"
        >
          <span class="mongol-text">Search</span>
          <kbd class="xamt-search-palette__kbd xamt-search-palette__kbd--inline">⌘K</kbd>
        </button>
      </header>

      <div class="xamt-home-card justify-between">
        <p class="text-xs text-[var(--xamt-muted)] mongol-text leading-relaxed">
          Messages you starred, across every server you can still read.
        </p>
        <span class="text-xs font-bold text-[var(--xamt-accent)]">★ {{ bookmarks.length }}</span>
      </div>
    </aside>

    <section class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-sm mongol-text">Bookmarks</h2>
        <span class="text-xs font-bold text-[var(--xamt-muted)]">{{ bookmarks.length }}</span>
      </header>

      <div
        v-if="bookmarks.length === 0"
        id="saved-empty"
        class="xamt-home-card justify-center items-center text-xs text-[var(--xamt-muted)]"
      >
        <span class="xamt-ornament" aria-hidden="true" />
        <p class="mongol-text">No saved messages yet.</p>
      </div>

      <div v-else id="saved-list" class="flex flex-col gap-3 h-full">
        <article
          v-for="msg in bookmarks"
          :key="msg.id"
          :id="`saved-msg-${msg.id}`"
          class="xamt-home-card relative pr-3"
        >
          <button
            type="button"
            class="xamt-search-result xamt-saved__jump h-full !max-w-none !p-0"
            @click="jumpTo(msg)"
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

          <button
            :id="`unsave-message-${msg.id}`"
            type="button"
            class="xamt-saved__unsave"
            title="Remove bookmark"
            @click="unsave(msg.id)"
          >
            ★
          </button>
        </article>
      </div>
    </section>
  </main>
</template>
