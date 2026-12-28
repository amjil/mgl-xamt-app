import { createApp } from "vue"
import "mgl-common-ui/mgl-common-ui.css"
import "mgl-web-ime/mgl-web-ime.css"
import "@mgl-messaging/voice/voice.css"
import "./styles/theme.css"

import { initVisualViewport, install as installMongolianUI } from "mgl-common-ui"
import App from "./App.vue"

initVisualViewport()
installMongolianUI({
  // Only the message timeline is a reading surface. Composer is contenteditable
  // and must not receive page-turn / drag bindings that steal keystrokes.
  selector: ".xamt-timeline.mn-surface",
  wheel: true,
  keyboard: true,
  drag: true,
  historySwipe: false,
})

createApp(App).mount("#app")
