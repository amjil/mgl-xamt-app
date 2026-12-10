import { defineStore } from "pinia"
import { ref, computed } from "vue"
import { xamtApi } from "@/api/xamt"
import {
  clearOfflineDataOnLogout,
  getStoredToken,
  setStoredToken,
  setOnUnauthorized,
} from "@/api/client"
import { syncOfflineAuthToken } from "@/utils/offline-store"
import { useRealtimeStore } from "@/stores/useRealtimeStore"
import type { WsUser } from "@/ws/protocol"

const RETURN_TO_KEY = "xamt_return_to"

export const useAuthStore = defineStore("auth", () => {
  const user = ref<WsUser | null>(null)
  const initialized = ref(false)

  const isAuthenticated = computed(() => Boolean(user.value && getStoredToken()))

  function resolveWsUrl(): string {
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:"
    return `${proto}//${window.location.host}/api/v1/ws`
  }

  function connectRealtime() {
    const realtime = useRealtimeStore()
    realtime.init(resolveWsUrl(), getStoredToken, () => {
      clearSession()
      window.location.assign("/login")
    })
  }

  async function bootstrap(): Promise<void> {
    if (initialized.value) return
    setOnUnauthorized(() => clearSession())

    const token = getStoredToken()
    if (!token) {
      initialized.value = true
      return
    }

    try {
      const res = await xamtApi.me()
      user.value = res.user
      void syncOfflineAuthToken(token)
      connectRealtime()
    } catch {
      clearSession()
    } finally {
      initialized.value = true
    }
  }

  async function startMglLogin(returnTo?: string): Promise<void> {
    if (returnTo) {
      sessionStorage.setItem(RETURN_TO_KEY, returnTo)
    } else {
      sessionStorage.removeItem(RETURN_TO_KEY)
    }

    // Prefer the Tailscale/LAN host that is allow-listed with Phoenix + Mgl ID.
    // Avoid 127.0.0.1 — use http://100.64.0.8:5173 when developing the SPA.
    const redirectUri = "http://100.64.0.8:5173/auth/callback"
    const { url } = await xamtApi.getMglLoginUrl(redirectUri)
    window.location.assign(url)
  }

  function consumeReturnTo(): string | null {
    const value = sessionStorage.getItem(RETURN_TO_KEY)
    sessionStorage.removeItem(RETURN_TO_KEY)
    return value
  }

  async function completeMglCallback(code: string, state: string): Promise<void> {
    const { token, user: loggedInUser } = await xamtApi.exchangeMglCallback(code, state)
    setStoredToken(token)
    user.value = loggedInUser
    initialized.value = true
    connectRealtime()
  }

  /** Phoenix SPA bridge returns a Bearer token on /auth/callback?token=... */
  async function acceptApiToken(token: string): Promise<void> {
    setStoredToken(token)
    const res = await xamtApi.me()
    user.value = res.user
    initialized.value = true
    void syncOfflineAuthToken(token)
    connectRealtime()
  }

  async function logout(): Promise<void> {
    try {
      if (getStoredToken()) await xamtApi.logout()
    } finally {
      await clearOfflineDataOnLogout()
      user.value = null
      useRealtimeStore().disconnect()
    }
  }

  async function logoutAll(): Promise<void> {
    try {
      if (getStoredToken()) await xamtApi.logoutAll()
    } finally {
      await clearOfflineDataOnLogout()
      user.value = null
      useRealtimeStore().disconnect()
    }
  }

  function clearSession(): void {
    setStoredToken(null)
    user.value = null
    useRealtimeStore().disconnect()
  }

  return {
    user,
    initialized,
    isAuthenticated,
    bootstrap,
    startMglLogin,
    consumeReturnTo,
    completeMglCallback,
    acceptApiToken,
    logout,
    logoutAll,
    clearSession,
  }
})
