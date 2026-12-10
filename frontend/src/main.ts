import { createApp } from "vue"
import { createPinia } from "pinia"
import App from "./App.vue"
import router from "./router"
import { i18n } from "./i18n"

import "./styles/vue-app.css"

import { initVisualViewport, install as installMongolianScroll } from "./vendor/mgl-common-ui/index.js"
import { trackImeKeyboard } from "./utils/viewport.js"

// Initialize viewport keyboard tracking and vertical-lr wheel scrolling once
initVisualViewport()
trackImeKeyboard()
installMongolianScroll({
  selector: [
    ".mn-surface",
    ".xamt-main-content",
    ".xamt-messages",
    ".xamt-rail__section",
    ".xamt-composer__editor",
    ".xamt-bot-modal-card",
  ].join(", "),
  keyboard: false,
  drag: false,
})

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.use(i18n)
app.mount("#app")
