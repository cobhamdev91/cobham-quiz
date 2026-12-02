<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  AlertTriangle,
  Check,
  Copy,
  Crown,
  Globe,
  Lock,
  Play,
  Plus,
  QrCode,
  ShieldAlert,
  Shuffle,
  Unlock,
  UserX,
  Users,
  Wifi,
} from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { encodeQrSvg } from '@/shared/qr/qrEncoder'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useRoomStore } from '@/shared/stores/roomStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { RoomMemberRecord } from '@/shared/types/api'

const emit = defineEmits<{
  left: []
}>()

const roomStore = useRoomStore()
const systemStore = useSystemStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()

const copiedLink = ref(false)
const showQrModal = ref(false)
const qrTab = ref<'wan' | 'lan'>('wan')
const customLanOrigin = ref('')
const busyAction = ref(false)

const snap = computed(() => roomStore.activeRoom!)
const room = computed(() => snap.value.room)
const isHost = computed(() => roomStore.isHost)
const isTeamCoop = computed(() => room.value.mode === 'team_coop')
const activeMembers = computed(() => snap.value.members.filter((m) => m.status === 'active'))
const canShowDualQrTabs = computed(
  () => room.value.networkMode === 'public' && Boolean(snap.value.networkInfo.publicJoinUrl) && Boolean(snap.value.networkInfo.lanJoinUrl),
)
const lobbyWanToggleDisabled = computed(() => {
  if (busyAction.value) return true
  if (systemStore.networkInfo?.networkMode === 'public') return true
  if (room.value.networkMode === 'lan') {
    return !systemStore.capabilities.allowWanRooms || (systemStore.networkInfo !== null && !systemStore.networkInfo.wanEnabled)
  }
  return systemStore.networkInfo?.clientIsPrivateLan === false
})
const lobbyWanToggleReason = computed(() => {
  if (room.value.networkMode === 'lan') {
    if (!systemStore.capabilities.allowWanRooms) return t('room.hostModal.allowWanAdminDisabled')
    if (systemStore.networkInfo !== null && !systemStore.networkInfo.wanEnabled) {
      return t('room.hostModal.allowWanServerUnconfigured')
    }
    return null
  }
  if (systemStore.networkInfo?.clientIsPrivateLan === false) {
    return t('room.hostModal.allowWanLockedFromWan')
  }
  return null
})

watch(
  () => [room.value.networkMode, showQrModal.value] as const,
  ([mode]) => {
    qrTab.value = mode === 'public' ? 'wan' : 'lan'
  },
  { immediate: true },
)

const contestantsCount = computed(
  () =>
    activeMembers.value.filter((m) => !(m.role === 'host' && !room.value.hostParticipates)).length,
)

const cannotStart1v1 = computed(() => room.value.mode === 'one_vs_one' && contestantsCount.value !== 2)

const effectiveShareUrl = computed(() => {
  const custom = customLanOrigin.value.trim().replace(/\/+$/, '')
  if (custom && (room.value.networkMode === 'lan' || qrTab.value === 'lan')) {
    const origin = custom.startsWith('http://') || custom.startsWith('https://') ? custom : `http://${custom}`
    return `${origin}/rooms/${room.value.code}`
  }
  if (room.value.networkMode === 'public') {
    if (qrTab.value === 'lan' && snap.value.networkInfo.lanJoinUrl) {
      return snap.value.networkInfo.lanJoinUrl
    }
    if (snap.value.networkInfo.publicJoinUrl) {
      return snap.value.networkInfo.publicJoinUrl
    }
  } else if (snap.value.networkInfo.lanJoinUrl) {
    return snap.value.networkInfo.lanJoinUrl
  }
  const serverUrl = snap.value.networkInfo.joinUrl
  if (serverUrl && !serverUrl.startsWith('/')) {
    return serverUrl
  }
  if (typeof window !== 'undefined') {
    return `${window.location.origin}/rooms/${room.value.code}`
  }
  return serverUrl
})

const qrSvgMarkup = computed(() => encodeQrSvg(effectiveShareUrl.value))

async function handleToggleWanMode(event: Event): Promise<void> {
  const checked = (event.target as HTMLInputElement).checked
  playSelect()
  busyAction.value = true
  try {
    await roomStore.updateRoom(room.value.id, { networkMode: checked ? 'public' : 'lan' })
    playSuccess()
  } catch {
    playError()
    ;(event.target as HTMLInputElement).checked = room.value.networkMode === 'public'
  } finally {
    busyAction.value = false
  }
}

async function copyShareLink(): Promise<void> {
  playSelect()
  try {
    await navigator.clipboard.writeText(effectiveShareUrl.value)
    copiedLink.value = true
    setTimeout(() => {
      copiedLink.value = false
    }, 2500)
  } catch {
    copiedLink.value = false
  }
}

