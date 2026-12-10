/**
 * IndexedDB offline message queue using Bearer Token authentication.
 *
 * Keep DB_NAME, DB_VERSION, store names, and SYNC_TAG in sync with
 * `public/pwa/service-worker.js`.
 */
export const DB_NAME = "XamtOfflineDB"
export const DB_VERSION = 4
export const PENDING_STORE = "pending_messages"
export const META_STORE = "meta"
export const SYNC_TAG = "sync-messages"

const AUTH_TOKEN_KEY = "auth_token"
const CLAIM_LEASE_MS = 60_000

export interface QueuedMessagePayload {
  content_html: string
  content_json?: unknown
  content_type?: "rich_text" | "plain_text"
  reply_to_id?: string | null
}

export interface QueuedMessageRecord {
  id: string
  user_id: string
  channel_id: string
  payload: QueuedMessagePayload
  timestamp: number
  status?: "queued" | "sending"
  claimed_at?: number
}

export interface FlushResult {
  sent: number
  sentIds: string[]
  rejected: QueuedMessageRecord[]
  stalled: boolean
  unauthorized: boolean
}

let dbPromise: Promise<IDBDatabase> | null = null

export function initOfflineDb(): Promise<IDBDatabase> {
  if (dbPromise) return dbPromise

  dbPromise = new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION)

    req.onupgradeneeded = (e) => {
      const db = (e.target as IDBOpenDBRequest).result
      // Preserve existing queued messages across upgrades
      if (!db.objectStoreNames.contains(PENDING_STORE)) {
        db.createObjectStore(PENDING_STORE, { keyPath: "id" })
      }
      if (!db.objectStoreNames.contains(META_STORE)) {
        db.createObjectStore(META_STORE, { keyPath: "key" })
      }
    }

    req.onsuccess = (e) => {
      const db = (e.target as IDBOpenDBRequest).result
      db.onversionchange = () => {
        db.close()
        dbPromise = null
      }
      resolve(db)
    }

    req.onerror = (e) => {
      dbPromise = null
      reject((e.target as IDBOpenDBRequest).error)
    }
  })

  return dbPromise
}

/**
 * Mirrors the Bearer token into IndexedDB so the Service Worker can
 * authenticate Background Sync requests without localStorage access.
 */
export async function syncOfflineAuthToken(token: string | null): Promise<void> {
  const db = await initOfflineDb()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(META_STORE, "readwrite")
    const store = tx.objectStore(META_STORE)
    if (token) {
      store.put({ key: AUTH_TOKEN_KEY, value: token, updated_at: Date.now() })
    } else {
      store.delete(AUTH_TOKEN_KEY)
    }
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
}

export async function getOfflineAuthToken(): Promise<string | null> {
  const db = await initOfflineDb()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(META_STORE, "readonly")
    const req = tx.objectStore(META_STORE).get(AUTH_TOKEN_KEY)
    req.onsuccess = () => resolve((req.result?.value as string) || null)
    req.onerror = () => reject(req.error)
  })
}

