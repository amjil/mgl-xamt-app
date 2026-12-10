<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue"
import { MglIME } from "@/vendor/mgl-web-ime/mgl-web-ime.js"
import { imeProvider } from "@/utils/ime.js"
import { attachFieldEmojiTrigger, syncDesktopImeClass } from "@/utils/ime-emoji.js"
import {
  attachVirtualKeyboard,
  preferVirtualIme,
  suppressSystemKeyboard,
} from "@/utils/ime-keyboard.js"
import { usePreferencesStore } from "@/stores/usePreferencesStore"

const props = withDefaults(
  defineProps<{
    id?: string
    modelValue: string
    multiline?: boolean
    placeholder?: string
    disabled?: boolean
    inputClass?: string
  }>(),
  {
    id: undefined,
    multiline: false,
    placeholder: "",
    disabled: false,
    inputClass: "xamt-bot-input mongol-input",
  }
)

const emit = defineEmits<{
  "update:modelValue": [value: string]
  enter: []
}>()

const prefs = usePreferencesStore()
const elRef = ref<HTMLInputElement | HTMLTextAreaElement | null>(null)

let ime: InstanceType<typeof MglIME> | null = null
let detachKeyboard: (() => void) | null = null
let detachEmoji: (() => void) | null = null

function mountBuiltinIme() {
  const el = elRef.value
  if (!el || ime) return

  const virtual = preferVirtualIme()
  ime = new MglIME({
    target: el,
    profile: virtual ? "mobile" : "auto",
    keyboard: virtual ? "virtual" : "auto",
    provider: imeProvider(),
    mount: document.body,
  })

  if (ime.keyboardMode === "virtual") {
    suppressSystemKeyboard(el)
  }
  detachKeyboard = attachVirtualKeyboard(ime)
  detachEmoji = attachFieldEmojiTrigger(ime, el)
  syncDesktopImeClass(ime)
}

function unmountBuiltinIme() {
  detachEmoji?.()
  detachKeyboard?.()
  detachEmoji = null
  detachKeyboard = null

  if (ime && typeof ime.destroy === "function") {
    ime.destroy()
  }
  ime = null

  const el = elRef.value
  if (el) {
    el.removeAttribute("inputmode")
    el.removeAttribute("virtualkeyboardpolicy")
  }
}

function syncImeBinding() {
  if (prefs.imeMode === "builtin") {
    mountBuiltinIme()
  } else {
    unmountBuiltinIme()
  }
}

function onInput(event: Event) {
  const target = event.target as HTMLInputElement | HTMLTextAreaElement
  emit("update:modelValue", target.value)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key !== "Enter" || props.multiline) return
  const st = ime?.getState?.()
  if (st?.composition || (st?.candidates?.length ?? 0) > 0) return
  emit("enter")
}

watch(() => prefs.imeMode, syncImeBinding)
onMounted(syncImeBinding)
onBeforeUnmount(unmountBuiltinIme)
</script>

<template>
  <textarea
    v-if="multiline"
    :id="id"
    ref="elRef"
    :value="modelValue"
    :placeholder="placeholder"
    :disabled="disabled"
    :class="inputClass"
    autocomplete="off"
    @input="onInput"
  />
  <input
    v-else
    :id="id"
    ref="elRef"
    type="text"
    :value="modelValue"
    :placeholder="placeholder"
    :disabled="disabled"
    :class="inputClass"
    autocomplete="off"
    @input="onInput"
    @keydown="onKeydown"
  />
</template>
