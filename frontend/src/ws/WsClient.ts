import type { ClientFrame, ServerFrame, Topic, WsEventMap, WsEventType } from "./protocol"

export type ConnectionState = "disconnected" | "connecting" | "authenticating" | "connected"

export interface WsClientOptions {
  /** WebSocket endpoint URL, e.g. "wss://xamt.amjil.net/api/v1/ws" */
  url: string
  /** Returns the current Bearer token (`xamt_cli_...`), or null when logged out */
  getToken: () => string | null
  /** Fired when the server rejects or revokes the token (close codes 4001 / 4003) */
  onAuthError?: (code: number, reason: string) => void
  /** Fired on connection state transitions */
  onStateChange?: (state: ConnectionState) => void
  heartbeatIntervalMs?: number
  heartbeatTimeoutMs?: number
}

type EventListener<K extends WsEventType> = (data: WsEventMap[K], topic: string) => void

const AUTH_FATAL_CODES = new Set([4001, 4003])

export class WsClient {
  private ws: WebSocket | null = null
  private state: ConnectionState = "disconnected"
  private manuallyClosed = false
  private reconnectAttempts = 0
  private reconnectTimer: number | null = null
  private heartbeatTimer: number | null = null
  private pongTimer: number | null = null

  // Reference-counted topics so multiple Vue views/components can share subscriptions safely
  private subscriptions = new Map<Topic, number>()
  private listeners = new Map<WsEventType, Set<EventListener<any>>>()

  private readonly heartbeatIntervalMs: number
  private readonly heartbeatTimeoutMs: number

  constructor(private readonly options: WsClientOptions) {
    this.heartbeatIntervalMs = options.heartbeatIntervalMs ?? 25_000
    this.heartbeatTimeoutMs = options.heartbeatTimeoutMs ?? 10_000
    window.addEventListener("online", this.handleBrowserOnline)
  }

  connect(): void {
    const token = this.options.getToken()
    if (!token) return
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return
    }

    this.manuallyClosed = false
    this.clearReconnectTimer()
    this.setState("connecting")

    const ws = new WebSocket(this.options.url)
    this.ws = ws

    ws.onopen = () => {
      if (this.ws !== ws) return
      const liveToken = this.options.getToken()
      if (!liveToken) {
        this.disconnect()
        return
      }
      this.setState("authenticating")
      this.sendRaw({ op: "auth", token: liveToken })
    }

    ws.onmessage = (event) => {
      if (this.ws !== ws || typeof event.data !== "string") return
      this.handleMessage(event.data)
    }

    ws.onclose = (event) => {
      if (this.ws !== ws) return
      this.ws = null
      this.stopHeartbeat()
      this.setState("disconnected")

      if (AUTH_FATAL_CODES.has(event.code)) {
        this.manuallyClosed = true
        this.options.onAuthError?.(event.code, event.reason || "unauthorized")
        return
      }

      if (!this.manuallyClosed) {
        this.scheduleReconnect()
      }
    }