export const OfflineStore = {
  async save(input: {
    id?: string
    user_id: string
    channel_id: string
    payload: QueuedMessagePayload
  }): Promise<QueuedMessageRecord> {
    const db = await initOfflineDb()
    const record: QueuedMessageRecord = {
      id: input.id || crypto.randomUUID(),
      user_id: input.user_id,
      channel_id: input.channel_id,
      payload: input.payload,
      timestamp: Date.now(),
      status: "queued",
    }

    return new Promise((resolve, reject) => {
      const tx = db.transaction(PENDING_STORE, "readwrite")
      tx.objectStore(PENDING_STORE).put(record)
      tx.oncomplete = () => resolve(record)
      tx.onerror = () => reject(tx.error)
    })
  },

  /**
   * Atomically claims the oldest unclaimed queued message.
   * Resolves only after `tx.oncomplete` so the page and Service Worker
   * cannot double-send the same row.
   */
  async claimNext(leaseMs = CLAIM_LEASE_MS): Promise<QueuedMessageRecord | null> {
    const db = await initOfflineDb()
    const now = Date.now()

    return new Promise((resolve, reject) => {
      const tx = db.transaction(PENDING_STORE, "readwrite")
      const store = tx.objectStore(PENDING_STORE)
      const req = store.openCursor()
      let claimed: QueuedMessageRecord | null = null

      req.onsuccess = (e) => {
        const cursor = (e.target as IDBRequest<IDBCursorWithValue | null>).result
        if (!cursor) return

        const value = cursor.value as QueuedMessageRecord
        const claimedAt = value.claimed_at || 0
        if (value.status === "sending" && now - claimedAt < leaseMs) {
          cursor.continue()
          return
        }

        claimed = { ...value, status: "sending", claimed_at: now }
        cursor.update(claimed)
      }

      req.onerror = () => reject(req.error)
      tx.oncomplete = () => resolve(claimed)
      tx.onerror = () => reject(tx.error)
      tx.onabort = () => reject(tx.error || new Error("claim transaction aborted"))
    })
  },

  async release(record: QueuedMessageRecord): Promise<void> {
    if (!record?.id) return
    const db = await initOfflineDb()
    const reset: QueuedMessageRecord = {
      id: record.id,
      user_id: record.user_id,
      channel_id: record.channel_id,
      payload: record.payload,
      timestamp: record.timestamp,
      status: "queued",
    }

    return new Promise((resolve, reject) => {
      const tx = db.transaction(PENDING_STORE, "readwrite")
      tx.objectStore(PENDING_STORE).put(reset)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  },

  async remove(id: string): Promise<void> {
    if (!id) return
    const db = await initOfflineDb()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(PENDING_STORE, "readwrite")
      tx.objectStore(PENDING_STORE).delete(id)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  },

  async clearAll(): Promise<void> {
    const db = await initOfflineDb()
    return new Promise((resolve, reject) => {
      const tx = db.transaction([PENDING_STORE, META_STORE], "readwrite")
      tx.objectStore(PENDING_STORE).clear()
      tx.objectStore(META_STORE).delete(AUTH_TOKEN_KEY)
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  },

  async listAll(): Promise<QueuedMessageRecord[]> {
    const db = await initOfflineDb()
    return new Promise((resolve, reject) => {
      const tx = db.transaction(PENDING_STORE, "readonly")
      const req = tx.objectStore(PENDING_STORE).getAll()
      req.onsuccess = () => {
        const rows = (req.result as QueuedMessageRecord[]) || []
        rows.sort((a, b) => a.timestamp - b.timestamp)
        resolve(rows)
      }
      req.onerror = () => reject(req.error)
    })
  },

  async listByChannel(channelId: string, userId?: string): Promise<QueuedMessageRecord[]> {
    const all = await this.listAll()
    return all.filter(
      (msg) =>
        String(msg.channel_id) === String(channelId) && (!userId || msg.user_id === userId)
    )
  },
}

export async function registerBackgroundSync(): Promise<boolean> {
  if (!("serviceWorker" in navigator) || !("SyncManager" in window)) return false
  try {
    const reg = await navigator.serviceWorker.ready
    await (
      reg as ServiceWorkerRegistration & { sync: { register: (tag: string) => Promise<void> } }
    ).sync.register(SYNC_TAG)
    return true
  } catch {
    return false
  }
}

export function shouldRetryStatus(status: number): boolean {
  return status === 408 || status === 429 || status >= 500
}

export async function postQueuedMessage(
  msg: QueuedMessageRecord,
  token: string
): Promise<Response> {
  const payload = msg.payload || { content_html: "" }

  return fetch(`/api/v1/channels/${encodeURIComponent(msg.channel_id)}/messages`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: `Bearer ${token}`,
      "X-Idempotency-Key": msg.id,
    },
    body: JSON.stringify({
      content_html: payload.content_html,
      content_json: payload.content_json,
      content_type: payload.content_type ?? "rich_text",
      reply_to_id: payload.reply_to_id ?? null,
    }),
  })
}

export async function flushPendingMessages(liveToken?: string | null): Promise<FlushResult> {
  const result: FlushResult = {
    sent: 0,
    sentIds: [],
    rejected: [],
    stalled: false,
    unauthorized: false,
  }

  const token = liveToken ?? (await getOfflineAuthToken())
  if (!token) {
    result.stalled = true
    result.unauthorized = true
    return result
  }

  for (;;) {
    const msg = await OfflineStore.claimNext()
    if (!msg) return result

    try {
      const resp = await postQueuedMessage(msg, token)

      if (resp.ok) {
        await OfflineStore.remove(msg.id)
        result.sent += 1
        result.sentIds.push(msg.id)
        continue
      }

      if (resp.status === 401) {
        // Keep the message queued until the user signs back in
        await OfflineStore.release(msg)
        result.stalled = true
        result.unauthorized = true
        return result
      }

      if (shouldRetryStatus(resp.status)) {
        await OfflineStore.release(msg)
        result.stalled = true
        return result
      }

      // Non-retryable 4xx (400/403/404/422): drop from queue and return draft to caller
      await OfflineStore.remove(msg.id)
      result.rejected.push(msg)
    } catch {
      await OfflineStore.release(msg)
      result.stalled = true
      return result
    }
  }
}
