<script setup lang="ts">
import { ref } from "vue"
import { useRoute } from "vue-router"
import { useI18n } from "vue-i18n"
import { useAuthStore } from "@/stores/useAuthStore"

const { t } = useI18n()
const route = useRoute()
const auth = useAuthStore()

const loading = ref(false)
const errorMessage = ref<string | null>(null)

async function handleLogin() {
  loading.value = true
  errorMessage.value = null
  try {
    const returnTo = typeof route.query.redirect === "string" ? route.query.redirect : undefined
    await auth.startMglLogin(returnTo)
  } catch (err) {
    errorMessage.value =
      err instanceof Error
        ? err.message
        : t("Mgl ID is temporarily unavailable. Try again later.")
    loading.value = false
  }
}
</script>

<template>
  <main id="login-panel" class="xamt-home-canvas">
    <aside class="xamt-home-section">
      <header class="xamt-home-section__header">
        <div class="flex flex-row items-center gap-2">
          <h1 class="font-bold text-base tracking-widest mongol-text">{{ t("Log in") }}</h1>
        </div>
      </header>

      <div class="xamt-home-card justify-between">
        <div class="flex flex-row items-center gap-3 h-full">
          <span class="xamt-ornament !h-12" aria-hidden="true" />
          <p class="xamt-kicker mongol-text">{{ t("Welcome back") }}</p>
          <p class="text-sm text-[var(--xamt-muted)] mongol-text leading-relaxed">
            {{ t("Sign in with your Mgl ID account.") }}
          </p>
        </div>
      </div>
    </aside>

    <section class="xamt-home-section">
      <header class="xamt-home-section__header">
        <div class="flex flex-row items-center gap-2">
          <h2 class="font-bold text-sm mongol-text">{{ t("Mgl ID") }}</h2>
        </div>
      </header>

      <div class="xamt-home-card">
        <p v-if="errorMessage" id="login-error" class="text-xs text-[var(--xamt-error)] mongol-text">
          {{ errorMessage }}
        </p>

        <p class="text-sm text-[var(--xamt-muted)] mongol-text leading-relaxed">
          {{ t("Sign in with your Mgl ID account.") }}
        </p>

        <button
          id="mgl-id-login"
          type="button"
          :disabled="loading"
          class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
          @click="handleLogin"
        >
          <span>{{ loading ? "…" : t("Continue with Mgl ID") }}</span>
        </button>
      </div>
    </section>
  </main>
</template>
