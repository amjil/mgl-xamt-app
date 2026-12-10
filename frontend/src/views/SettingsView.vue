<script setup lang="ts">
import { onMounted, ref } from "vue"
import { useRouter } from "vue-router"
import { uploadFile, xamtApi } from "@/api/xamt"
import { useAuthStore } from "@/stores/useAuthStore"
import { usePreferencesStore, type XamtTheme } from "@/stores/usePreferencesStore"
import MglInput from "@/components/mgl/MglInput.vue"

const STATUS_PRESETS = [
  { emoji: "💼", text: "Working" },
  { emoji: "🔥", text: "Busy" },
  { emoji: "🏖️", text: "On vacation" },
  { emoji: "📅", text: "In a meeting" },
  { emoji: "📚", text: "Studying" },
]

const themes: XamtTheme[] = ["steppe-light", "night-sky", "crimson-felt", "jade-meadow"]

const router = useRouter()
const auth = useAuthStore()
const prefs = usePreferencesStore()

const displayName = ref("")
const bio = ref("")
const statusEmoji = ref("")
const statusText = ref("")
const mglIdentity = ref<{ provider_username: string | null; subject: string } | null>(null)

const avatarInputRef = ref<HTMLInputElement | null>(null)
const uploadingAvatar = ref(false)
const saving = ref(false)
const feedback = ref<{ kind: "info" | "error"; text: string } | null>(null)

async function loadSettings() {
  const data = await xamtApi.me()
  auth.user = data.user
  displayName.value = data.user.display_name || ""
  bio.value = data.bio || ""
  statusEmoji.value = data.user.status_emoji || ""
  statusText.value = data.user.status_text || ""
  mglIdentity.value = data.mgl_identity as {
    provider_username: string | null
    subject: string
  } | null
}

async function onAvatarChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ""
  if (!file) return

  uploadingAvatar.value = true
  feedback.value = null
  try {
    const { url } = await uploadFile<{ url: string }>(file, "avatar")
    const updated = await xamtApi.updateProfile({ avatar: url })
    auth.user = updated.user
    feedback.value = { kind: "info", text: "Avatar updated." }
  } catch (err) {
    feedback.value = {
      kind: "error",
      text: err instanceof Error ? err.message : "Upload failed.",
    }
  } finally {
    uploadingAvatar.value = false
  }
}

async function removeAvatar() {
  feedback.value = null
  const updated = await xamtApi.updateProfile({ avatar: null })
  auth.user = updated.user
  feedback.value = { kind: "info", text: "Avatar removed." }
}

async function saveProfile() {
  saving.value = true
  feedback.value = null
  try {
    const updated = await xamtApi.updateProfile({
      display_name: displayName.value.trim(),
      bio: bio.value,
      status_emoji: statusEmoji.value.trim() || null,
      status_text: statusText.value.trim() || null,
    })
    auth.user = updated.user
    feedback.value = { kind: "info", text: "Profile updated successfully." }
  } catch (err) {
    feedback.value = {
      kind: "error",
      text: err instanceof Error ? err.message : "Save failed.",
    }
  } finally {
    saving.value = false
  }
}

function applyPreset(preset: { emoji: string; text: string }) {
  statusEmoji.value = preset.emoji
  statusText.value = preset.text
}

async function handleLogoutAll() {
  if (!window.confirm("Log out from all devices immediately?")) return
  await auth.logoutAll()
  await router.replace({ name: "login" })
}

onMounted(() => {
  void loadSettings()
})
</script>

