import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RoomWebSocketClient, type SocketConnectionState } from './roomSocket'
import type { RoomWSEnvelope } from '@/shared/types/api'

class MockWebSocket {
  static instances: MockWebSocket[] = []
  static OPEN = 1
  static CLOSED = 3

  url: string
  protocols?: string | string[]
  readyState = MockWebSocket.OPEN
  onopen: (() => void) | null = null
  onmessage: ((ev: { data: string }) => void) | null = null
  onerror: (() => void) | null = null
  onclose: ((ev: { code: number }) => void) | null = null
  sent: string[] = []
  closed = false

  constructor(url: string, protocols?: string | string[]) {
    this.url = url
    this.protocols = protocols
    MockWebSocket.instances.push(this)
  }

  send(data: string): void {
    this.sent.push(data)
  }

  close(): void {
    this.closed = true
    this.readyState = MockWebSocket.CLOSED
  }
}

describe('RoomWebSocketClient', () => {
  beforeEach(() => {
    MockWebSocket.instances = []
    vi.useFakeTimers()
    vi.stubGlobal('WebSocket', MockWebSocket as unknown as typeof WebSocket)
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('authenticates via Sec-WebSocket-Protocol subprotocols, sends heartbeat ping, and dispatches envelopes', () => {
    const states: SocketConnectionState[] = []
    const events: RoomWSEnvelope[] = []

    const client = new RoomWebSocketClient({
      roomId: 'r-100',
      getAccessToken: () => 'jwt-tok',
      getMemberToken: () => 'mem-tok',
      onStateChange: (s) => states.push(s),
      onEvent: (env) => events.push(env),
    })

    client.connect()
    expect(states).toContain('connecting')
    expect(MockWebSocket.instances).toHaveLength(1)

    const ws = MockWebSocket.instances[0]!
    expect(ws.url).toContain('/ws?roomId=r-100')
    expect(ws.protocols).toEqual(['cobham-ws', 'bearer.jwt-tok', 'member.mem-tok'])

    ws.onopen?.()
    expect(states).toContain('connected')

    ws.onmessage?.({
      data: JSON.stringify({
        event: 'room:state',
        version: 1,
        roomId: 'r-100',
        sequence: 2,
        serverTime: '2026-12-02T10:00:00Z',
        payload: { ok: true },
      }),
    })
    expect(events).toHaveLength(1)
    expect(events[0]?.event).toBe('room:state')

    vi.advanceTimersByTime(15_000)
    expect(ws.sent.some((msg) => msg.includes('"ping"'))).toBe(true)

    client.disconnect()
    expect(ws.closed).toBe(true)
    expect(states.at(-1)).toBe('disconnected')
  })

  it('schedules reconnect and requests room:resync after unexpected disconnection', () => {
    const states: SocketConnectionState[] = []
    const client = new RoomWebSocketClient({
      roomId: 'r-200',
      getAccessToken: () => null,
      getMemberToken: () => 'mem-2',
      onStateChange: (s) => states.push(s),
      onEvent: vi.fn(),
    })

    client.connect()
    const first = MockWebSocket.instances[0]!
    first.onclose?.({ code: 1006 })

    expect(states.at(-1)).toBe('disconnected')
    vi.advanceTimersByTime(1100)
    expect(MockWebSocket.instances).toHaveLength(2)

    const second = MockWebSocket.instances[1]!
    second.onopen?.()
    expect(second.sent.some((msg) => msg.includes('"room:resync"'))).toBe(true)

    client.disconnect()
  })
})
