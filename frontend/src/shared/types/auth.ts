import type { AccountStatus, SessionRole } from './common'

/**
 * Authenticated registered user or guest principal stored in Pinia auth state.
 */
export interface AuthUser {
  id: string
  email?: string
  username?: string
  role: SessionRole
  status?: AccountStatus
  isGuest: boolean
  guestName?: string
  roomCode?: string
  capabilities: Record<string, boolean>
}

