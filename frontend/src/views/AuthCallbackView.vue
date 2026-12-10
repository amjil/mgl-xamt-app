<script setup lang="ts">
import { onMounted, ref } from "vue"
import { useRoute, useRouter } from "vue-router"
import { useAuthStore } from "@/stores/useAuthStore"

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const errorMessage = ref<string | null>(null)

onMounted(async () => {
  const oauthError = String(route.query.error || "")
  if (oauthError) {
    errorMessage.value =
      String(route.query.error_description || "") || `Mgl ID login failed (${oauthError}).`
    return
  }

  // Phoenix SPA bridge: OIDC lands on /auth/mgl/callback, then bounces here with a Bearer token.
  const bridgeToken = String(route.query.token || "")
  if (bridgeToken) {
    try {
      await auth.acceptApiToken(bridgeToken)
      const returnTo = auth.consumeReturnTo()
      await router.replace(returnTo || { name: "home" })
    } catch (err) {
      errorMessage.value =
        err instanceof Error ? err.message : "Could not complete Mgl ID login."
    }
    return
  }

  // Direct SPA OIDC callback (custom-scheme / future registered SPA redirect_uri).
  const code = String(route.query.code || "")
  const state = String(route.query.state || "")

  if (!code || !state) {
    errorMessage.value = "Invalid Mgl ID login callback."
    return
  }

  try {
    await auth.completeMglCallback(code, state)
    const returnTo = auth.consumeReturnTo()
    await router.replace(returnTo || { name: "home" })
  } catch (err) {
    errorMessage.value =
      err instanceof Error ? err.message : "Could not complete Mgl ID login."
  }
})
</script>

<template>
  <main class="xamt-home-canvas">
    <section class="xamt-home-section">
      <div class="xamt-home-card items-center justify-center">
        <p v-if="errorMessage" class="text-sm text-[var(--xamt-error)] mongol-text">
          {{ errorMessage }}
        </p>
        <p v-else class="text-sm text-[var(--xamt-muted)] mongol-text">
          Mgl ID ᠪᠠᠲᠤᠯᠠᠵᠤ ᠪᠠᠢᠨ᠎ᠠ…
        </p>
        <router-link
          v-if="errorMessage"
          to="/login"
          class="xamt-btn xamt-btn--primary mongol-text"
        >
          Back to login
        </router-link>
      </div>
    </section>
  </main>
</template>
