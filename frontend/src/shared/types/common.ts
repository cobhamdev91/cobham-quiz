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
  allowWanRooms: boolean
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
  allow_wan_rooms?: boolean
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
 * Converts a wire-format snake_case AccessPolicy into camelCase frontend state.
 */
export function mapAccessPolicyFromWire(wire: Partial<AccessPolicyWire> | undefined): AccessPolicy {
  const defaults = createDefaultAccessPolicy()
  if (!wire) {
    return defaults
  }
  const playerCaps = wire.role_capabilities?.player
  const creatorCaps = wire.role_capabilities?.creator
  return {
    registrationMode: wire.registration_mode ?? defaults.registrationMode,
    defaultRegisteredRole: wire.default_registered_role ?? defaults.defaultRegisteredRole,
    allowGuestJoin: wire.allow_guest_join ?? defaults.allowGuestJoin,
    allowAnonymousSolo: wire.allow_anonymous_solo ?? defaults.allowAnonymousSolo,
    allowWanRooms: wire.allow_wan_rooms ?? defaults.allowWanRooms,
    roleCapabilities: {
      player: {
        canCreateQuiz: playerCaps?.can_create_quiz ?? defaults.roleCapabilities.player.canCreateQuiz,
        canHostRoom: playerCaps?.can_host_room ?? defaults.roleCapabilities.player.canHostRoom,
        canPlayPublicSolo: playerCaps?.can_play_public_solo ?? defaults.roleCapabilities.player.canPlayPublicSolo,
      },
      creator: {
        canCreateQuiz: creatorCaps?.can_create_quiz ?? defaults.roleCapabilities.creator.canCreateQuiz,
        canHostRoom: creatorCaps?.can_host_room ?? defaults.roleCapabilities.creator.canHostRoom,
        canPlayPublicSolo: creatorCaps?.can_play_public_solo ?? defaults.roleCapabilities.creator.canPlayPublicSolo,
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
    allow_wan_rooms: policy.allowWanRooms,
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
    allowWanRooms: true,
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
