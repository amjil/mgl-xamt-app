/**
 * Converts Phoenix Gettext `.po` catalogs under `../priv/gettext`
 * into `vue-i18n` JSON files under `src/locales/`.
 *
 * Converts Elixir interpolation `%{name}` -> vue-i18n `{name}`.
 */
import fs from "node:fs"
import path from "node:path"

const GETTEXT_DIR = path.resolve("../priv/gettext")
const OUT_DIR = path.resolve("src/locales")

function unescapePo(str) {
  return str
    .replace(/\\n/g, "\n")
    .replace(/\\t/g, "\t")
    .replace(/\\"/g, '"')
    .replace(/\\\\/g, "\\")
}

function toVueInterpolation(str) {
  return str.replace(/%\{([a-zA-Z0-9_]+)\}/g, "{$1}")
}

function parsePo(content) {
  const catalog = {}
  let currentKey = null
  let currentVal = null
  let mode = null

  const flush = () => {
    if (currentKey && currentVal) {
      catalog[toVueInterpolation(currentKey)] = toVueInterpolation(currentVal)
    }
    currentKey = null
    currentVal = null
    mode = null
  }

  for (const rawLine of content.split(/\r?\n/)) {
    const line = rawLine.trim()
    if (!line || line.startsWith("#")) {
      if (!line) flush()
      continue
    }

    const idMatch = line.match(/^msgid\s+"(.*)"$/)
    if (idMatch) {
      flush()
      currentKey = unescapePo(idMatch[1])
      mode = "id"
      continue
    }

    const strMatch = line.match(/^msgstr\s+"(.*)"$/)
    if (strMatch) {
      currentVal = unescapePo(strMatch[1])
      mode = "str"
      continue
    }

    const contMatch = line.match(/^"(.*)"$/)
    if (contMatch) {
      const part = unescapePo(contMatch[1])
      if (mode === "id") currentKey = (currentKey || "") + part
      else if (mode === "str") currentVal = (currentVal || "") + part
    }
  }
  flush()
  return catalog
}

fs.mkdirSync(OUT_DIR, { recursive: true })

if (!fs.existsSync(GETTEXT_DIR)) {
  console.warn(`Gettext directory not found at ${GETTEXT_DIR}`)
  process.exit(0)
}

for (const locale of fs.readdirSync(GETTEXT_DIR)) {
  const poPath = path.join(GETTEXT_DIR, locale, "LC_MESSAGES", "default.po")
  if (!fs.existsSync(poPath)) continue

  const messages = parsePo(fs.readFileSync(poPath, "utf8"))
  const outFile = path.join(OUT_DIR, `${locale}.json`)
  fs.writeFileSync(outFile, JSON.stringify(messages, null, 2) + "\n", "utf8")
  console.log(`Synced ${Object.keys(messages).length} keys -> ${path.relative(".", outFile)}`)
}
