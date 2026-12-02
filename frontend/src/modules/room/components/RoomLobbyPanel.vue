<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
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
import CyberModal from '@/shared/components/CyberModal.vue'
import CyberConfirmModal from '@/shared/components/CyberConfirmModal.vue'
import QrMatrixSvg from '@/shared/components/QrMatrixSvg.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useClipboard } from '@/shared/composables/useClipboard'
import { useRoomStore } from '@/shared/stores/roomStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t, translateTeamName } from '@/shared/i18n/vi'
import type { RoomMemberRecord } from '@/shared/types/index'

const emit = defineEmits<{
  left: []
}>()

const roomStore = useRoomStore()
const systemStore = useSystemStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()
const { copiedKey, copyText } = useClipboard(2500)

const showQrModal = ref(false)
const qrTab = ref<'wan' | 'lan'>('wan')
const customLanOrigin = ref('')
const busyAction = ref(false)
const kickTarget = ref<RoomMemberRecord | null>(null)
const kicking = ref(false)
const copyFeedback = ref<{ ok: boolean; text: string } | null>(null)
let copyBannerTimer: ReturnType<typeof setTimeout> | null = null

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
  const ok = await copyText(effectiveShareUrl.value, 'share')
  copyFeedback.value = ok
    ? { ok: true, text: t('room.lobby.copyJoinUrlSuccess') }
    : { ok: false, text: t('room.lobby.copyJoinUrlFail') }
  if (copyBannerTimer !== null) {
    clearTimeout(copyBannerTimer)
  }
  copyBannerTimer = setTimeout(() => {
    copyFeedback.value = null
    copyBannerTimer = null
  }, 3000)
}

async function handleToggleLock(): Promise<void> {
  playSelect()
  await roomStore.lockRoom(room.value.id, { isLocked: !room.value.isLocked }).catch(() => {
    playError()
  })
}

async function handleToggleLateJoin(): Promise<void> {
  playSelect()
  await roomStore.lockRoom(room.value.id, { allowLateJoin: !room.value.allowLateJoin }).catch(() => {
    playError()
  })
}

async function handleToggleTeamsLock(): Promise<void> {
  playSelect()
  await roomStore.lockRoom(room.value.id, { teamsLocked: !room.value.teamsLocked }).catch(() => {
    playError()
  })
}

async function handleManageTeams(body: Parameters<typeof roomStore.manageTeams>[1]): Promise<void> {
  playSelect()
  await roomStore.manageTeams(room.value.id, body).catch(() => {
    playError()
  })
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
  try {
    await roomStore.leaveRoom(room.value.id)
    emit('left')
  } catch {
    playError()
  }
}

async function confirmKickMember(): Promise<void> {
  const target = kickTarget.value
  if (!target || kicking.value) {
    return
  }
  kicking.value = true
  try {
    await roomStore.kickMember(room.value.id, target.id)
    playSelect()
    kickTarget.value = null
  } catch {
    playError()
  } finally {
    kicking.value = false
  }
}

function teamMembers(teamId: string): RoomMemberRecord[] {
  return activeMembers.value.filter((m) => m.teamId === teamId)
}

onBeforeUnmount(() => {
  if (copyBannerTimer !== null) {
    clearTimeout(copyBannerTimer)
    copyBannerTimer = null
  }
})
</script>