async function handleToggleLock(): Promise<void> {
  playSelect()
  await roomStore.lockRoom(room.value.id, { isLocked: !room.value.isLocked })
}

async function handleToggleLateJoin(): Promise<void> {
  playSelect()
  await roomStore.lockRoom(room.value.id, { allowLateJoin: !room.value.allowLateJoin })
}

async function handleToggleTeamsLock(): Promise<void> {
  playSelect()
  await roomStore.lockRoom(room.value.id, { teamsLocked: !room.value.teamsLocked })
}

async function handleStart(): Promise<void> {
  busyAction.value = true
  try {
    await roomStore.startMatch(room.value.id)
    playSuccess()
  } catch {
    playError()
  } finally {
    busyAction.value = false
  }
}

async function handleLeave(): Promise<void> {
  playNav()
  await roomStore.leaveRoom(room.value.id)
  emit('left')
}

function teamMembers(teamId: string): RoomMemberRecord[] {
  return activeMembers.value.filter((m) => m.teamId === teamId)
}
</script>

<template>
  <div class="space-y-6">
    <div v-if="roomStore.errorMessage" role="alert" class="gba-alert-error p-3.5 text-sm font-medium">
      {{ roomStore.errorMessage }}
    </div>

    <!-- Invite Code & Controls Card -->
    <div class="gba-dialog p-6">
      <div class="flex flex-col gap-5 md:flex-row md:items-center md:justify-between">
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <span class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">
              {{ t(`room.mode.${room.mode}`) }}
            </span>
            <span
              class="gba-badge"
              :class="room.networkMode === 'public' ? 'gba-badge-gold' : 'gba-badge-emerald'"
            >
              <Globe v-if="room.networkMode === 'public'" class="h-3.5 w-3.5" :stroke-width="2.25" />
              <Wifi v-else class="h-3.5 w-3.5" :stroke-width="2.25" />
              <span>
                {{
                  room.networkMode === 'public'
                    ? t('room.network.wanEnabledBadge')
                    : t('room.network.lanOnlyBadge')
                }}
              </span>
            </span>
          </div>
          <h1 class="mt-2 font-sans text-xl font-bold text-[#1E293B]">{{ room.quizTitle }}</h1>
          <div class="mt-3 flex flex-wrap items-center gap-3">
            <div class="border-[3px] border-[#1E293B] bg-[#FEF9E7] px-4 py-2 shadow-[3px_3px_0_#1E293B]">
              <span class="block text-[10px] font-bold uppercase tracking-wider text-[#475569]">
                {{ t('room.lobby.codeLabel') }}
              </span>
              <span class="font-pixel text-3xl font-extrabold tracking-[0.18em] text-[#1E293B]">
                {{ room.code }}
              </span>
            </div>

            <button type="button" class="gba-btn gba-btn-secondary" @click="copyShareLink">
              <Check v-if="copiedLink" class="h-4 w-4 text-[#16A34A]" :stroke-width="2.25" />
              <Copy v-else class="h-4 w-4" :stroke-width="2.25" />
              <span>{{ copiedLink ? t('room.lobby.copiedLink') : t('room.lobby.copyLinkBtn') }}</span>
            </button>

            <button type="button" class="gba-btn gba-btn-primary" @click="playSelect(); showQrModal = true">
              <QrCode class="h-4 w-4" :stroke-width="2.25" />
              <span>{{ t('room.lobby.qrBtn') }}</span>
            </button>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <template v-if="isHost">
            <label
              class="flex min-h-11 items-center gap-2 border-2 border-[#1E293B] bg-[#FFFDF5] px-3 py-1.5 text-xs font-bold text-[#1E293B]"
              :class="lobbyWanToggleDisabled ? 'cursor-not-allowed opacity-70' : 'cursor-pointer'"
              :title="lobbyWanToggleReason ?? undefined"
            >
              <input
                name="lobbyAllowWanRoom"
                type="checkbox"
                :checked="room.networkMode === 'public'"
                :disabled="lobbyWanToggleDisabled"
                class="h-4 w-4 accent-[#2563EB]"
                @change="handleToggleWanMode"
              />
              <span>{{ t('room.lobby.allowWanToggle') }}</span>
            </label>

            <button type="button" class="gba-btn gba-btn-secondary" @click="handleToggleLock">
              <Unlock v-if="room.isLocked" class="h-4 w-4" :stroke-width="2.25" />
              <Lock v-else class="h-4 w-4" :stroke-width="2.25" />
              <span>{{ room.isLocked ? t('room.lobby.unlockRoom') : t('room.lobby.lockRoom') }}</span>
            </button>

            <button
              v-if="room.mode !== 'one_vs_one'"
              type="button"
              class="gba-btn"
              :class="room.allowLateJoin ? 'gba-btn-primary' : 'gba-btn-ghost'"
              @click="handleToggleLateJoin"
            >
              {{ t('room.lobby.allowLateJoin') }}: {{ room.allowLateJoin ? t('room.lobby.on') : t('room.lobby.off') }}
            </button>

            <button
              type="button"
              :disabled="busyAction || cannotStart1v1 || contestantsCount === 0"
              class="gba-btn gba-btn-gold text-lg"
              @click="handleStart"
            >
              <Play class="h-4 w-4" :stroke-width="2.25" />
              <span>{{ t('room.lobby.startBtn') }}</span>
            </button>
          </template>

          <button type="button" class="gba-btn gba-btn-ghost" @click="handleLeave">
            {{ t('room.lobby.leaveBtn') }}
          </button>
        </div>
      </div>

      <p v-if="cannotStart1v1" class="gba-alert-warn mt-4 p-3 text-sm font-medium">
        <ShieldAlert class="mr-1.5 inline h-4 w-4 text-[#78350F]" />
        {{ t('room.lobby.needTwoFor1v1') }}
      </p>
      <p v-else-if="!isHost" class="mt-4 text-sm font-medium text-[#475569]">
        {{ t('room.lobby.waitForHost') }}
      </p>
    </div>

    <!-- Teams Roster (team_coop) -->
    <div v-if="isTeamCoop" class="gba-panel space-y-4 p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="flex items-center gap-2 font-pixel text-2xl font-bold text-[#1E293B]">
          <Users class="h-5 w-5 text-[#2563EB]" :stroke-width="2.25" />
          <span>{{ t('room.lobby.teamsTitle') }}</span>
        </h2>

        <div v-if="isHost" class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="gba-btn gba-btn-secondary gba-btn-compact"
            @click="roomStore.manageTeams(room.id, { action: 'create' })"
          >
            <Plus class="h-3.5 w-3.5" />
            <span>{{ t('room.lobby.createTeamBtn') }}</span>
          </button>
          <button
            type="button"
            class="gba-btn gba-btn-primary gba-btn-compact"
            @click="roomStore.manageTeams(room.id, { action: 'auto_assign' })"
          >
            <Shuffle class="h-3.5 w-3.5" />
            <span>{{ t('room.lobby.autoAssignBtn') }}</span>
          </button>
          <button
            type="button"
            class="gba-btn gba-btn-compact"
            :class="room.teamsLocked ? 'gba-btn-gold' : 'gba-btn-ghost'"
            @click="handleToggleTeamsLock"
          >
            {{ t('room.lobby.lockTeams') }}: {{ room.teamsLocked ? t('room.lobby.on') : t('room.lobby.off') }}
          </button>
        </div>
      </div>

      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div
          v-for="tm in snap.teams"
          :key="tm.id"
          class="border-[3px] border-[#1E293B] bg-[#FFFDF5] p-3.5"
          :style="{ borderTopWidth: '8px', borderTopColor: tm.color }"
        >
          <div class="mb-2 flex items-center justify-between gap-2">
            <h3 class="font-pixel text-xl font-bold text-[#1E293B]">{{ tm.name }}</h3>
            <span class="gba-badge gba-badge-neutral">{{ teamMembers(tm.id).length }}</span>
          </div>

          <ul class="mb-3 space-y-1.5 text-sm">
            <li
              v-for="m in teamMembers(tm.id)"
              :key="m.id"
              class="flex items-center justify-between gap-1.5 rounded border border-[#E7DEC0] bg-[#FEF9E7] px-2 py-1"
            >
              <span class="flex min-w-0 items-center gap-1 font-medium text-[#1E293B]">
                <Crown v-if="tm.captainMemberId === m.id" class="h-3.5 w-3.5 shrink-0 text-[#D97706]" />
                <span class="truncate">{{ m.displayName }}</span>
              </span>
              <button
                v-if="isHost && tm.captainMemberId !== m.id"
                type="button"
                class="shrink-0 text-[11px] font-bold text-[#2563EB] hover:underline"
                @click="roomStore.manageTeams(room.id, { action: 'set_captain', teamId: tm.id, memberId: m.id })"
              >
                {{ t('room.lobby.setCaptainBtn') }}
              </button>
            </li>
          </ul>

          <button
            v-if="(!room.teamsLocked || isHost) && snap.currentMember?.teamId !== tm.id && (snap.currentMember?.role !== 'host' || room.hostParticipates)"
            type="button"
            class="gba-btn gba-btn-secondary gba-btn-compact w-full"
            @click="roomStore.manageTeams(room.id, { action: 'join', teamId: tm.id })"
          >
            {{ t('room.lobby.joinTeamBtn') }}
          </button>
        </div>
      </div>
    </div>

    <!-- Active Members Roster -->
    <div class="gba-panel p-5">
      <h2 class="mb-4 flex items-center gap-2 font-pixel text-2xl font-bold text-[#1E293B]">
        <PixelIcon name="scroll" size="sm" />
        <span>{{ t('room.lobby.membersTitle', { count: activeMembers.length }) }}</span>
      </h2>

      <div class="grid gap-3 sm:grid-cols-2 md:grid-cols-3">
        <div
          v-for="m in activeMembers"
          :key="m.id"
          class="flex items-center justify-between gap-2 border-2 border-[#1E293B] bg-[#FFFDF5] p-3"
        >
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span
                class="inline-block h-2.5 w-2.5 shrink-0 border border-[#1E293B]"
                :class="m.online ? 'bg-[#16A34A]' : 'bg-[#94A3B8]'"
                :title="m.online ? t('room.lobby.online') : t('room.lobby.offline')"
              />
              <span class="truncate font-bold text-[#1E293B]">{{ m.displayName }}</span>
            </div>
            <div class="mt-1 flex flex-wrap gap-1">
              <span v-if="m.role === 'host'" class="gba-badge gba-badge-gold">
                {{ t('room.lobby.roleHost') }}
              </span>
              <span v-if="m.role === 'host' && !room.hostParticipates" class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">
                {{ t('room.lobby.spectatorBadge') }}
              </span>
            </div>
          </div>

          <button
            v-if="isHost && m.role !== 'host'"
            type="button"
            class="gba-btn gba-btn-ghost gba-btn-compact text-[#DC2626]"
            @click="roomStore.kickMember(room.id, m.id)"
          >
            <UserX class="h-3.5 w-3.5" />
            <span>{{ t('room.lobby.kickBtn') }}</span>
          </button>
        </div>
      </div>
    </div>

    <!-- Offline Pure-TS QR Share Dialog -->
    <div
      v-if="showQrModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      role="dialog"
      aria-modal="true"
    >
      <div class="gba-dialog w-full max-w-md space-y-4 p-6 text-center">
        <h2 class="font-pixel text-2xl font-bold text-[#1E293B]">{{ t('room.lobby.qrTitle') }}</h2>

        <div v-if="canShowDualQrTabs" class="flex gap-2">
          <button
            type="button"
            class="gba-tab flex-1"
            :class="qrTab === 'wan' ? 'gba-tab-active' : 'gba-tab-inactive'"
            @click="playSelect(); qrTab = 'wan'"
          >
            {{ t('room.lobby.qrTabWan') }}
          </button>
          <button
            type="button"
            class="gba-tab flex-1"
            :class="qrTab === 'lan' ? 'gba-tab-active' : 'gba-tab-inactive'"
            @click="playSelect(); qrTab = 'lan'"
          >
            {{ t('room.lobby.qrTabLan') }}
          </button>
        </div>

        <p
          v-if="room.networkMode === 'lan'"
          class="border-2 border-[#16A34A] bg-[#DCFCE7] px-3 py-2 text-left text-xs font-semibold text-[#166534]"
        >
          {{ t('room.lobby.qrLanOnlyHint') }}
        </p>

        <div
          v-if="(room.networkMode === 'lan' || qrTab === 'lan') && snap.networkInfo.needsHostIpConfirmation"
          class="gba-alert-warn p-3 text-left text-xs"
        >
          <AlertTriangle class="mr-1 inline h-4 w-4 text-[#78350F]" />
          <span>{{ t('room.lobby.qrLanWarning') }}</span>
        </div>

        <div v-if="room.networkMode === 'lan' || qrTab === 'lan'" class="text-left">
          <label for="lan-override" class="mb-1 block text-xs font-bold text-[#1E293B]">
            {{ t('room.lobby.qrIpOverrideLabel') }}
          </label>
          <input
            id="lan-override"
            v-model="customLanOrigin"
            type="text"
            :placeholder="effectiveShareUrl"
            class="gba-input font-mono text-xs"
          />
        </div>

        <!-- Safe verified static SVG matrix generated locally via encodeQrSvg -->
        <div
          class="mx-auto w-56 border-[3px] border-[#1E293B] bg-white p-2 shadow-[3px_3px_0_#1E293B]"
          v-html="qrSvgMarkup"
        />

        <p class="break-all border-2 border-[#1E293B] bg-[#FEF9E7] px-3 py-1.5 font-mono text-xs text-[#1E293B]">
          {{ effectiveShareUrl }}
        </p>

        <button type="button" class="gba-btn gba-btn-primary w-full" @click="showQrModal = false">
          {{ t('room.lobby.qrCloseBtn') }}
        </button>
      </div>
    </div>
  </div>
</template>