<template>
  <main id="settings-canvas" class="xamt-home-canvas">
    <aside class="xamt-home-section">
      <header class="xamt-home-section__header">
        <div class="flex flex-row items-center gap-2">
          <router-link to="/" class="xamt-icon-btn" title="Back">←</router-link>
          <h1 class="font-bold text-base tracking-widest mongol-text">Account & Security</h1>
        </div>

        <div class="flex flex-row items-center gap-2">
          <router-link
            v-if="auth.user?.global_role === 'admin'"
            :to="{ name: 'admin-users' }"
            class="xamt-btn py-2.5 px-2 text-xs font-bold mongol-text"
          >
            Users
          </router-link>
          <router-link
            v-if="auth.user"
            :to="{ name: 'profile', params: { username: auth.user.username } }"
            class="xamt-btn py-2.5 px-2 text-xs font-bold mongol-text"
          >
            Profile
          </router-link>
        </div>
      </header>

      <p
        v-if="feedback"
        :class="[
          'text-xs mongol-text',
          feedback.kind === 'error' ? 'text-[var(--xamt-error)]' : 'text-emerald-500',
        ]"
      >
        {{ feedback.text }}
      </p>

      <div class="xamt-home-card items-center">
        <div class="flex flex-row items-center gap-3 h-full">
          <div
            class="w-14 h-14 rounded-2xl bg-[var(--xamt-accent)]/15 text-[var(--xamt-accent)] flex items-center justify-center font-bold text-xl overflow-hidden border border-[var(--xamt-line)] shrink-0"
          >
            <img
              v-if="auth.user?.avatar"
              :src="auth.user.avatar"
              alt=""
              class="w-full h-full object-cover"
            />
            <span v-else>{{ (auth.user?.display_name || "?").slice(0, 1).toUpperCase() }}</span>
          </div>
          <span class="font-bold text-base mongol-text">{{ auth.user?.display_name }}</span>
          <span class="text-xs text-[var(--xamt-muted)]">@{{ auth.user?.username }}</span>
        </div>

        <input
          ref="avatarInputRef"
          type="file"
          accept="image/png,image/jpeg,image/gif,image/webp"
          class="hidden"
          @change="onAvatarChange"
        />

        <div class="flex flex-col gap-2.5 h-full">
          <button
            type="button"
            :disabled="uploadingAvatar"
            class="xamt-btn py-3 px-2 text-xs font-bold h-full mongol-text"
            @click="avatarInputRef?.click()"
          >
            {{ uploadingAvatar ? "Uploading…" : "Choose Avatar" }}
          </button>

          <button
            v-if="auth.user?.avatar"
            type="button"
            class="xamt-btn py-3 px-2 text-xs font-bold text-[var(--xamt-error)] h-full mongol-text"
            @click="removeAvatar"
          >
            Remove Avatar
          </button>
        </div>
      </div>
    </aside>

    <section class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-sm mongol-text">Profile & Status</h2>
      </header>

      <form id="settings-profile-form" class="xamt-home-card" @submit.prevent="saveProfile">
        <label class="xamt-bot-field">
          <span class="xamt-label mongol-text">Display name</span>
          <MglInput v-model="displayName" placeholder="Display name" />
        </label>

        <label class="xamt-bot-field">
          <span class="xamt-label mongol-text">Bio</span>
          <MglInput
            v-model="bio"
            :multiline="true"
            placeholder="Write something about yourself..."
            input-class="xamt-bot-input mongol-input !w-14"
          />
        </label>

        <label class="xamt-bot-field">
          <span class="xamt-label mongol-text">Status emoji</span>
          <input
            v-model="statusEmoji"
            type="text"
            maxlength="10"
            placeholder="💼"
            class="xamt-input xamt-status-picker__emoji"
          />
        </label>

        <label class="xamt-bot-field">
          <span class="xamt-label mongol-text">Status text</span>
          <MglInput v-model="statusText" placeholder="Say something..." />
        </label>

        <div class="flex flex-col gap-2 h-full">
          <button
            v-for="preset in STATUS_PRESETS"
            :key="preset.text"
            type="button"
            class="xamt-bot-strip justify-start gap-2"
            @click="applyPreset(preset)"
          >
            <span>{{ preset.emoji }}</span>
            <span class="text-xs mongol-text">{{ preset.text }}</span>
          </button>
        </div>

        <button
          id="settings-save-profile"
          type="submit"
          :disabled="saving"
          class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
        >
          {{ saving ? "Saving…" : "Save Profile" }}
        </button>
      </form>
    </section>

    <section class="xamt-home-section">
      <header class="xamt-home-section__header">
        <h2 class="font-bold text-sm mongol-text">Preferences & Identity</h2>
      </header>

      <div class="xamt-home-card justify-between">
        <div class="flex flex-col gap-3 h-full">
          <span class="text-xs font-bold text-[var(--xamt-accent)] mongol-text">Input Method</span>
          <button
            id="settings-ime-toggle"
            type="button"
            class="xamt-btn xamt-btn--soft py-3 px-2.5 text-xs font-bold mongol-text"
            @click="prefs.toggleImeMode()"
          >
            {{ prefs.imeMode === "builtin" ? "Built-in Mongolian IME" : "System Input Method" }}
          </button>
        </div>

        <div class="flex flex-col gap-3 h-full">
          <span class="text-xs font-bold text-[var(--xamt-accent)] mongol-text">Theme</span>
          <div class="xamt-theme-palette" role="group">
            <button
              v-for="t in themes"
              :key="t"
              type="button"
              :class="[
                'xamt-theme-swatch',
                t === 'steppe-light' && 'xamt-theme-swatch--steppe',
                t === 'night-sky' && 'xamt-theme-swatch--night',
                t === 'crimson-felt' && 'xamt-theme-swatch--crimson',
                t === 'jade-meadow' && 'xamt-theme-swatch--jade',
                prefs.theme === t && 'is-active',
              ]"
              @click="prefs.applyTheme(t)"
            />
          </div>
        </div>

        <div class="flex flex-col gap-2 h-full">
          <span class="text-xs font-bold text-[var(--xamt-accent)] mongol-text">Mgl ID</span>
          <p v-if="mglIdentity" class="text-xs text-[var(--xamt-muted)] mongol-text">
            Connected as {{ mglIdentity.provider_username || mglIdentity.subject }}
          </p>
          <p v-else class="text-xs text-[var(--xamt-muted)] mongol-text">Not connected</p>
        </div>

        <button
          id="settings-logout-all"
          type="button"
          class="xamt-btn py-3 px-2.5 text-xs font-bold text-[var(--xamt-error)] border-[var(--xamt-error)]/40 mongol-text"
          @click="handleLogoutAll"
        >
          Log out all devices
        </button>
      </div>
    </section>
  </main>
</template>
