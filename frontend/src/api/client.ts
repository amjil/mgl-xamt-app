import { OfflineStore, syncOfflineAuthToken } from "@/utils/offline-store"

export interface ApiSuccess<T> {
  ok: true
  data: T
}

export interface ApiErrorBody {
  ok: false
  error: string
  details?: Record<string, string[]>
}

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    public readonly details?: Record<string, string[]>
  ) {
    super(code)
    this.name = "ApiError"
  }
}

const TOKEN_STORAGE_KEY = "xamt_api_token"

export function getStoredToken(): string | null {
  return localStorage.getItem(TOKEN_STORAGE_KEY)
}

export function setStoredToken(token: string | null): void {
  if (token) {
    localStorage.setItem(TOKEN_STORAGE_KEY, token)
    void syncOfflineAuthToken(token)
  } else {
    localStorage.removeItem(TOKEN_STORAGE_KEY)
    void syncOfflineAuthToken(null)
  }
}

/** Called only on explicit user logout to avoid leaking drafts across accounts */
export async function clearOfflineDataOnLogout(): Promise<void> {
  localStorage.removeItem(TOKEN_STORAGE_KEY)
  await OfflineStore.clearAll()
}

let onUnauthorizedHandler: (() => void) | null = null

export function setOnUnauthorized(handler: () => void): void {
  onUnauthorizedHandler = handler
}

export async function apiRequest<T>(
  path: string,
  options: {
    method?: "GET" | "POST" | "PATCH" | "PUT" | "DELETE"
    body?: unknown
    auth?: boolean
    signal?: AbortSignal
  } = {}
): Promise<T> {
  const { method = "GET", body, auth = true, signal } = options
  const headers: Record<string, string> = {
    Accept: "application/json",
  }

  if (body !== undefined) {
    headers["Content-Type"] = "application/json"
  }

  if (auth) {
    const token = getStoredToken()
    if (token) headers["Authorization"] = `Bearer ${token}`
  }

  const resp = await fetch(`/api/v1${path}`, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    signal,
  })

  if (resp.status === 401 && auth) {
    setStoredToken(null)
    onUnauthorizedHandler?.()
  }

  const json = (await resp.json().catch(() => ({ ok: false, error: "invalid_response" }))) as
    | ApiSuccess<T>
    | ApiErrorBody

  if (!resp.ok || !json.ok) {
    const err = json as ApiErrorBody
    throw new ApiError(resp.status, err.error || `http_${resp.status}`, err.details)
  }

  return json.data
}
