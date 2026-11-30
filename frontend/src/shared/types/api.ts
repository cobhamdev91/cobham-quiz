/**
 * Registration workflow modes configured by system administrators.
 */
export type RegistrationMode = 'open' | 'closed' | 'approval'

/**
 * Account roles supported across the platform.
 */
export type AccountRole = 'player' | 'creator' | 'admin'

/**
 * Session role including ephemeral guest participants.
 */
export type SessionRole = AccountRole | 'guest'

/**
 * Lifecycle statuses for registered accounts.
 */
export type AccountStatus = 'active' | 'pending' | 'disabled'

/**
 * Per-role capability flags enforced on backend endpoints.
 */
export interface RolePermissions {
  canCreateQuiz: boolean
  canHostRoom: boolean
  canPlayPublicSolo: boolean
}

/**
 * Normalized frontend representation of the platform AccessPolicy.
 */
export interface AccessPolicy {
  registrationMode: RegistrationMode
  defaultRegisteredRole: 'player' | 'creator'
  allowGuestJoin: boolean
  allowAnonymousSolo: boolean
  roleCapabilities: {
    player: RolePermissions
    creator: RolePermissions
  }
}

/**
 * Raw snake_case wire format of AccessPolicy exchanged with the Go API.
 */
export interface AccessPolicyWire {
  registration_mode: RegistrationMode
  default_registered_role: 'player' | 'creator'
  allow_guest_join: boolean
  allow_anonymous_solo: boolean
  role_capabilities: {
    player: {
      can_create_quiz: boolean
      can_host_room: boolean
      can_play_public_solo: boolean
    }
    creator: {
      can_create_quiz: boolean
      can_host_room: boolean
      can_play_public_solo: boolean
    }
  }
}

/**
 * Network discovery response from GET /api/v1/system/network-info.
 */
export interface NetworkInfo {
  networkMode: 'lan' | 'public'
  joinBaseUrl: string
  needsHostIpConfirmation: boolean
  hostIp?: string
  port?: number
}

/**
 * Public quiz category record.
 */
export interface CategoryItem {
  id: string
  slug: string
  name: string
  description: string
  orderIndex: number
  isActive?: boolean
}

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

/**
 * Converts a wire-format snake_case AccessPolicy into camelCase frontend state.
 */
export function mapAccessPolicyFromWire(wire: AccessPolicyWire): AccessPolicy {
  return {
    registrationMode: wire.registration_mode,
    defaultRegisteredRole: wire.default_registered_role,
    allowGuestJoin: wire.allow_guest_join,
    allowAnonymousSolo: wire.allow_anonymous_solo,
    roleCapabilities: {
      player: {
        canCreateQuiz: wire.role_capabilities.player.can_create_quiz,
        canHostRoom: wire.role_capabilities.player.can_host_room,
        canPlayPublicSolo: wire.role_capabilities.player.can_play_public_solo,
      },
      creator: {
        canCreateQuiz: wire.role_capabilities.creator.can_create_quiz,
        canHostRoom: wire.role_capabilities.creator.can_host_room,
        canPlayPublicSolo: wire.role_capabilities.creator.can_play_public_solo,
      },
    },
  }
}

/**
 * Converts a camelCase AccessPolicy into the backend snake_case JSON payload.
 */
export function mapAccessPolicyToWire(policy: AccessPolicy): AccessPolicyWire {
  return {
    registration_mode: policy.registrationMode,
    default_registered_role: policy.defaultRegisteredRole,
    allow_guest_join: policy.allowGuestJoin,
    allow_anonymous_solo: policy.allowAnonymousSolo,
    role_capabilities: {
      player: {
        can_create_quiz: policy.roleCapabilities.player.canCreateQuiz,
        can_host_room: policy.roleCapabilities.player.canHostRoom,
        can_play_public_solo: policy.roleCapabilities.player.canPlayPublicSolo,
      },
      creator: {
        can_create_quiz: policy.roleCapabilities.creator.canCreateQuiz,
        can_host_room: policy.roleCapabilities.creator.canHostRoom,
        can_play_public_solo: policy.roleCapabilities.creator.canPlayPublicSolo,
      },
    },
  }
}

/**
 * Returns default client-side AccessPolicy values prior to hydration.
 */
export function createDefaultAccessPolicy(): AccessPolicy {
  return {
    registrationMode: 'open',
    defaultRegisteredRole: 'player',
    allowGuestJoin: true,
    allowAnonymousSolo: true,
    roleCapabilities: {
      player: {
        canCreateQuiz: false,
        canHostRoom: true,
        canPlayPublicSolo: true,
      },
      creator: {
        canCreateQuiz: true,
        canHostRoom: true,
        canPlayPublicSolo: true,
      },
    },
  }
}

