import { defineStore } from "pinia"
import { ref } from "vue"

export type XamtTheme = "steppe-light" | "night-sky" | "crimson-felt" | "jade-meadow"
export type ImeMode = "builtin" | "system"

const THEME_KEY = "xamt_theme"
const IME_MODE_KEY = "xamt_ime_mode"
const DARK_THEMES = new Set<XamtTheme>(["night-sky", "crimson-felt"])
const THEME_COLORS: Record<XamtTheme, string> = {
  "steppe-light": "#f7f4eb",
  "night-sky": "#0b101b",
  "crimson-felt": "#110d1b",
  "jade-meadow": "#f2f6f3",
}

export const usePreferencesStore = defineStore("preferences", () => {
  const theme = ref<XamtTheme>(loadTheme())
  const imeMode = ref<ImeMode>(loadImeMode())

  function applyTheme(next: XamtTheme) {
    theme.value = next
    const root = document.documentElement
    root.setAttribute("data-theme", next)
    root.classList.toggle("dark", DARK_THEMES.has(next))
    localStorage.setItem(THEME_KEY, next)

    const meta = document.querySelector("meta[name='theme-color']")
    if (meta) meta.setAttribute("content", THEME_COLORS[next])
  }

  function setImeMode(mode: ImeMode) {
    imeMode.value = mode
    localStorage.setItem(IME_MODE_KEY, mode)
  }

  function toggleImeMode() {
    setImeMode(imeMode.value === "builtin" ? "system" : "builtin")
  }

  // Apply persisted theme immediately on store creation
  applyTheme(theme.value)

  return {
    theme,
    imeMode,
    applyTheme,
    setImeMode,
    toggleImeMode,
  }
})

function loadTheme(): XamtTheme {
  const raw = localStorage.getItem(THEME_KEY)
  if (
    raw === "steppe-light" ||
    raw === "night-sky" ||
    raw === "crimson-felt" ||
    raw === "jade-meadow"
  ) {
    return raw
  }
  return "steppe-light"
}

function loadImeMode(): ImeMode {
  return localStorage.getItem(IME_MODE_KEY) === "system" ? "system" : "builtin"
}
