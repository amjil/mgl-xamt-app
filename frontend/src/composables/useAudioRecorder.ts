import { onBeforeUnmount, ref } from "vue"
import { uploadFile } from "@/api/xamt"

const MIME_CANDIDATES = [
  "audio/webm;codecs=opus",
  "audio/webm",
  "audio/mp4",
  "audio/mp4;codecs=mp4a.40.2",
  "audio/aac",
  "audio/ogg;codecs=opus",
]

function pickMimeType(): string {
  if (typeof window.MediaRecorder === "undefined" || !MediaRecorder.isTypeSupported) return ""
  return MIME_CANDIDATES.find((t) => MediaRecorder.isTypeSupported(t)) || ""
}

function extensionFor(mime: string): string {
  if (mime.includes("mp4") || mime.includes("aac")) return "mp4"
  if (mime.includes("mpeg") || mime.includes("mp3")) return "mp3"
  if (mime.includes("ogg")) return "ogg"
  if (mime.includes("wav")) return "wav"
  return "webm"
}

export function useAudioRecorder(maxSeconds = 60) {
  const state = ref<"idle" | "recording" | "review" | "uploading">("idle")
  const remainingSeconds = ref(maxSeconds)
  const recordedSeconds = ref(1)
  const previewUrl = ref<string | null>(null)
  const errorMessage = ref<string | null>(null)

  let recorder: MediaRecorder | null = null
  let mediaStream: MediaStream | null = null
  let chunks: Blob[] = []
  let pendingFile: File | null = null
  let timerId: number | null = null
  let deadlineAt = 0

  function clearTimer() {
    if (timerId !== null) {
      window.clearInterval(timerId)
      timerId = null
    }
  }

  function revokePreview() {
    if (previewUrl.value) {
      URL.revokeObjectURL(previewUrl.value)
      previewUrl.value = null
    }
  }

  function stopTracks() {
    mediaStream?.getTracks().forEach((t) => t.stop())
    mediaStream = null
  }

  async function start() {
    errorMessage.value = null
    if (!navigator.mediaDevices?.getUserMedia) {
      errorMessage.value =
        window.isSecureContext === false
          ? "Voice recording requires HTTPS."
          : "Voice recording is not supported in this browser."
      return
    }

    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
        video: false,
      })
      mediaStream = stream

      const mimeType = pickMimeType()
      recorder = mimeType ? new MediaRecorder(stream, { mimeType }) : new MediaRecorder(stream)
      chunks = []

      recorder.ondataavailable = (e) => {
        if (e.data && e.data.size > 0) chunks.push(e.data)
      }

      recorder.onstop = () => {
        stopTracks()
        const type = (recorder?.mimeType || chunks[0]?.type || "audio/webm").split(";")[0]
        const blob = new Blob(chunks, { type })
        chunks = []
        recorder = null

        if (blob.size === 0) {
          errorMessage.value = "Recording was empty."
          reset()
          return
        }

        const ext = extensionFor(type)
        pendingFile = new File([blob], `voice_${Date.now()}.${ext}`, { type })
        revokePreview()
        previewUrl.value = URL.createObjectURL(blob)
        state.value = "review"
      }

      recorder.start()
      deadlineAt = Date.now() + maxSeconds * 1000
      remainingSeconds.value = maxSeconds
      state.value = "recording"

      clearTimer()
      timerId = window.setInterval(() => {
        const rem = Math.max(0, (deadlineAt - Date.now()) / 1000)
        remainingSeconds.value = Math.ceil(rem)
        if (rem <= 0) stop()
      }, 200)
    } catch {
      errorMessage.value = "Microphone permission denied or unavailable."
      reset()
    }
  }

  function stop() {
    if (state.value !== "recording") return
    clearTimer()
    const rem = Math.max(0, (deadlineAt - Date.now()) / 1000)
    recordedSeconds.value = Math.max(1, Math.min(maxSeconds, Math.round(maxSeconds - rem)))
    if (recorder && recorder.state !== "inactive") {
      recorder.stop()
    }
  }

  function discard() {
    clearTimer()
    if (recorder && recorder.state !== "inactive") {
      recorder.onstop = () => stopTracks()
      recorder.stop()
    } else {
      stopTracks()
    }
    reset()
  }

  async function upload(serverId: string): Promise<{ url: string; duration: number } | null> {
    if (!pendingFile || state.value !== "review") return null
    state.value = "uploading"
    errorMessage.value = null
    try {
      const res = await uploadFile<{ url: string }>(pendingFile, "audio", serverId)
      const duration = recordedSeconds.value
      reset()
      return { url: res.url, duration }
    } catch {
      errorMessage.value = "Could not upload voice message."
      state.value = "review"
      return null
    }
  }

  function reset() {
    clearTimer()
    revokePreview()
    pendingFile = null
    remainingSeconds.value = maxSeconds
    state.value = "idle"
  }

  onBeforeUnmount(discard)

  return {
    state,
    remainingSeconds,
    recordedSeconds,
    previewUrl,
    errorMessage,
    start,
    stop,
    discard,
    upload,
  }
}
