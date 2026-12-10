<script setup lang="ts">
import { ref, watch } from "vue"
import {
  xamtApi,
  type BotDeliveryEventDto,
  type BotInstallationDto,
  type ChannelDto,
} from "@/api/xamt"
import MglInput from "@/components/mgl/MglInput.vue"

const props = defineProps<{
  show: boolean
  serverId: string
  channels: ChannelDto[]
}>()

const emit = defineEmits<{
  close: []
}>()

const EVENT_OPTIONS = [
  { code: "message.created", label: "New channel message", scope: "channel.messages.read" },
  { code: "bot.mentioned", label: "Bot mentioned (@bot)", scope: "channel.messages.read" },
  { code: "interaction.responded", label: "Action button clicked", scope: "channel.messages.read" },
  { code: "reaction.added", label: "Reaction added", scope: "channel.messages.read" },
  { code: "message.updated", label: "Message edited", scope: "channel.messages.read" },
  { code: "message.deleted", label: "Message deleted", scope: "channel.messages.read" },
  { code: "member.joined", label: "Member joined", scope: "server.members.events" },
  { code: "member.left", label: "Member left", scope: "server.members.events" },
  { code: "channel.created", label: "Channel created", scope: "channel.messages.read" },
]

const SCOPE_OPTIONS = [
  { code: "channel.messages.read", label: "Read messages & reactions" },
  { code: "channel.messages.send", label: "Send & reply to messages" },
  { code: "channel.messages.manage", label: "Manage/delete others' messages" },
  { code: "server.members.events", label: "Member join/leave events" },
  { code: "server.members.read", label: "Read server member list" },
]

const installations = ref<BotInstallationDto[]>([])
const selected = ref<BotInstallationDto | null>(null)
const deliveries = ref<BotDeliveryEventDto[]>([])
const showCreateForm = ref(false)
const newlyIssuedToken = ref<string | null>(null)
const notice = ref<string | null>(null)
const saving = ref(false)

const createForm = ref({
  name: "",
  description: "",
  webhook_url: "",
  avatar_url: "",
})

const editForm = ref({
  status: "enabled" as "enabled" | "disabled",
  webhook_url: "",
  granted_scopes: [] as string[],
  subscribed_events: [] as string[],
  allowed_channel_ids: [] as string[],
})

function syncEditForm(inst: BotInstallationDto | null) {
  if (!inst) return
  editForm.value = {
    status: inst.status,
    webhook_url: inst.bot.webhook_url,
    granted_scopes: [...inst.granted_scopes],
    subscribed_events: [...inst.subscribed_events],
    allowed_channel_ids: [...inst.allowed_channel_ids],
  }
}

async function loadDeliveries(instId: string) {
  deliveries.value = await xamtApi.listBotDeliveries(props.serverId, instId)
}

async function loadBots(keepSelectedId?: string) {
  installations.value = await xamtApi.listBots(props.serverId)
  const next =
    (keepSelectedId && installations.value.find((i) => i.id === keepSelectedId)) ||
    installations.value[0] ||
    null
  selected.value = next
  showCreateForm.value = installations.value.length === 0
  syncEditForm(next)
  if (next) {
    await loadDeliveries(next.id)
  } else {
    deliveries.value = []
  }
}

async function selectInstallation(inst: BotInstallationDto) {
  selected.value = inst
  showCreateForm.value = false
  syncEditForm(inst)
  await loadDeliveries(inst.id)
}

async function handleCreateBot() {
  if (!createForm.value.name.trim() || !createForm.value.webhook_url.trim()) return
  saving.value = true
  notice.value = null
  try {
    const res = await xamtApi.createBot(props.serverId, {
      name: createForm.value.name.trim(),
      description: createForm.value.description.trim() || undefined,
      webhook_url: createForm.value.webhook_url.trim(),
      avatar_url: createForm.value.avatar_url.trim() || undefined,
    })
    newlyIssuedToken.value = res.raw_token
    createForm.value = { name: "", description: "", webhook_url: "", avatar_url: "" }
    await loadBots(res.installation.id)
  } finally {
    saving.value = false
  }
}

async function handleSaveConfig() {
  if (!selected.value) return
  saving.value = true
  notice.value = null
  try {
    const updated = await xamtApi.updateBotConfig(props.serverId, selected.value.id, {
      status: editForm.value.status,
      webhook_url: editForm.value.webhook_url.trim(),
      granted_scopes: editForm.value.granted_scopes,
      subscribed_events: editForm.value.subscribed_events,
      allowed_channel_ids: editForm.value.allowed_channel_ids,
    })
    await loadBots(updated.id)
    notice.value = "Configuration saved"
  } finally {
    saving.value = false
  }
}

