<script setup lang="ts">
import { ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import {
  xamtApi,
  type InviteDto,
  type ServerDto,
  type ServerMemberDto,
} from "@/api/xamt"
import { copyText } from "@/utils/clipboard.js"
import { useAuthStore } from "@/stores/useAuthStore"
import MglInput from "@/components/mgl/MglInput.vue"
import UprightText from "@/components/mgl/UprightText.vue"

const props = defineProps<{
  show: boolean
  server: ServerDto
  canManageServer: boolean
  canKickMembers: boolean
}>()

const emit = defineEmits<{
  close: []
  updated: [server: ServerDto]
}>()

const { t } = useI18n()
const auth = useAuthStore()

const form = ref({
  name: "",
  slug: "",
  description: "",
  visibility: "private" as "private" | "public",
})

const invites = ref<InviteDto[]>([])
const members = ref<ServerMemberDto[]>([])
const saving = ref(false)
const copiedInviteId = ref<string | null>(null)
const notice = ref<string | null>(null)

async function loadData() {
  form.value = {
    name: props.server.name,
    slug: props.server.slug,
    description: props.server.description || "",
    visibility: props.server.visibility,
  }
  notice.value = null

  const tasks: Promise<unknown>[] = [
    xamtApi.listMembers(props.server.id, 100, 0).then((rows) => {
      members.value = rows
    }),
  ]
  if (props.canManageServer) {
    tasks.push(
      xamtApi.listInvites(props.server.id).then((rows) => {
        invites.value = rows
      })
    )
  }
  await Promise.all(tasks)
}

async function handleSaveServer() {
  if (!props.canManageServer || saving.value) return
  saving.value = true
  notice.value = null
  try {
    const updated = await xamtApi.updateServer(props.server.id, {
      name: form.value.name.trim(),
      slug: form.value.slug.trim(),
      description: form.value.description,
      visibility: form.value.visibility,
    })
    emit("updated", updated)
    notice.value = t("Server updated")
  } finally {
    saving.value = false
  }
}

async function handleCreateInvite() {
  const created = await xamtApi.createInvite(props.server.id)
  invites.value = [created, ...invites.value]
}

async function handleDeleteInvite(inviteId: string) {
  await xamtApi.deleteInvite(props.server.id, inviteId)
  invites.value = invites.value.filter((i) => i.id !== inviteId)
}

async function handleCopyInvite(invite: InviteDto) {
  const fullUrl = `${window.location.origin}/invite/${invite.code}`
  try {
    await copyText(fullUrl)
    copiedInviteId.value = invite.id
    window.setTimeout(() => {
      if (copiedInviteId.value === invite.id) copiedInviteId.value = null
    }, 2000)
  } catch {
    notice.value = t("Could not copy")
  }
}

async function handleToggleMemberRole(member: ServerMemberDto) {
  const nextRole = member.role === "admin" ? "member" : "admin"
  const updated = await xamtApi.changeMemberRole(props.server.id, member.user_id, nextRole)
  const idx = members.value.findIndex((m) => m.user_id === member.user_id)
  if (idx !== -1) members.value[idx] = updated
}

async function handleKickMember(member: ServerMemberDto) {
  if (!window.confirm(t("Remove this member?"))) return
  await xamtApi.kickMember(props.server.id, member.user_id)
  members.value = members.value.filter((m) => m.user_id !== member.user_id)
}

watch(
  () => props.show,
  (open) => {
    if (open) void loadData()
  }
)
</script>

<template>
  <div v-if="show" id="server-settings-modal" class="xamt-modal" @keydown.esc="emit('close')">
    <div class="xamt-modal-backdrop" @click="emit('close')" />

    <div id="server-settings-card" class="xamt-bot-modal-card relative z-10">
      <div class="xamt-bot-pane !flex-row justify-between items-center">
        <h2 class="text-lg font-bold tracking-wider mongol-text">{{ t("Server settings") }}</h2>
        <button type="button" class="xamt-icon-btn" :title="t('Close')" @click="emit('close')">
          ✕
        </button>
      </div>

      <form v-if="canManageServer" id="server-settings-form" @submit.prevent="handleSaveServer">
        <div class="xamt-bot-pane">
          <p v-if="notice" class="text-xs text-emerald-500 mongol-text">{{ notice }}</p>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">{{ t("Name") }}</span>
            <MglInput v-model="form.name" />
          </label>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">{{ t("Slug") }}</span>
            <input
              v-model="form.slug"
              type="text"
              class="xamt-bot-input xamt-input--latin"
              autocomplete="off"
              spellcheck="false"
            />
          </label>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">{{ t("Description") }}</span>
            <MglInput
              v-model="form.description"
              :multiline="true"
              input-class="xamt-bot-input mongol-input !w-14"
            />
          </label>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">{{ t("Visibility") }}</span>
            <select v-model="form.visibility" class="xamt-bot-input">
              <option value="private">{{ t("Private — invite only") }}</option>
              <option value="public">{{ t("Public — anyone can find and join") }}</option>
            </select>
          </label>

          <button
            id="server-settings-save"
            type="submit"
            :disabled="saving"
            class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
          >
            {{ t("Save") }}
          </button>
        </div>
      </form>

      <div v-if="canManageServer" class="xamt-bot-pane">
        <div class="flex flex-row items-center justify-between h-full">
          <span class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">
            {{ t("Invites") }}
          </span>
          <button
            id="create-invite"
            type="button"
            class="xamt-btn xamt-btn--soft py-2.5 px-2 text-xs font-bold"
            :aria-label="t('Create invite')"
            @click="handleCreateInvite"
          >
            +
          </button>
        </div>

        <ul class="xamt-invite-list h-full">
          <li v-for="inv in invites" :key="inv.id" class="xamt-invite h-full">
            <code>/invite/{{ inv.code }}</code>
            <span v-if="inv.max_uses" class="xamt-invite__uses">
              {{ inv.uses }}/{{ inv.max_uses }}
            </span>
            <button
              type="button"
              class="xamt-icon-btn"
              :title="copiedInviteId === inv.id ? t('Copied') : t('Copy invite link')"
              @click="handleCopyInvite(inv)"
            >
              {{ copiedInviteId === inv.id ? "✓" : "📋" }}
            </button>
            <button
              type="button"
              class="xamt-icon-btn text-[var(--xamt-error)]"
              :aria-label="t('Delete invite')"
              @click="handleDeleteInvite(inv.id)"
            >
              ✕
            </button>
          </li>
        </ul>
      </div>

      <div class="xamt-bot-pane">
        <span class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">
          {{ t("Members") }} ({{ members.length }})
        </span>

        <div v-for="m in members" :key="m.user_id" class="xamt-bot-strip justify-between gap-2">
          <div class="flex flex-row items-center gap-2">
            <span class="font-bold text-sm mongol-text">
              <UprightText :text="m.user?.display_name || m.user?.username || '?'" />
            </span>
            <span class="text-xs text-[var(--xamt-muted)]">{{ m.role }}</span>
          </div>

          <div
            v-if="m.role !== 'owner' && m.user_id !== auth.user?.id"
            class="flex flex-row items-center gap-1.5"
          >
            <button
              v-if="canManageServer"
              type="button"
              class="xamt-icon-btn"
              :title="m.role === 'admin' ? t('Demote to member') : t('Promote to admin')"
              @click="handleToggleMemberRole(m)"
            >
              {{ m.role === "admin" ? "↓" : "↑" }}
            </button>
            <button
              v-if="canKickMembers"
              type="button"
              class="xamt-icon-btn text-[var(--xamt-error)]"
              :title="t('Remove member')"
              @click="handleKickMember(m)"
            >
              ✕
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
