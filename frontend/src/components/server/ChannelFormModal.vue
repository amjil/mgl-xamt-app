<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { xamtApi, type ChannelDto } from "@/api/xamt"
import MglInput from "@/components/mgl/MglInput.vue"

const props = defineProps<{
  show: boolean
  serverId: string
  editingChannel: ChannelDto | null
}>()

const emit = defineEmits<{
  close: []
  saved: [channel: ChannelDto]
}>()

const { t } = useI18n()
const name = ref("")
const saving = ref(false)
const errorText = ref<string | null>(null)

const isEdit = computed(() => Boolean(props.editingChannel))

watch(
  () => [props.show, props.editingChannel] as const,
  ([open, channel]) => {
    if (!open) return
    name.value = channel?.name || ""
    errorText.value = null
  }
)

async function handleSubmit() {
  const trimmed = name.value.trim()
  if (!trimmed || saving.value) return

  saving.value = true
  errorText.value = null
  try {
    const channel = props.editingChannel
      ? await xamtApi.updateChannel(props.editingChannel.id, { name: trimmed })
      : await xamtApi.createChannel(props.serverId, trimmed)
    emit("saved", channel)
    emit("close")
  } catch (err) {
    errorText.value = err instanceof Error ? err.message : t("Could not save channel")
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div v-if="show" id="channel-form-modal" class="xamt-modal" @keydown.esc="emit('close')">
    <div class="xamt-modal-backdrop" @click="emit('close')" />

    <div class="xamt-bot-modal-card xamt-bot-modal-card--compact relative z-10">
      <div class="xamt-bot-pane !flex-row justify-between items-center">
        <h2 class="text-lg font-bold tracking-wider mongol-text">
          {{ isEdit ? t("Rename channel") : t("Create channel") }}
        </h2>
        <button type="button" class="xamt-icon-btn" :title="t('Close')" @click="emit('close')">
          ✕
        </button>
      </div>

      <form id="channel-sheet-form" @submit.prevent="handleSubmit">
        <div class="xamt-bot-pane">
          <label class="xamt-bot-field">
            <span class="xamt-label mongol-text">{{ t("Channel name") }}</span>
            <MglInput id="channel-name-input" v-model="name" @enter="handleSubmit" />
            <p v-if="errorText" class="text-xs text-[var(--xamt-error)] mongol-text">
              {{ errorText }}
            </p>
          </label>

          <div class="flex flex-row items-center gap-3 h-full">
            <button
              id="channel-form-submit"
              type="submit"
              :disabled="saving"
              class="xamt-btn xamt-btn--primary h-full px-3.5 font-bold text-xs mongol-text"
            >
              {{ isEdit ? t("Save") : t("Create") }}
            </button>
            <button
              type="button"
              class="xamt-btn h-full px-2.5 text-xs mongol-text"
              @click="emit('close')"
            >
              {{ t("Cancel") }}
            </button>
          </div>
        </div>
      </form>
    </div>
  </div>
</template>
