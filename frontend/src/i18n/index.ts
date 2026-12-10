import { createI18n } from "vue-i18n"

// Eagerly import generated catalogs (e.g. src/locales/mn.json, src/locales/en.json)
const localeModules = import.meta.glob("../locales/*.json", { eager: true }) as Record<
  string,
  { default: Record<string, string> }
>

const messages: Record<string, Record<string, string>> = {
  mn: {
    accounts_count: "{count} ᠳᠠᠩᠰᠠ",
  },
  en: {
    accounts_count: "{count} accounts",
  },
}

for (const [filePath, mod] of Object.entries(localeModules)) {
  const match = filePath.match(/\/([^/]+)\.json$/)
  if (!match) continue
  const locale = match[1]
  messages[locale] = { ...(messages[locale] || {}), ...(mod.default || {}) }
}

const LOCALE_KEY = "xamt_locale"
const initialLocale = localStorage.getItem(LOCALE_KEY) || "mn"

export const i18n = createI18n({
  legacy: false,
  locale: initialLocale,
  fallbackLocale: "en",
  missingWarn: false,
  fallbackWarn: false,
  messages,
})

export function setLocale(locale: string) {
  i18n.global.locale.value = locale
  localStorage.setItem(LOCALE_KEY, locale)
  document.documentElement.lang = locale === "mn" ? "mn-Mong" : locale
}
