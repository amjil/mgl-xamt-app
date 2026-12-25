import { ref } from "vue"
import {
  fetchSession,
  getLoginRedirectUrl,
  logoutSession,
  type SessionInfo,
  type UserProfile,
} from "../api/xamt"

export function useAuth() {
  const user = ref<UserProfile | null>(null)
  const loading = ref(true)

  let accessToken = ""
  let expiresAtMs = 0
  let inflightRefresh: Promise<string> | null = null

  async function init(): Promise<boolean> {
    loading.value = true
    try {
      let sess: SessionInfo | null = null
      try {
        sess = await fetchSession()
      } catch {
        await new Promise((r) => window.setTimeout(r, 600))
        sess = await fetchSession()
      }
      if (!sess) {
        user.value = null
        accessToken = ""
        expiresAtMs = 0
        return false
      }
      user.value = sess.user
      accessToken = sess.access_token
      expiresAtMs = Date.parse(sess.expires_at)
      return true
    } catch {
      user.value = null
      accessToken = ""
      expiresAtMs = 0
      return false
    } finally {
      loading.value = false
    }
  }

  async function getAccessToken(): Promise<string> {
    if (accessToken && Date.now() < expiresAtMs - 60_000) {
      return accessToken
    }
    if (!inflightRefresh) {
      inflightRefresh = fetchSession()
        .then((sess) => {
          if (!sess) {
            user.value = null
            accessToken = ""
            expiresAtMs = 0
            throw new Error("unauthenticated")
          }
          user.value = sess.user
          accessToken = sess.access_token
          expiresAtMs = Date.parse(sess.expires_at)
          return accessToken
        })
        .finally(() => {
          inflightRefresh = null
        })
    }
    return inflightRefresh
  }

  function login(): void {
    window.location.href = getLoginRedirectUrl(window.location.pathname + window.location.search)
  }

  async function logout(): Promise<void> {
    await logoutSession()
    user.value = null
    accessToken = ""
    expiresAtMs = 0
  }

  return {
    user,
    loading,
    init,
    getAccessToken,
    login,
    logout,
  }
}
