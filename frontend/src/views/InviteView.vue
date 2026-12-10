<script setup lang="ts">
import { onMounted, ref } from "vue"
import { useRoute, useRouter } from "vue-router"
import { xamtApi, type InvitePreviewDto } from "@/api/xamt"

const route = useRoute()
const router = useRouter()

const invite = ref<InvitePreviewDto | null>(null)
const loading = ref(true)
const accepting = ref(false)
const errorMessage = ref<string | null>(null)

async function loadInvite() {
  loading.value = true
  try {
    invite.value = await xamtApi.getInvite(String(route.params.code || ""))
  } catch {
    invite.value = null
  } finally {
    loading.value = false
  }
}

async function acceptInvite() {
  if (!invite.value || accepting.value) return
  accepting.value = true
  errorMessage.value = null
  try {
    const server = await xamtApi.redeemInvite(invite.value.code)
    await router.replace({ name: "chat", params: { serverSlug: server.slug } })
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "This invitation is no longer valid."
    if (invite.value) invite.value.usable = false
  } finally {
    accepting.value = false
  }
}

onMounted(() => {
  void loadInvite()
})
</script>

<template>
  <main id="invite-panel" class="xamt-home-canvas">
    <aside class="xamt-home-section">
      <div class="flex flex-row items-center gap-3 h-full py-1">
        <router-link to="/" class="xamt-icon-btn" title="Back">←</router-link>
        <span class="xamt-ornament !h-10" aria-hidden="true" />
        <p class="xamt-kicker mongol-text">Invitation</p>
      </div>
    </aside>

    <section class="xamt-home-section">
      <div v-if="loading" class="xamt-home-card items-center justify-center">
        <p class="text-sm text-[var(--xamt-muted)] mongol-text">Loading…</p>
      </div>

      <div v-else-if="invite && invite.usable" class="xamt-home-card items-center">
        <div class="flex flex-row items-center gap-3 h-full">
          <div
            class="w-12 h-12 rounded-2xl bg-[var(--xamt-accent)]/15 text-[var(--xamt-accent)] flex items-center justify-center font-bold text-lg shrink-0"
          >
            {{ invite.server.name.slice(0, 1) || "?" }}
          </div>
          <h1 class="text-xl font-bold mongol-text">{{ invite.server.name }}</h1>
          <span class="text-xs text-[var(--xamt-muted)] font-mono">/{{ invite.server.slug }}</span>
        </div>

        <p v-if="invite.server.description" class="text-sm text-[var(--xamt-muted)] mongol-text px-1">
          {{ invite.server.description }}
        </p>

        <p v-if="errorMessage" class="text-xs text-[var(--xamt-error)] mongol-text">
          {{ errorMessage }}
        </p>

        <button
          id="accept-invite"
          type="button"
          :disabled="accepting"
          class="xamt-btn xamt-btn--primary h-full px-4 font-bold mongol-text"
          @click="acceptInvite"
        >
          {{ accepting ? "Joining…" : "Join server" }}
        </button>
      </div>

      <div v-else id="invite-invalid" class="xamt-home-card justify-center items-center">
        <span class="xamt-ornament" aria-hidden="true" />
        <p class="text-sm text-[var(--xamt-muted)] mongol-text">
          This invitation is no longer valid.
        </p>
      </div>
    </section>
  </main>
</template>
