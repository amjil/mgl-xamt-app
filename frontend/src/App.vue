<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import { useRouter } from "vue-router"
import { useI18n } from "vue-i18n"
import { useAuthStore } from "@/stores/useAuthStore"
import { useChatStore } from "@/stores/useChatStore"
import { usePreferencesStore, type XamtTheme } from "@/stores/usePreferencesStore"
import SearchPalette from "@/components/SearchPalette.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const { t } = useI18n()
const router = useRouter()
const auth = useAuthStore()
const chat = useChatStore()
const prefs = usePreferencesStore()

const browserOffline = ref(navigator.onLine === false)
const themes: XamtTheme[] = ["steppe-light", "night-sky", "crimson-felt", "jade-meadow"]

// Only show offline capsule when browser is offline
const showOfflineBanner = computed(() => browserOffline.value)

function syncOnline() {
  browserOffline.value = navigator.onLine === false
  document.body.classList.toggle("xamt-is-offline", browserOffline.value)
  if (!browserOffline.value) {
    void chat.flushOfflineQueue()
  }
}

function openSearch() {
  window.dispatchEvent(new CustomEvent("xamt:open_search"))
}

async function handleLogout() {
  await auth.logout()
  await router.replace({ name: "login" })
}

function handleServiceWorkerMessage(event: MessageEvent) {
  const data = event.data
  if (!data?.type) return
  if (data.type === "xamt:offline-sent" && chat.activeChannel) {
    void chat.refreshPending(chat.activeChannel.id)
  } else if (data.type === "xamt:offline-rejected") {
    chat.lastRejectedDraft = data.content_html || null
    if (chat.activeChannel) void chat.refreshPending(chat.activeChannel.id)
  } else if (data.type === "xamt:offline-unauthorized") {
    window.dispatchEvent(new CustomEvent("xamt:auth-expired"))
  }
}

onMounted(() => {
  syncOnline()
  window.addEventListener("online", syncOnline)
  window.addEventListener("offline", syncOnline)

  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register("/pwa/service-worker.js", { scope: "/" }).catch(() => {})
    navigator.serviceWorker.addEventListener("message", handleServiceWorkerMessage)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener("online", syncOnline)
  window.removeEventListener("offline", syncOnline)
  navigator.serviceWorker?.removeEventListener("message", handleServiceWorkerMessage)
})
</script>

<template>
  <div
    id="xamt-offline-banner"
    :class="['xamt-offline-banner', showOfflineBanner && 'is-visible']"
    role="status"
    aria-live="polite"
    :aria-hidden="!showOfflineBanner"
  >
    <span class="mongol-text">{{ t("Network disconnected, reconnecting…") }}</span>
  </div>

  <div class="xamt-shell mn-shell">
    <!-- Left global navigation rail (auto-hidden in ChatView via CSS body:has(.xamt-app)) -->
    <aside id="leftnav" class="xamt-leftnav mn-rail">
      <nav class="xamt-leftnav__inner">
        <router-link :to="{ name: 'home' }" class="xamt-brand-mark" title="Xamt" aria-label="Xamt">
          <img src="/images/pwa-icon-192.png" alt="" width="42" height="42" decoding="async" />
        </router-link>

        <span class="xamt-leftnav__rule" aria-hidden="true" />

        <ul class="xamt-leftnav__links">
          <template v-if="auth.isAuthenticated">
            <li>
              <router-link :to="{ name: 'home' }" class="mongol-text">{{ t("Home") }}</router-link>
            </li>
            <li v-if="auth.user?.global_role === 'admin'">
              <router-link :to="{ name: 'admin-users' }" class="mongol-text">
                {{ t("Users") }}
              </router-link>
            </li>
            <li>
              <button type="button" class="xamt-leftnav__link-btn mongol-text" @click="openSearch">
                <span>{{ t("Search") }}</span>
              </button>
            </li>
          </template>
          <li v-else>
            <router-link :to="{ name: 'login' }" class="mongol-text">{{ t("Log in") }}</router-link>
          </li>
        </ul>

        <div class="xamt-leftnav__foot">
          <details v-if="auth.isAuthenticated && auth.user" class="xamt-user-menu">
            <summary class="xamt-nav-profile" :title="t('Profile')">
              <img
                v-if="auth.user.avatar"
                :src="auth.user.avatar"
                alt=""
                class="xamt-avatar xamt-avatar--sm xamt-avatar--img"
              />
              <div v-else class="xamt-avatar xamt-avatar--sm">
                {{ (auth.user.display_name || auth.user.username || "?").slice(0, 1) }}
              </div>
            </summary>

            <div class="xamt-user-menu__popover" role="menu">
              <div class="xamt-user-menu__header">
                <span class="font-bold text-sm text-[var(--xamt-text)] mongol-text">
                  <UprightText :text="auth.user.display_name || auth.user.username" />
                </span>
                <span class="text-xs text-[var(--xamt-muted)] mongol-text">
                  @{{ auth.user.username }}
                </span>
              </div>

              <span class="xamt-user-menu__divider" aria-hidden="true" />

              <router-link
                :to="{ name: 'profile', params: { username: auth.user.username } }"
                class="xamt-user-menu__item mongol-text"
              >
                {{ t("Profile") }}
              </router-link>
              <router-link :to="{ name: 'saved' }" class="xamt-user-menu__item mongol-text">
                {{ t("Saved") }}
              </router-link>
              <router-link :to="{ name: 'settings' }" class="xamt-user-menu__item mongol-text">
                {{ t("Settings") }}
              </router-link>
              <button
                type="button"
                class="xamt-user-menu__item xamt-user-menu__item--danger mongol-text"
                @click="handleLogout"
              >
                {{ t("Log out") }}
              </button>

              <span class="xamt-user-menu__divider" aria-hidden="true" />

              <div class="xamt-user-menu__theme">
                <span class="text-xs text-[var(--xamt-muted)] mongol-text">{{ t("Theme") }}</span>
                <div class="xamt-theme-palette" role="group">
                  <button
                    v-for="th in themes"
                    :key="th"
                    type="button"
                    :class="[
                      'xamt-theme-swatch',
                      th === 'steppe-light' && 'xamt-theme-swatch--steppe',
                      th === 'night-sky' && 'xamt-theme-swatch--night',
                      th === 'crimson-felt' && 'xamt-theme-swatch--crimson',
                      th === 'jade-meadow' && 'xamt-theme-swatch--jade',
                      prefs.theme === th && 'is-active',
                    ]"
                    @click="prefs.applyTheme(th)"
                  />
                </div>
              </div>
            </div>
          </details>

          <div v-else class="xamt-theme-palette" role="group" :aria-label="t('Theme')">
            <button
              v-for="th in themes"
              :key="th"
              type="button"
              :class="[
                'xamt-theme-swatch',
                th === 'steppe-light' && 'xamt-theme-swatch--steppe',
                th === 'night-sky' && 'xamt-theme-swatch--night',
                th === 'crimson-felt' && 'xamt-theme-swatch--crimson',
                th === 'jade-meadow' && 'xamt-theme-swatch--jade',
                prefs.theme === th && 'is-active',
              ]"
              @click="prefs.applyTheme(th)"
            />
          </div>
        </div>
      </nav>
    </aside>

    <!-- Main vertical-lr reading surface -->
    <div id="page-scroll" class="xamt-main-content mn-surface">
      <router-view />
    </div>
  </div>

  <SearchPalette />
</template>
