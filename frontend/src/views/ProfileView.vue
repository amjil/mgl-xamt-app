<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useRoute } from "vue-router"
import { xamtApi, type UserProfileDto } from "@/api/xamt"
import { useAuthStore } from "@/stores/useAuthStore"
import UprightText from "@/components/mgl/UprightText.vue"

const route = useRoute()
const auth = useAuthStore()

const profile = ref<UserProfileDto | null>(null)
const notFound = ref(false)

const isSelf = computed(
  () => Boolean(profile.value && auth.user && profile.value.user.id === auth.user.id)
)

watch(
  () => route.params.username,
  async (username) => {
    if (!username) return
    notFound.value = false
    try {
      profile.value = await xamtApi.getUserProfile(String(username))
    } catch {
      profile.value = null
      notFound.value = true
    }
  },
  { immediate: true }
)
</script>

<template>
  <main id="user-profile-canvas" class="xamt-home-canvas">
    <section v-if="notFound" class="xamt-home-section">
      <div class="xamt-home-card items-center justify-center">
        <p class="text-sm text-[var(--xamt-muted)] mongol-text">User not found.</p>
        <router-link to="/" class="xamt-btn xamt-btn--primary mongol-text">Back home</router-link>
      </div>
    </section>

    <template v-else-if="profile">
      <aside class="xamt-home-section">
        <header class="xamt-home-section__header">
          <div class="flex flex-row items-center gap-2">
            <router-link to="/" class="xamt-icon-btn" title="Back">←</router-link>
            <h1 class="font-bold text-base tracking-widest mongol-text">User Profile</h1>
          </div>
          <router-link
            v-if="isSelf"
            to="/settings"
            class="xamt-btn py-2.5 px-2 text-xs font-bold mongol-text"
          >
            Edit
          </router-link>
        </header>

        <div class="xamt-home-card items-center justify-between">
          <div class="flex flex-row items-center gap-3 h-full">
            <div
              class="w-14 h-14 rounded-2xl bg-[var(--xamt-accent)]/15 text-[var(--xamt-accent)] flex items-center justify-center font-bold text-xl overflow-hidden border border-[var(--xamt-line)] shrink-0"
            >
              <img
                v-if="profile.user.avatar"
                :src="profile.user.avatar"
                alt=""
                class="w-full h-full object-cover"
              />
              <span v-else>{{ profile.user.display_name.slice(0, 1).toUpperCase() }}</span>
            </div>

            <span class="text-xl font-bold xamt-profile__display-name mongol-text">
              <UprightText :text="profile.user.display_name" />
            </span>
            <span class="text-xs text-[var(--xamt-muted)] xamt-profile__username">
              @{{ profile.user.username }}
            </span>
            <span v-if="profile.user.is_bot" class="xamt-role-pill xamt-role-pill--bot">BOT</span>
          </div>

          <div class="flex flex-row items-center justify-between h-full gap-3">
            <div
              v-if="profile.user.status_emoji || profile.user.status_text"
              class="flex flex-row items-center gap-1.5 px-1.5 py-2.5 rounded-xl bg-[var(--xamt-bg)] border border-[var(--xamt-line)] text-xs"
            >
              <span v-if="profile.user.status_emoji">{{ profile.user.status_emoji }}</span>
              <span v-if="profile.user.status_text" class="mongol-text">
                <UprightText :text="profile.user.status_text" />
              </span>
            </div>
            <span class="text-xs text-[var(--xamt-muted)] mt-auto">
              Joined {{ profile.inserted_at.slice(0, 10) }}
            </span>
          </div>
        </div>
      </aside>

      <section v-if="profile.bio" class="xamt-home-section">
        <header class="xamt-home-section__header">
          <h2 class="font-bold text-sm mongol-text">Bio</h2>
        </header>
        <div class="xamt-home-card">
          <p class="text-sm leading-relaxed whitespace-pre-line h-full mongol-text">
            {{ profile.bio }}
          </p>
        </div>
      </section>

      <section class="xamt-home-section">
        <header class="xamt-home-section__header">
          <h2 class="font-bold text-sm mongol-text">Mutual Servers</h2>
          <span class="text-xs font-bold text-[var(--xamt-muted)]">
            {{ profile.mutual_servers.length }}
          </span>
        </header>

        <div class="flex flex-col gap-3 h-full">
          <div
            v-if="profile.mutual_servers.length === 0"
            class="xamt-user-strip justify-center text-xs text-[var(--xamt-muted)] px-3 mongol-text"
          >
            No mutual servers.
          </div>

          <router-link
            v-for="srv in profile.mutual_servers"
            :key="srv.id"
            :to="{ name: 'chat', params: { serverSlug: srv.slug } }"
            class="xamt-user-strip justify-between"
          >
            <span class="font-bold text-sm mongol-text">{{ srv.name }}</span>
            <span class="text-xs text-[var(--xamt-muted)]">→</span>
          </router-link>
        </div>
      </section>

      <section class="xamt-home-section">
        <header class="xamt-home-section__header">
          <h2 class="font-bold text-sm mongol-text">Recent Messages</h2>
          <span class="text-xs font-bold text-[var(--xamt-muted)]">
            {{ profile.recent_messages.length }}
          </span>
        </header>

        <div class="flex flex-col gap-3 h-full">
          <div
            v-if="profile.recent_messages.length === 0"
            class="xamt-user-strip justify-center text-xs text-[var(--xamt-muted)] px-3 mongol-text"
          >
            No recent messages.
          </div>

          <router-link
            v-for="msg in profile.recent_messages"
            :key="msg.id"
            :to="{
              name: 'chat',
              params: { serverSlug: msg.server.slug, channelSlug: msg.channel.slug },
              query: { highlight: msg.id },
            }"
            class="xamt-home-card"
          >
            <div class="text-xs text-[var(--xamt-muted)] border-r border-[var(--xamt-line)] pr-2">
              <span class="font-bold text-[var(--xamt-accent)] mongol-text">
                {{ msg.server.name }} · #{{ msg.channel.name }}
              </span>
            </div>
            <p class="text-sm text-[var(--xamt-text)] line-clamp-2 mongol-text">
              {{ msg.plain_text }}
            </p>
          </router-link>
        </div>
      </section>
    </template>
  </main>
</template>
