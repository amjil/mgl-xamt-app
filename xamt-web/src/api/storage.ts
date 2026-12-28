import type { Attachment } from "@mgl-messaging"

const IS_HTTPS = typeof window !== "undefined" && window.location.protocol === "https:"
const DEFAULT_HOST = typeof window !== "undefined" ? window.location.hostname : "127.0.0.1"
const STORAGE_BASE = (
  import.meta.env.VITE_STORAGE_URL ||
  (IS_HTTPS ? "https://storage.amjil.net" : `http://${DEFAULT_HOST}:5000`)
).replace(/\/+$/, "")

export async function uploadChatAttachment(
  file: File,
  getToken: () => Promise<string>
): Promise<Attachment> {
  const token = await getToken()
  const isImage = ["image/jpeg", "image/png", "image/webp"].includes(file.type)
  const endpoint = isImage ? "/api/v1/images" : "/api/v1/files"

  const form = new FormData()
  if (isImage) {
    // Chat attachments stay private and are read via short-lived grant tokens.
    form.append("visibility", "private")
  }
  form.append("file", file, file.name)

  // Prefer same-origin /storage proxy in local Vite to avoid CORS preflight.
  const base = import.meta.env.DEV ? "/storage" : STORAGE_BASE
  const res = await fetch(`${base}${endpoint}`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
      "X-App-Name": "xamt",
    },
    body: form,
  })

  if (!res.ok) {
    const text = await res.text().catch(() => "")
    throw new Error(`Upload failed (HTTP ${res.status}): ${text || res.statusText}`)
  }

  const data = (await res.json()) as Record<string, unknown>
  return {
    storage_file_id: String(data.id),
    attachment_type: isImage ? "image" : "file",
    metadata: {
      original_name: file.name,
      mime_type: file.type || "application/octet-stream",
      file_size: file.size,
    },
  }
}