<template>
  <div class="space-y-5">
    <div v-if="roomStore.errorMessage" role="alert" class="cb-alert-error p-3.5 text-sm font-medium">
      {{ roomStore.errorMessage }}
    </div>

    <div
      v-if="copyFeedback"
      role="status"
      class="px-3.5 py-2.5 text-xs font-bold"
      :class="copyFeedback.ok ? 'cb-alert-success' : 'cb-alert-warn'"
    >
      {{ copyFeedback.text }}
    </div>

    <div class="cb-dialog p-5 sm:p-6">
      <div class="flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <span class="cb-badge cb-badge-cyan">
              {{ t(`room.mode.${room.mode}`) }}
            </span>
            <span
              class="cb-badge"
              :class="room.networkMode === 'public' ? 'cb-badge-amber' : 'cb-badge-emerald'"
            >
              <Globe v-if="room.networkMode === 'public'" class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
              <Wifi v-else class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
              <span>
                {{
                  room.networkMode === 'public'
                    ? t('room.network.wanEnabledBadge')
                    : t('room.network.lanOnlyBadge')
                }}
              </span>
            </span>
          </div>

          <h1 class="mt-2 text-xl font-extrabold text-[var(--cb-px-text)] sm:text-2xl">{{ room.quizTitle }}</h1>

          <div class="mt-3 flex flex-wrap items-center gap-3">
            <div class="cb-panel-muted px-4 py-2">
              <span class="cb-hud block text-[10px] font-bold uppercase tracking-wider text-[var(--cb-px-dim)]">
                {{ t('room.lobby.codeLabel') }}
              </span>
              <span class="cb-hud text-2xl font-extrabold tracking-[0.18em] text-[var(--cb-px-amber)] sm:text-3xl">
                {{ room.code }}
              </span>
            </div>

            <button
              type="button"
              data-test="copy-share-btn"
              class="cb-btn cb-btn-secondary min-h-11"
              @click="copyShareLink"
            >
              <Check v-if="copiedKey === 'share'" class="h-4 w-4 text-[var(--cb-px-emerald)]" :stroke-width="2.25" aria-hidden="true" />
              <Copy v-else class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ copiedKey === 'share' ? t('room.lobby.copiedLink') : t('room.lobby.copyLinkBtn') }}</span>
            </button>

            <button type="button" class="cb-btn cb-btn-cyan min-h-11" @click="playSelect(); showQrModal = true">
              <QrCode class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('room.lobby.qrBtn') }}</span>
            </button>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <template v-if="isHost">
            <label
              class="cb-panel-muted flex min-h-11 items-center gap-2 px-3 py-1.5 text-xs font-bold text-[var(--cb-px-text)]"
              :class="lobbyWanToggleDisabled ? 'cursor-not-allowed opacity-65' : 'cursor-pointer'"
              :title="lobbyWanToggleReason ?? undefined"
            >
              <input
                name="lobbyAllowWanRoom"
                type="checkbox"
                :checked="room.networkMode === 'public'"
                :disabled="lobbyWanToggleDisabled"
                class="h-4 w-4 accent-[var(--cb-px-cyan)]"
                @change="handleToggleWanMode"
              />
              <span>{{ t('room.lobby.allowWanToggle') }}</span>
            </label>

            <button type="button" class="cb-btn cb-btn-secondary min-h-11" @click="handleToggleLock">
              <Unlock v-if="room.isLocked" class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <Lock v-else class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ room.isLocked ? t('room.lobby.unlockRoom') : t('room.lobby.lockRoom') }}</span>
            </button>

            <button
              v-if="room.mode !== 'one_vs_one'"
              type="button"
              class="cb-btn min-h-11"
              :class="room.allowLateJoin ? 'cb-btn-cyan' : 'cb-btn-ghost'"
              @click="handleToggleLateJoin"
            >
              {{ t('room.lobby.allowLateJoin') }}: {{ room.allowLateJoin ? t('room.lobby.on') : t('room.lobby.off') }}
            </button>

            <button
              type="button"
              :disabled="busyAction || cannotStart1v1 || contestantsCount === 0"
              class="cb-btn cb-btn-primary min-h-11 px-5 text-base"
              @click="handleStart"
            >
              <Play class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
              <span>{{ t('room.lobby.startBtn') }}</span>
            </button>
          </template>

          <button type="button" class="cb-btn cb-btn-ghost min-h-11" @click="handleLeave">
            {{ t('room.lobby.leaveBtn') }}
          </button>
        </div>
      </div>

      <p v-if="cannotStart1v1" class="cb-alert-warn mt-4 p-3 text-sm font-medium">
        <ShieldAlert class="mr-1.5 inline h-4 w-4" aria-hidden="true" />
        {{ t('room.lobby.needTwoFor1v1') }}
      </p>
      <p v-else-if="!isHost" class="mt-4 text-sm font-medium text-[var(--cb-px-muted)]">
        {{ t('room.lobby.waitForHost') }}
      </p>
    </div>

    <div v-if="isTeamCoop" class="cb-panel space-y-4 p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="flex items-center gap-2 text-lg font-extrabold text-[var(--cb-px-text)]">
          <Users class="h-5 w-5 text-[var(--cb-px-cyan)]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.lobby.teamsTitle') }}</span>
        </h2>

        <div v-if="isHost" class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="cb-btn cb-btn-secondary min-h-10 px-3 text-xs"
            @click="handleManageTeams({ action: 'create' })"
          >
            <Plus class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('room.lobby.createTeamBtn') }}</span>
          </button>
          <button
            type="button"
            class="cb-btn cb-btn-cyan min-h-10 px-3 text-xs"
            @click="handleManageTeams({ action: 'auto_assign' })"
          >
            <Shuffle class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('room.lobby.autoAssignBtn') }}</span>
          </button>
          <button
            type="button"
            class="cb-btn min-h-10 px-3 text-xs"
            :class="room.teamsLocked ? 'cb-btn-amber' : 'cb-btn-ghost'"
            @click="handleToggleTeamsLock"
          >
            {{ t('room.lobby.lockTeams') }}: {{ room.teamsLocked ? t('room.lobby.on') : t('room.lobby.off') }}
          </button>
        </div>
      </div>

      <div class="grid max-h-[420px] gap-4 overflow-y-auto pr-1 sm:grid-cols-2 lg:grid-cols-4">
        <div
          v-for="tm in snap.teams"
          :key="tm.id"
          class="cb-panel-muted p-3.5"
          :style="{ borderTopWidth: '4px', borderTopColor: tm.color || 'var(--cb-px-cyan)' }"
        >
          <div class="mb-2 flex items-center justify-between gap-2">
            <h3 class="text-base font-extrabold text-[var(--cb-px-text)]">{{ translateTeamName(tm.name) }}</h3>
            <span class="cb-badge cb-badge-neutral cb-hud">{{ teamMembers(tm.id).length }}</span>
          </div>

          <ul class="mb-3 space-y-1.5 text-sm">
            <li
              v-for="m in teamMembers(tm.id)"
              :key="m.id"
              class="flex items-center justify-between gap-1.5 border border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-panel)] px-2 py-1"
            >
              <span class="flex min-w-0 items-center gap-1 font-semibold text-[var(--cb-px-text)]">
                <Crown v-if="tm.captainMemberId === m.id" class="h-3.5 w-3.5 shrink-0 text-[var(--cb-px-amber)]" aria-hidden="true" />
                <span class="truncate">{{ m.displayName }}</span>
              </span>
              <button
                v-if="isHost && tm.captainMemberId !== m.id"
                type="button"
                class="shrink-0 text-[11px] font-bold text-[var(--cb-px-cyan)] hover:underline"
                @click="handleManageTeams({ action: 'set_captain', teamId: tm.id, memberId: m.id })"
              >
                {{ t('room.lobby.setCaptainBtn') }}
              </button>
            </li>
          </ul>

          <button
            v-if="(!room.teamsLocked || isHost) && snap.currentMember?.teamId !== tm.id && (snap.currentMember?.role !== 'host' || room.hostParticipates)"
            type="button"
            class="cb-btn cb-btn-secondary min-h-10 w-full text-xs"
            @click="handleManageTeams({ action: 'join', teamId: tm.id })"
          >
            {{ t('room.lobby.joinTeamBtn') }}
          </button>
        </div>
      </div>
    </div>

    <div class="cb-panel p-5">
      <h2 class="mb-4 flex items-center gap-2 text-lg font-extrabold text-[var(--cb-px-text)]">
        <PixelIcon name="scroll" size="sm" />
        <span>{{ t('room.lobby.membersTitle', { count: activeMembers.length }) }}</span>
      </h2>

      <div
        data-testid="lobby-members-scroll"
        class="grid max-h-80 gap-3 overflow-y-auto pr-1 sm:grid-cols-2 md:grid-cols-3"
      >
        <div
          v-for="m in activeMembers"
          :key="m.id"
          class="cb-panel-muted flex items-center justify-between gap-2 p-3"
        >
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span
                class="inline-block h-2.5 w-2.5 shrink-0 border border-[var(--cb-px-border-lo)]"
                :class="m.online ? 'bg-[var(--cb-px-emerald)]' : 'bg-[var(--cb-px-dim)]'"
                :title="m.online ? t('room.lobby.online') : t('room.lobby.offline')"
              />
              <span class="truncate font-bold text-[var(--cb-px-text)]">{{ m.displayName }}</span>
            </div>
            <div class="mt-1 flex flex-wrap gap-1">
              <span v-if="m.role === 'host'" class="cb-badge cb-badge-amber">
                {{ t('room.lobby.roleHost') }}
              </span>
              <span v-if="m.role === 'host' && !room.hostParticipates" class="cb-badge cb-badge-cyan">
                {{ t('room.lobby.spectatorBadge') }}
              </span>
            </div>
          </div>

          <button
            v-if="isHost && m.role !== 'host'"
            type="button"
            :data-test="`kick-member-${m.id}`"
            class="cb-btn cb-btn-danger min-h-10 px-2.5 text-xs"
            @click="kickTarget = m; playSelect()"
          >
            <UserX class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('room.lobby.kickBtn') }}</span>
          </button>
        </div>
      </div>
    </div>

    <CyberModal
      :open="showQrModal"
      :title="t('room.lobby.qrTitle')"
      max-width="sm"
      @update:open="showQrModal = $event"
    >
      <div class="space-y-4 text-center">
        <div v-if="canShowDualQrTabs" class="flex gap-2">
          <button
            type="button"
            class="cb-tab flex-1"
            :class="qrTab === 'wan' ? 'cb-tab-active' : 'cb-tab-inactive'"
            @click="playSelect(); qrTab = 'wan'"
          >
            {{ t('room.lobby.qrTabWan') }}
          </button>
          <button
            type="button"
            class="cb-tab flex-1"
            :class="qrTab === 'lan' ? 'cb-tab-active' : 'cb-tab-inactive'"
            @click="playSelect(); qrTab = 'lan'"
          >
            {{ t('room.lobby.qrTabLan') }}
          </button>
        </div>

        <p v-if="room.networkMode === 'lan'" class="cb-alert-success px-3 py-2 text-left text-xs font-semibold">
          {{ t('room.lobby.qrLanOnlyHint') }}
        </p>

        <div
          v-if="(room.networkMode === 'lan' || qrTab === 'lan') && snap.networkInfo.needsHostIpConfirmation"
          class="cb-alert-warn p-3 text-left text-xs"
        >
          <AlertTriangle class="mr-1 inline h-4 w-4" aria-hidden="true" />
          <span>{{ t('room.lobby.qrLanWarning') }}</span>
        </div>

        <div v-if="room.networkMode === 'lan' || qrTab === 'lan'" class="text-left">
          <label for="lan-override" class="mb-1 block text-xs font-bold text-[var(--cb-px-text)]">
            {{ t('room.lobby.qrIpOverrideLabel') }}
          </label>
          <input
            id="lan-override"
            v-model="customLanOrigin"
            type="text"
            :placeholder="effectiveShareUrl"
            class="cb-input font-mono text-xs"
          />
        </div>

        <div class="mx-auto w-56 bg-[var(--cb-px-text)] p-2 shadow-[3px_3px_0_var(--cb-px-border-lo)]">
          <QrMatrixSvg :value="effectiveShareUrl" :aria-label="t('room.lobby.qrTitle')" />
        </div>

        <p class="cb-panel-muted cb-hud break-all px-3 py-1.5 text-xs text-[var(--cb-px-text)]">
          {{ effectiveShareUrl }}
        </p>
      </div>

      <template #footer>
        <button type="button" class="cb-btn cb-btn-cyan min-h-11 w-full" @click="showQrModal = false">
          {{ t('room.lobby.qrCloseBtn') }}
        </button>
      </template>
    </CyberModal>

    <CyberConfirmModal
      :open="Boolean(kickTarget)"
      :title="t('room.lobby.confirmKickTitle')"
      :message="t('room.lobby.confirmKickMessage', { name: kickTarget?.displayName ?? '' })"
      :confirm-label="t('room.lobby.kickBtn')"
      :cancel-label="t('common.cancel')"
      :busy="kicking"
      danger
      @update:open="(val) => { if (!val) kickTarget = null }"
      @confirm="confirmKickMember"
    />
  </div>
</template>
