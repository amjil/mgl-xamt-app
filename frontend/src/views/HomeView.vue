<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { useRouter } from "vue-router"
import { xamtApi, type ServerDto } from "@/api/xamt"
import { useAuthStore } from "@/stores/useAuthStore"
import { usePreferencesStore } from "@/stores/usePreferencesStore"
import MglInput from "@/components/mgl/MglInput.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const router = useRouter()
const auth = useAuthStore()
const prefs = usePreferencesStore()

const myServers = ref<ServerDto[]>([])
const publicServers = ref<ServerDto[]>([])
const searchQuery = ref("")
const flashError = ref<string | null>(null)

// Modals
const showJoinCode = ref(false)
const inviteCode = ref("")
const joiningCode = ref(false)

const showCreate = ref(false)
const creatingServer = ref(false)
const createForm = ref({
  name: "",
  slug: "",
  description: "",
  visibility: "private" as "private" | "public",
})

const canCreateServer = computed(() => {
  const role = auth.user?.global_role
  return role === "creator" || role === "admin"
})

let searchTimer: number | null = null

async function loadData() {
  const [mine, pub] = await Promise.all([
    xamtApi.listServers(),
    xamtApi.discoverServers(searchQuery.value),
  ])
  myServers.value = mine
  publicServers.value = pub
}

async function handleJoinPublic(serverId: string) {
  flashError.value = null
  try {
    const joined = await xamtApi.joinServer(serverId)
    await router.push({ name: "chat", params: { serverSlug: joined.slug } })
  } catch (err) {
    flashError.value = err instanceof Error ? err.message : "Could not join community"
  }
}

async function handleRedeemInvite() {
  const code = inviteCode.value.trim()
  if (!code || joiningCode.value) return
  joiningCode.value = true
  flashError.value = null
  try {
    const server = await xamtApi.redeemInvite(code)
    showJoinCode.value = false
    inviteCode.value = ""
    await router.push({ name: "chat", params: { serverSlug: server.slug } })
  } catch (err) {
    flashError.value = err instanceof Error ? err.message : "Invite is invalid or expired"
  } finally {
    joiningCode.value = false
  }
}

async function handleCreateServer() {
  if (!createForm.value.name.trim() || creatingServer.value) return
  creatingServer.value = true
  flashError.value = null
  try {
    const created = await xamtApi.createServer({
      name: createForm.value.name.trim(),
      slug: createForm.value.slug.trim() || undefined,
      description: createForm.value.description.trim() || undefined,
      visibility: createForm.value.visibility,
    })
    showCreate.value = false
    await router.push({ name: "chat", params: { serverSlug: created.slug } })
  } catch (err) {
    flashError.value = err instanceof Error ? err.message : "Could not create community"
  } finally {
    creatingServer.value = false
  }
}

async function handleLogout() {
  await auth.logout()
  await router.replace({ name: "login" })
}

watch(searchQuery, (q) => {
  if (searchTimer) window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(async () => {
    publicServers.value = await xamtApi.discoverServers(q)
  }, 250)
})

onMounted(() => {
  void loadData()
})
</script>

