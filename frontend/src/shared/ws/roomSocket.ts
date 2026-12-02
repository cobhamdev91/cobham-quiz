import type { RoomWSEnvelope } from '@/shared/types/api'

/**
 * Realtime WebSocket transport lifecycle state for room playback clients.
 */
export type SocketConnectionState = 'disconnected' | 'connecting' | 'connected'

/**
 * Configuration callbacks and token getters accepted by `RoomWebSocketClient`.
 */
export interface RoomSocketOptions {
  roomId: string
  accessToken?: string | null
  memberToken?: string | null
  getAccessToken?: () => string | null
  getMemberToken?: () => string | null
  onStateChange?: (status: SocketConnectionState) => void
  onEvent: (env: RoomWSEnvelope) => void
}

const WS_BASE_PROTOCOL = 'cobham-ws'
const HEARTBEAT_INTERVAL_MS = 15000

/**
 * Reconnecting same-origin WebSocket transport authenticating via Sec-WebSocket-Protocol subprotocols.
 */
export class RoomWebSocketClient {
  private readonly opts: RoomSocketOptions
  private ws: WebSocket | null = null
  private closedExplicitly = false
  private reconnectAttempt = 0
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private heartbeatTimer: ReturnType<typeof setInterval> | null = null

  constructor(opts: RoomSocketOptions) {
    this.opts = opts
  }

  /** Opens or restarts the WebSocket connection cleanly. */
  connect(): void {
    this.closedExplicitly = false
    this.clearTimers()
    this.closeSocketOnly()
    this.openSocket()
  }

  /** Permanently closes the WebSocket connection and stops reconnect timers. */
  disconnect(): void {
    this.closedExplicitly = true
    this.clearTimers()
    this.closeSocketOnly()
    this.opts.onStateChange?.('disconnected')
  }

  /** Sends an outbound client action frame (`answer:submit`, `team:signal`, `host:next`, etc.). */
  send(action: string, payload?: unknown): boolean {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return false
    }
    this.ws.send(JSON.stringify(payload !== undefined ? { action, payload } : { action }))
    return true
  }

  private openSocket(): void {
    if (this.closedExplicitly) return
    this.opts.onStateChange?.('connecting')

    const proto = typeof window !== 'undefined' && window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const host = typeof window !== 'undefined' ? window.location.host : 'localhost'
    const url = `${proto}//${host}/ws?roomId=${encodeURIComponent(this.opts.roomId)}`

    const protocols: string[] = [WS_BASE_PROTOCOL]
    const accessTok = this.opts.getAccessToken ? this.opts.getAccessToken() : this.opts.accessToken
    const memberTok = this.opts.getMemberToken ? this.opts.getMemberToken() : this.opts.memberToken
    if (accessTok) {
      protocols.push(`bearer.${accessTok}`)
    }
    if (memberTok) {
      protocols.push(`member.${memberTok}`)
    }

    const socket = new WebSocket(url, protocols)
    this.ws = socket

    socket.onopen = () => {
      if (this.ws !== socket || this.closedExplicitly) return
      const isReconnect = this.reconnectAttempt > 0
      this.reconnectAttempt = 0
      this.opts.onStateChange?.('connected')
      if (isReconnect) {
        this.send('room:resync')
      }
      this.heartbeatTimer = setInterval(() => {
        this.send('ping')
      }, HEARTBEAT_INTERVAL_MS)
    }

    socket.onmessage = (evt: MessageEvent) => {
      try {
        const parsed = JSON.parse(String(evt.data)) as RoomWSEnvelope
        this.opts.onEvent(parsed)
      } catch {
        // Ignore malformed non-JSON control messages gracefully.
      }
    }

    socket.onclose = () => {
      this.clearHeartbeat()
      if (this.ws !== socket || this.closedExplicitly) return
      this.opts.onStateChange?.('disconnected')
      this.scheduleReconnect()
    }

    socket.onerror = () => {
      // Final closure handles reconnection uniformly via onclose.
    }
  }

  private scheduleReconnect(): void {
    if (this.closedExplicitly) return
    const delayMs = Math.min(8000, 1000 * Math.pow(2, this.reconnectAttempt))
    this.reconnectAttempt++
    this.reconnectTimer = setTimeout(() => {
      this.openSocket()
    }, delayMs)
  }

  private clearHeartbeat(): void {
    if (this.heartbeatTimer !== null) {
      clearInterval(this.heartbeatTimer)
      this.heartbeatTimer = null
    }
  }

  private clearTimers(): void {
    this.clearHeartbeat()
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
  }

  private closeSocketOnly(): void {
    if (this.ws) {
      this.ws.onopen = null
      this.ws.onmessage = null
      this.ws.onclose = null
      this.ws.onerror = null
      try {
        this.ws.close()
      } catch {
        // Ignore teardown errors cleanly.
      }
      this.ws = null
    }
  }
}
