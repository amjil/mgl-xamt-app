<script setup lang="ts">
import { onMounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { xamtApi, type AdminUserDetailDto } from "@/api/xamt"
import { useAuthStore } from "@/stores/useAuthStore"
import type { WsUser } from "@/ws/protocol"
import MglInput from "@/components/mgl/MglInput.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const { t } = useI18n()
const auth = useAuthStore()

const query = ref("")
const users = ref<WsUser[]>([])
const errorText = ref<string | null>(null)

const editingDetail = ref<AdminUserDetailDto | null>(null)
const editForm = ref({
  username: "",
  display_name: "",
  bio: "",
  global_role: "user",
})
const saving = ref(false)
let searchTimer: number | null = null

async function loadUsers(q = query.value) {
  errorText.value = null
  try {
    users.value = await xamtApi.listAdminUsers(q.trim())
  } catch (err) {
    errorText.value = err instanceof Error ? err.message : t("Unauthorized")
  }
}

async function handleRoleChange(user: WsUser, nextRole: string) {
  errorText.value = null
  try {
    const res = await xamtApi.updateAdminUser(user.id, { global_role: nextRole })
    const idx = users.value.findIndex((u) => u.id === user.id)
    if (idx !== -1) users.value[idx] = res.user
  } catch (err) {
    errorText.value = err instanceof Error ? err.message : t("Could not update role")
    await loadUsers()
  }
}

async function openEditModal(userId: string) {
  errorText.value = null
  const detail = await xamtApi.getAdminUser(userId)
  editingDetail.value = detail
  editForm.value = {
    username: detail.user.username,
    display_name: detail.user.display_name || "",
    bio: detail.bio || "",
    global_role: detail.user.global_role,
  }
}

async function handleSaveUser() {
  if (!editingDetail.value || saving.value) return
  saving.value = true
  errorText.value = null
  try {
    const res = await xamtApi.updateAdminUser(editingDetail.value.user.id, {
      username: editForm.value.username.trim(),
      display_name: editForm.value.display_name.trim(),
      bio: editForm.value.bio,
      global_role: editForm.value.global_role,
    })
    const idx = users.value.findIndex((u) => u.id === res.user.id)
    if (idx !== -1) users.value[idx] = res.user
    if (auth.user?.id === res.user.id) auth.user = res.user
    editingDetail.value = null
  } catch (err) {
    errorText.value = err instanceof Error ? err.message : t("Could not update user")
  } finally {
    saving.value = false
  }
}

function roleLabel(role: string): string {
  if (role === "admin") return t("Admin")
  if (role === "creator") return t("Creator")
  return t("Member")
}

watch(query, (q) => {
  if (searchTimer) window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => void loadUsers(q), 300)
})

onMounted(() => void loadUsers(""))
</script>