    ws.onerror = () => {
      // Browser always fires `onclose` after `onerror`; let `onclose` drive retry logic
    }
  }

  disconnect(): void {
    this.manuallyClosed = true
    this.clearReconnectTimer()
    this.stopHeartbeat()
    if (this.ws) {
      this.ws.close(1000, "client_disconnect")
      this.ws = null
    }
    this.setState("disconnected")
  }

  destroy(): void {
    this.disconnect()
    window.removeEventListener("online", this.handleBrowserOnline)
    this.subscriptions.clear()
    this.listeners.clear()
  }

  getState(): ConnectionState {
    return this.state
  }

  /**
   * Subscribes to a server or channel topic and returns an unsubscribe cleanup function.
   * Automatically re-subscribes after any reconnect.
   */
  subscribe(topic: Topic): () => void {
    const count = this.subscriptions.get(topic) ?? 0
    this.subscriptions.set(topic, count + 1)

    if (count === 0 && this.state === "connected") {
      this.sendRaw({ op: "subscribe", topic })
    }

    let released = false
    return () => {
      if (released) return
      released = true

      const current = this.subscriptions.get(topic) ?? 0
      if (current <= 1) {
        this.subscriptions.delete(topic)
        if (this.state === "connected") {
          this.sendRaw({ op: "unsubscribe", topic })
        }
      } else {
        this.subscriptions.set(topic, current - 1)
      }
    }
  }

  on<K extends WsEventType>(type: K, listener: EventListener<K>): () => void {
    let set = this.listeners.get(type)
    if (!set) {
      set = new Set()
      this.listeners.set(type, set)
    }
    set.add(listener)
    return () => set?.delete(listener)
  }

  sendTyping(channelId: string, active: boolean): void {
    if (this.state !== "connected") return
    this.sendRaw({ op: "typing", channel_id: channelId, active })
  }

  sendReadAck(channelId: string, messageId: string, insertedAt: string): void {
    if (this.state !== "connected") return
    this.sendRaw({
      op: "read_ack",
      channel_id: channelId,
      message_id: messageId,
      inserted_at: insertedAt,
    })
  }

  private handleMessage(raw: string): void {
    let frame: ServerFrame
    try {
      frame = JSON.parse(raw) as ServerFrame
    } catch {
      return
    }

    switch (frame.op) {
      case "auth_ok":
        this.reconnectAttempts = 0
        this.setState("connected")
        this.startHeartbeat()
        this.resubscribeAll()
        break

      case "pong":
        this.clearPongTimer()
        break

      case "event": {
        const handlers = this.listeners.get(frame.type)
        if (handlers) {
          handlers.forEach((fn) => fn(frame.data, frame.topic))
        }
        break
      }

      case "error":
        if (frame.code === "unauthorized") {
          this.options.onAuthError?.(4001, frame.message)
        }
        break
    }
  }

  private resubscribeAll(): void {
    for (const topic of this.subscriptions.keys()) {
      this.sendRaw({ op: "subscribe", topic })
    }
  }

  private sendRaw(frame: ClientFrame): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return
    this.ws.send(JSON.stringify(frame))
  }

  private startHeartbeat(): void {
    this.stopHeartbeat()
    this.heartbeatTimer = window.setInterval(() => {
      if (this.state !== "connected") return
      this.sendRaw({ op: "ping" })
      this.clearPongTimer()
      this.pongTimer = window.setTimeout(() => {
        // Force close stale half-open TCP connection so reconnect runs
        this.ws?.close(4000, "heartbeat_timeout")
      }, this.heartbeatTimeoutMs)
    }, this.heartbeatIntervalMs)
  }

  private stopHeartbeat(): void {
    if (this.heartbeatTimer !== null) {
      window.clearInterval(this.heartbeatTimer)
      this.heartbeatTimer = null
    }
    this.clearPongTimer()
  }

  private clearPongTimer(): void {
    if (this.pongTimer !== null) {
      window.clearTimeout(this.pongTimer)
      this.pongTimer = null
    }
  }

  private scheduleReconnect(): void {
    this.clearReconnectTimer()
    this.reconnectAttempts += 1
    // Jittered exponential backoff: ~1s -> 2s -> 4s -> ... capped at 30s
    const base = Math.min(30_000, 1_000 * 2 ** (this.reconnectAttempts - 1))
    const jitter = Math.floor(Math.random() * 1_000)
    this.reconnectTimer = window.setTimeout(() => this.connect(), base + jitter)
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
  }

  private handleBrowserOnline = (): void => {
    if (!this.manuallyClosed && this.state === "disconnected") {
      this.reconnectAttempts = 0
      this.connect()
    }
  }

  private setState(next: ConnectionState): void {
    if (this.state === next) return
    this.state = next
    this.options.onStateChange?.(next)
  }
}