<template>
  <main id="home-canvas" class="xamt-home-canvas">
    <!-- Section 1: Joined servers -->
    <section id="home-my-servers" class="xamt-home-section">
      <header class="xamt-home-section__header">
        <div class="flex flex-row items-center gap-2">
          <h2 class="font-bold text-base mongol-text">Your servers</h2>
        </div>
        <span class="text-xs font-bold text-[var(--xamt-muted)]">{{ myServers.length }}</span>
      </header>

      <p v-if="flashError" id="home-error" class="text-xs text-[var(--xamt-error)] mongol-text">
        {{ flashError }}
      </p>

      <div class="flex flex-col gap-3 h-full">
        <router-link
          v-for="srv in myServers"
          :key="srv.id"
          :id="`my-server-${srv.slug}`"
          :to="{ name: 'chat', params: { serverSlug: srv.slug } }"
          class="xamt-home-card group"
        >
          <div class="flex flex-row items-center gap-3 h-full">
            <div
              class="w-9 h-9 rounded-xl bg-[var(--xamt-accent)]/15 text-[var(--xamt-accent)] flex items-center justify-center font-bold shrink-0"
            >
              {{ srv.name.slice(0, 1) || "?" }}
            </div>
            <span class="font-bold text-base text-[var(--xamt-text)] mongol-text">
              <UprightText :text="srv.name" />
            </span>
          </div>

          <p class="text-xs text-[var(--xamt-muted)] mongol-text">
            <UprightText :text="srv.description || 'Open channel scroll'" />
          </p>
        </router-link>

        <div
          v-if="myServers.length === 0"
          class="xamt-home-card justify-center items-center text-xs text-[var(--xamt-muted)] mongol-text"
        >
          No servers yet. Join a public community or enter an invite code.
        </div>
      </div>
    </section>

    <!-- Section 2: Create / Join / Preferences -->
    <section id="home-create-join" class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-base mongol-text">Create or join</h2>
      </header>

      <div class="flex flex-col gap-3 h-full">
        <button
          id="home-open-join-code"
          type="button"
          class="xamt-home-card items-center cursor-pointer text-start"
          @click="showJoinCode = true"
        >
          <span class="font-bold text-base text-[var(--xamt-text)] mongol-text">
            Join with invite code
          </span>
          <span class="xamt-btn xamt-btn--soft py-2.5 px-2 text-xs font-bold mongol-text">
            Join now
          </span>
        </button>

        <button
          v-if="canCreateServer"
          id="home-open-create"
          type="button"
          class="xamt-home-card items-center cursor-pointer text-start"
          @click="showCreate = true"
        >
          <span class="font-bold text-base text-[var(--xamt-text)] mongol-text">
            Create Mongolian community
          </span>
          <span class="xamt-btn xamt-btn--primary py-2.5 px-2 text-xs font-bold mongol-text">
            Create server
          </span>
        </button>

        <div class="xamt-home-card justify-between">
          <button
            id="home-toggle-ime"
            type="button"
            class="xamt-btn xamt-btn--soft py-2.5 px-2 text-xs font-bold mongol-text"
            @click="prefs.toggleImeMode()"
          >
            {{ prefs.imeMode === "builtin" ? "IME: Built-in" : "IME: System" }}
          </button>

          <button
            id="home-logout"
            type="button"
            class="xamt-btn py-2.5 px-2 text-xs font-bold text-[var(--xamt-error)] mongol-text"
            @click="handleLogout"
          >
            Log out
          </button>
        </div>
      </div>
    </section>

    <!-- Section 3: Discover public communities (vertical search input) -->
    <section id="discover-panel" class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-base mongol-text">Discover</h2>
      </header>

      <label class="xamt-bot-field">
        <span class="xamt-label mongol-text">Search communities</span>
        <MglInput
          id="public-server-search"
          v-model="searchQuery"
          placeholder="Filter by keyword..."
        />
      </label>

      <div class="flex flex-col gap-3 h-full">
        <div
          v-for="srv in publicServers"
          :key="srv.id"
          :id="`public-server-${srv.id}`"
          class="xamt-home-card"
        >
          <span class="font-bold text-base mongol-text">
            <UprightText :text="srv.name" />
          </span>
          <p class="text-xs text-[var(--xamt-muted)] mongol-text">
            <UprightText :text="srv.description || 'Join the public discussion'" />
          </p>
          <button
            :id="`join-public-${srv.id}`"
            type="button"
            class="xamt-btn xamt-btn--primary h-full px-2.5 text-xs font-bold mongol-text"
            @click="handleJoinPublic(srv.id)"
          >
            Join
          </button>
        </div>
      </div>
    </section>

    <!-- Modal 1: Join by invite code -->
    <div
      v-if="showJoinCode"
      id="join-code-modal"
      class="xamt-modal"
      @keydown.esc="showJoinCode = false"
    >
      <div class="xamt-modal-backdrop" @click="showJoinCode = false" />
      <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10">
        <div class="xamt-bot-pane !flex-row justify-between items-center">
          <h2 class="text-lg font-bold tracking-wider mongol-text">Join with invite code</h2>
          <button type="button" class="xamt-icon-btn" @click="showJoinCode = false">✕</button>
        </div>

        <form id="home-join-by-code-form" @submit.prevent="handleRedeemInvite">
          <div class="xamt-bot-pane">
            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">Invite code</span>
              <input
                id="home-invite-code-input"
                v-model="inviteCode"
                type="text"
                required
                class="xamt-bot-input xamt-input--latin"
                autocomplete="off"
                spellcheck="false"
              />
            </label>

            <div class="flex flex-row items-center gap-3 h-full">
              <button
                id="join-code-submit"
                type="submit"
                :disabled="joiningCode"
                class="xamt-btn xamt-btn--primary h-full px-3 font-bold text-xs mongol-text"
              >
                Join now
              </button>
              <button
                type="button"
                class="xamt-btn h-full px-2.5 text-xs mongol-text"
                @click="showJoinCode = false"
              >
                Cancel
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal 2: Create server -->
    <div
      v-if="showCreate"
      id="create-server-modal"
      class="xamt-modal"
      @keydown.esc="showCreate = false"
    >
      <div class="xamt-modal-backdrop" @click="showCreate = false" />
      <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10">
        <div class="xamt-bot-pane !flex-row justify-between items-center">
          <h2 class="text-lg font-bold tracking-wider mongol-text">Create community</h2>
          <button type="button" class="xamt-icon-btn" @click="showCreate = false">✕</button>
        </div>

        <form id="create-server-form" @submit.prevent="handleCreateServer">
          <div class="xamt-bot-pane">
            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">Name</span>
              <MglInput
                id="create-server-name"
                v-model="createForm.name"
                placeholder="Community name..."
              />
            </label>

            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">Slug</span>
              <input
                id="create-server-slug"
                v-model="createForm.slug"
                type="text"
                placeholder="my-server"
                class="xamt-bot-input xamt-input--latin"
                autocomplete="off"
                spellcheck="false"
              />
            </label>

            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">Description</span>
              <MglInput
                id="create-server-desc"
                v-model="createForm.description"
                :multiline="true"
                input-class="xamt-bot-input mongol-input !w-14"
              />
            </label>

            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">Visibility</span>
              <select
                id="create-server-visibility"
                v-model="createForm.visibility"
                class="xamt-bot-input"
              >
                <option value="private">Private</option>
                <option value="public">Public</option>
              </select>
            </label>

            <div class="flex flex-row items-center gap-3 h-full">
              <button
                id="create-server-submit"
                type="submit"
                :disabled="creatingServer"
                class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
              >
                Create server
              </button>
              <button
                type="button"
                class="xamt-btn h-full px-2.5 text-xs mongol-text"
                @click="showCreate = false"
              >
                Cancel
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  </main>
</template>