<template>
  <main id="admin-users-canvas" class="xamt-home-canvas">
    <aside class="xamt-home-section">
      <header class="xamt-home-section__header">
        <div class="flex flex-row items-center gap-2">
          <router-link :to="{ name: 'home' }" class="xamt-icon-btn" :title="t('Back')">←</router-link>
          <h1 class="font-bold text-base tracking-widest mongol-text">{{ t("Users") }}</h1>
        </div>
        <span id="admin-users-count" class="text-xs text-[var(--xamt-muted)] mongol-text">
          {{ t("accounts_count", { count: users.length }) }}
        </span>
      </header>

      <p v-if="errorText" class="text-xs text-[var(--xamt-error)] mongol-text">{{ errorText }}</p>
    </aside>

    <section class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-sm mongol-text">{{ t("Search users") }}</h2>
      </header>

      <div class="flex flex-col gap-3 h-full">
        <label class="xamt-bot-field">
          <span class="xamt-label mongol-text">{{ t("Keyword") }}</span>
          <MglInput
            id="admin-users-q"
            v-model="query"
            :placeholder="t('Username or nickname...')"
          />
        </label>

        <button
          v-if="query"
          type="button"
          class="xamt-btn h-full px-2 text-xs text-[var(--xamt-muted)] mongol-text"
          @click="query = ''"
        >
          {{ t("Clear") }}
        </button>
      </div>
    </section>

    <section class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-sm mongol-text">{{ t("Roster") }}</h2>
      </header>

      <div id="admin-users" class="flex flex-col gap-3 h-full">
        <div
          v-if="users.length === 0"
          class="xamt-user-strip justify-center text-xs text-[var(--xamt-muted)] px-4 mongol-text"
        >
          {{ query ? t("No matching users") : t("No users yet") }}
        </div>

        <div v-for="u in users" :key="u.id" :id="`admin-user-${u.id}`" class="xamt-user-strip">
          <div class="xamt-user-strip__avatar">
            <img
              v-if="u.avatar"
              :src="u.avatar"
              alt=""
              class="xamt-avatar xamt-avatar--img !w-9 !h-9"
            />
            <div v-else class="xamt-avatar !w-9 !h-9">
              {{ (u.display_name || u.username || "?").slice(0, 1) }}
            </div>
          </div>

          <div class="xamt-user-strip__cols">
            <div class="xamt-user-strip__main">
              <button
                type="button"
                class="flex flex-row items-center gap-2 text-start bg-transparent border-0 cursor-pointer"
                @click="openEditModal(u.id)"
              >
                <span class="font-bold text-base text-[var(--xamt-text)] mongol-text">
                  <UprightText :text="u.display_name || u.username" />
                </span>
                <span class="text-xs text-[var(--xamt-muted)] xamt-admin-user__username">
                  @{{ u.username }}
                </span>
              </button>

              <div class="flex flex-row items-center gap-2">
                <span v-if="u.is_bot" class="xamt-role-pill xamt-role-pill--bot">BOT</span>

                <span
                  v-else-if="u.id === auth.user?.id"
                  :class="[
                    'xamt-role-pill',
                    u.global_role === 'admin' && 'xamt-role-pill--admin',
                    u.global_role === 'creator' && 'xamt-role-pill--creator',
                    u.global_role === 'user' && 'xamt-role-pill--member',
                  ]"
                >
                  {{ roleLabel(u.global_role) }}
                </span>

                <select
                  v-else
                  :value="u.global_role"
                  :class="[
                    'xamt-role-pill cursor-pointer',
                    u.global_role === 'admin' && 'xamt-role-pill--admin',
                    u.global_role === 'creator' && 'xamt-role-pill--creator',
                    u.global_role === 'user' && 'xamt-role-pill--member',
                  ]"
                  @change="handleRoleChange(u, ($event.target as HTMLSelectElement).value)"
                >
                  <option value="user">{{ t("Member") }}</option>
                  <option value="creator">{{ t("Creator") }}</option>
                  <option value="admin">{{ t("Admin") }}</option>
                </select>
              </div>

              <button
                type="button"
                class="xamt-icon-btn mt-auto"
                :title="t('Edit user')"
                @click="openEditModal(u.id)"
              >
                ›
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>

    <div
      v-if="editingDetail"
      id="admin-edit-user-modal"
      class="xamt-modal"
      @keydown.esc="editingDetail = null"
    >
      <div class="xamt-modal-backdrop" @click="editingDetail = null" />
      <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10">
        <div class="xamt-bot-pane !flex-row justify-between items-center">
          <h2 class="text-lg font-bold tracking-wider mongol-text">{{ t("Edit user") }}</h2>
          <button type="button" class="xamt-icon-btn" @click="editingDetail = null">✕</button>
        </div>

        <form @submit.prevent="handleSaveUser">
          <div class="xamt-bot-pane">
            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">{{ t("Display name") }}</span>
              <MglInput v-model="editForm.display_name" />
            </label>

            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">{{ t("Username") }}</span>
              <input
                v-model="editForm.username"
                type="text"
                required
                class="xamt-bot-input xamt-input--latin"
                autocomplete="off"
                spellcheck="false"
              />
            </label>

            <label class="xamt-bot-field">
              <span class="xamt-label mongol-text">{{ t("Bio") }}</span>
              <MglInput
                v-model="editForm.bio"
                :multiline="true"
                input-class="xamt-bot-input mongol-input !w-14"
              />
            </label>

            <button
              type="submit"
              :disabled="saving"
              class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
            >
              {{ t("Save user") }}
            </button>
          </div>
        </form>

        <div class="xamt-bot-pane">
          <span class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">
            {{ t("Communities") }}
          </span>
          <div
            v-if="editingDetail.servers.length === 0"
            class="text-xs text-[var(--xamt-muted)] mongol-text"
          >
            {{ t("No communities yet") }}
          </div>
          <router-link
            v-for="srv in editingDetail.servers"
            :key="srv.id"
            :to="{ name: 'chat', params: { serverSlug: srv.slug } }"
            class="xamt-bot-strip justify-between"
            @click="editingDetail = null"
          >
            <span class="font-bold text-sm mongol-text">{{ srv.name }}</span>
            <span>→</span>
          </router-link>
        </div>
      </div>
    </div>
  </main>
</template>
