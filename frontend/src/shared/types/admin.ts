import type { AccountRole, AccountStatus } from './common'

/**
 * Admin user list row including ownership and participation summary counts.
 */
export interface AdminUserItem {
  id: string
  email: string
  username: string
  role: AccountRole
  status: AccountStatus
  quizzesOwned: number
  sessionsPlayed: number
  createdAt: string
  updatedAt: string
}

/**
 * Admin governance audit log event.
 */
export interface AuditLogItem {
  id: string
  actorId?: string
  actorUsername: string
  actorEmail: string
  action: string
  targetId: string
  payload: Record<string, unknown>
  createdAt: string
}