async function handleRotateToken() {
  if (!selected.value) return
  const res = await xamtApi.rotateBotToken(props.serverId, selected.value.id)
  newlyIssuedToken.value = res.raw_token
  await loadBots(selected.value.id)
}

async function handleUninstall() {
  if (!selected.value) return
  await xamtApi.uninstallBot(props.serverId, selected.value.id)
  newlyIssuedToken.value = null
  await loadBots()
}

async function handleRetryDelivery(eventId: string) {
  await xamtApi.retryBotDelivery(props.serverId, eventId)
  if (selected.value) await loadDeliveries(selected.value.id)
}

watch(
  () => props.show,
  (open) => {
    if (open) {
      notice.value = null
      void loadBots(selected.value?.id)
    } else {
      newlyIssuedToken.value = null
    }
  }
)
</script>

<template>
  <div v-if="show" id="bot-manager-modal" class="xamt-modal" @keydown.esc="emit('close')">
    <div class="xamt-modal-backdrop" @click="emit('close')" />

    <div id="bot-manager-card" class="xamt-bot-modal-card relative z-10">
      <!-- Column 1: Header -->
      <div class="xamt-bot-pane !flex-row justify-between items-center">
        <h2 class="text-lg font-bold tracking-wider mongol-text">Bot Manager</h2>
        <button id="bot-manager-close" type="button" class="xamt-icon-btn" @click="emit('close')">
          ✕
        </button>
      </div>

      <!-- Column 2: Installed bots list -->
      <div class="xamt-bot-pane">
        <button
          id="bot-toggle-create"
          type="button"
          :class="['xamt-bot-strip font-bold justify-center gap-2', showCreateForm && 'is-active']"
          @click="showCreateForm = !showCreateForm"
        >
          <span class="mongol-text">
            {{ showCreateForm ? "Back to list" : "Register & Install Bot" }}
          </span>
        </button>

        <div
          v-for="inst in installations"
          :key="inst.id"
          :id="`bot-inst-${inst.id}`"
          :class="['xamt-bot-strip', selected?.id === inst.id && !showCreateForm && 'is-active']"
          @click="selectInstallation(inst)"
        >
          <span class="font-bold text-base mongol-text">{{ inst.bot.name }}</span>
          <span class="text-xs text-[var(--xamt-muted)] mongol-text">{{ inst.status }}</span>
        </div>
      </div>

      <!-- One-time API token banner -->
      <div
        v-if="newlyIssuedToken"
        id="bot-token-notice"
        class="xamt-bot-pane bg-amber-500/10 border border-amber-500/40 rounded-xl px-3 py-3"
      >
        <span class="font-bold text-amber-500 mongol-text">Copy this token now (shown once)</span>
        <div id="bot-raw-token" class="xamt-bot-code-strip text-amber-500 border-amber-500/30">
          {{ newlyIssuedToken }}
        </div>
        <button
          type="button"
          class="xamt-btn py-3 px-2 text-xs font-bold self-end mongol-text"
          @click="newlyIssuedToken = null"
        >
          Saved — dismiss
        </button>
      </div>

      <!-- View A: Register & install new bot -->
      <form v-if="showCreateForm" id="bot-create-form" @submit.prevent="handleCreateBot">
        <div class="xamt-bot-pane">
          <div class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">New Bot Details</div>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">Bot Name</span>
            <MglInput id="new-bot-name-input" v-model="createForm.name" placeholder="Bot name..." />
          </label>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">Description</span>
            <MglInput id="new-bot-desc-input" v-model="createForm.description" />
          </label>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">Webhook URL</span>
            <input
              id="new-bot-webhook-input"
              v-model="createForm.webhook_url"
              type="url"
              required
              placeholder="https://example.com/webhook"
              class="xamt-bot-input font-mono text-xs"
            />
          </label>

          <button
            id="bot-create-submit"
            type="submit"
            :disabled="saving"
            class="xamt-btn xamt-btn--primary h-full px-3 font-bold mongol-text"
          >
            Create & Install
          </button>
        </div>
      </form>

      <!-- View B: Edit selected bot installation -->
      <form v-else-if="selected" id="bot-config-form" @submit.prevent="handleSaveConfig">
        <!-- Sub-column 1: Status & credentials -->
        <div class="xamt-bot-pane">
          <span class="font-bold text-base text-[var(--xamt-accent)] mongol-text">
            {{ selected.bot.name }}
          </span>

          <p v-if="notice" id="bot-config-notice" class="text-xs text-emerald-500 mongol-text">
            {{ notice }}
          </p>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">Status</span>
            <select v-model="editForm.status" class="xamt-bot-input">
              <option value="enabled">Enabled</option>
              <option value="disabled">Disabled</option>
            </select>
          </label>

          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">Webhook URL</span>
            <input
              v-model="editForm.webhook_url"
              type="url"
              required
              class="xamt-bot-input font-mono text-xs"
            />
          </label>

          <div class="xamt-bot-field">
            <span class="xamt-label mongol-text">Signing Secret</span>
            <div class="xamt-bot-code-strip">{{ selected.bot.signing_secret }}</div>
          </div>

          <div class="flex flex-row items-center gap-2">
            <button
              id="bot-rotate-token"
              type="button"
              class="xamt-btn text-amber-500 border-amber-500/40 py-2.5 px-2 text-xs font-bold mongol-text"
              @click="handleRotateToken"
            >
              Rotate Token
            </button>
            <button
              id="bot-uninstall"
              type="button"
              class="xamt-btn text-[var(--xamt-error)] border-[var(--xamt-error)]/40 py-2.5 px-2 text-xs font-bold mongol-text"
              @click="handleUninstall"
            >
              Uninstall
            </button>
          </div>
        </div>

        <!-- Sub-column 2: Event subscriptions -->
        <div class="xamt-bot-pane">
          <div class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">Event Subscriptions</div>
          <label v-for="ev in EVENT_OPTIONS" :key="ev.code" class="xamt-bot-vcheck">
            <input v-model="editForm.subscribed_events" type="checkbox" :value="ev.code" />
            <span class="font-bold text-sm mongol-text">{{ ev.label }} ({{ ev.code }})</span>
          </label>
        </div>

        <!-- Sub-column 3: Granted scopes -->
        <div class="xamt-bot-pane">
          <div class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">Granted Scopes</div>
          <label v-for="sc in SCOPE_OPTIONS" :key="sc.code" class="xamt-bot-vcheck">
            <input v-model="editForm.granted_scopes" type="checkbox" :value="sc.code" />
            <span class="font-bold text-sm mongol-text">{{ sc.label }}</span>
          </label>
        </div>

        <!-- Sub-column 4: Allowed channels & Save -->
        <div class="xamt-bot-pane">
          <div class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">
            Allowed Channels (none = all)
          </div>
          <label v-for="ch in channels" :key="ch.id" class="xamt-bot-vcheck">
            <input v-model="editForm.allowed_channel_ids" type="checkbox" :value="ch.id" />
            <span class="font-bold text-sm mongol-text">#{{ ch.name }}</span>
          </label>

          <button
            id="bot-save-config"
            type="submit"
            :disabled="saving"
            class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold ml-2 mongol-text"
          >
            Save Config
          </button>
        </div>

        <!-- Sub-column 5: Recent webhook deliveries -->
        <div class="xamt-bot-pane">
          <div class="flex flex-row items-center justify-between h-full">
            <span class="font-bold text-sm text-[var(--xamt-accent)] mongol-text">Recent Deliveries</span>
            <button
              id="refresh-bot-deliveries"
              type="button"
              class="xamt-icon-btn"
              @click="selected && loadDeliveries(selected.id)"
            >
              ↻
            </button>
          </div>

          <div
            v-if="deliveries.length === 0"
            class="text-xs text-[var(--xamt-muted)] px-2 mongol-text"
          >
            No webhook deliveries yet
          </div>

          <div
            v-for="ev in deliveries"
            :key="ev.id"
            :id="`bot-delivery-${ev.id}`"
            class="xamt-bot-strip justify-between gap-2"
          >
            <div class="flex flex-row items-center gap-2">
              <span class="font-mono text-xs font-bold">{{ ev.event_type }}</span>
              <span class="font-mono text-[11px] text-[var(--xamt-muted)]">{{ ev.status }}</span>
              <span v-if="ev.execution_result.http_status" class="font-mono text-[11px]">
                HTTP {{ ev.execution_result.http_status }}
              </span>
            </div>

            <button
              v-if="ev.status === 'failed' || ev.status === 'dead'"
              :id="`retry-delivery-${ev.id}`"
              type="button"
              class="xamt-btn py-2 px-1.5 text-xs font-bold text-amber-500 border-amber-500/40 mongol-text"
              @click="handleRetryDelivery(ev.id)"
            >
              Retry
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
</template>
