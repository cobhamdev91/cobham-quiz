<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { Alert, Button, Input, PixelIcon, Skeleton } from '@cobham/ui-vue'
import { KeyRound } from 'lucide-vue-next'
import RoomLobbyPanel from './components/RoomLobbyPanel.vue'
import MultiplayerArenaPanel from './components/MultiplayerArenaPanel.vue'
import RoomResultPanel from './components/RoomResultPanel.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import { t } from '@/shared/i18n/vi'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const roomStore = useRoomStore()
const { playSuccess, playError } = useRetroSfx()

const codeParam = computed(() => String(route.params.code ?? ''))
const nickname = ref(authStore.user?.username ?? authStore.user?.guestName ?? '')
const passcode = ref('')
const joinBusy = ref(false)
const joinError = ref<string | null>(null)
const initialLoading = ref(true)

const snap = computed(() => roomStore.activeRoom)
const room = computed(() => snap.value?.room ?? null)

async function loadCurrentRoom(): Promise<void> {
  initialLoading.value = true
  try {
    const s = await roomStore.fetchRoom(codeParam.value)
    if (s.currentMember && s.room.status === 'completed' && !roomStore.lastResult) {
      await roomStore.fetchResult(s.room.id, s.room.activeSessionId).catch(() => undefined)
    }
  } catch {
    // Error tracked cleanly in roomStore.errorMessage
  } finally {
    initialLoading.value = false
  }
}

onMounted(() => {
  void loadCurrentRoom()
})

watch(codeParam, () => {
  roomStore.disconnectSocket()
  void loadCurrentRoom()
})

watch(
  () => room.value?.status,
  async (nextStatus) => {
    if (nextStatus === 'completed' && room.value && !roomStore.lastResult) {
      await roomStore.fetchResult(room.value.id, room.value.activeSessionId).catch(() => undefined)
    }
  },
)

onBeforeUnmount(() => {
  roomStore.disconnectSocket()
})

async function handleJoinDirect(): Promise<void> {
  if (!room.value || joinBusy.value) return
  joinBusy.value = true
  joinError.value = null
  try {
    await roomStore.joinRoom({
      code: room.value.code,
      nickname: nickname.value.trim() || undefined,
      passcode: passcode.value.trim() || undefined,
    })
    playSuccess()
  } catch {
    playError()
    joinError.value = roomStore.errorMessage
  } finally {
    joinBusy.value = false
  }
}
</script>

<template>
  <section class="mx-auto max-w-6xl space-y-5">
    <Alert
      v-if="roomStore.kickedBanner"
      tone="danger"
      class="text-sm font-bold"
    >
      {{ roomStore.kickedBanner }}
      <template #actions>
        <RouterLink :to="ROUTE_PATHS.ROOM_DIRECTORY" class="cb-btn cb-btn-secondary min-h-10 text-xs">
          {{ t('room.result.backToDirectory') }}
        </RouterLink>
      </template>
    </Alert>

    <div v-if="initialLoading && !snap" class="cb-panel space-y-3 p-4" aria-hidden="true">
      <Skeleton width="35%" height="1rem" />
      <Skeleton width="90%" height="0.75rem" />
      <Skeleton width="80%" height="0.75rem" />
      <Skeleton width="65%" height="0.75rem" />
    </div>

    <div v-else-if="!snap && roomStore.errorMessage" role="alert" class="cb-dialog space-y-4 p-6 text-center">
      <p class="font-bold text-[var(--cb-danger-fg)]">{{ roomStore.errorMessage }}</p>
      <RouterLink :to="ROUTE_PATHS.ROOM_DIRECTORY" class="cb-btn cb-btn-info min-h-11">
        {{ t('room.result.backToDirectory') }}
      </RouterLink>
    </div>

    <div v-else-if="snap && !snap.currentMember" class="mx-auto max-w-md">
      <div class="cb-dialog space-y-4 p-6">
        <div class="flex items-center gap-3">
          <span
            class="flex h-11 w-11 shrink-0 items-center justify-center border-2 border-[var(--cb-warn-border)] bg-[var(--cb-bg-header)]"
          >
            <PixelIcon name="bolt" :size="24" />
          </span>
          <div>
            <h1 class="text-xl font-extrabold text-[var(--cb-text)]">
              {{ t('room.lobby.joinGateTitle', { code: snap.room.code }) }}
            </h1>
            <p class="text-xs text-[var(--cb-muted)]">
              {{ t('room.lobby.joinGateSubtitle', { quiz: snap.room.quizTitle, mode: t(`room.mode.${snap.room.mode}`) }) }}
            </p>
          </div>
        </div>

        <Alert v-if="joinError" tone="danger" class="text-sm font-medium">
          {{ joinError }}
        </Alert>

        <form class="space-y-3.5" @submit.prevent="handleJoinDirect">
          <div>
            <label for="gate-nick" class="mb-1 block text-xs font-bold text-[var(--cb-text)]">
              {{ t('room.directory.nicknameLabel') }}
            </label>
            <Input
              id="gate-nick"
              v-model="nickname"
              type="text"
              maxlength="50"
              :required="!authStore.isAuthenticated || authStore.isGuest"
              :placeholder="t('room.directory.nicknamePlaceholder')"
            />
          </div>

          <div v-if="snap.requiresPasscode || snap.room.hasPasscode">
            <label for="gate-pass" class="mb-1 block text-xs font-bold text-[var(--cb-text)]">
              <KeyRound class="mr-1 inline h-3.5 w-3.5" aria-hidden="true" />
              {{ t('room.directory.passcodeLabel') }}
            </label>
            <Input
              id="gate-pass"
              v-model="passcode"
              type="password"
              required
              maxlength="32"
            />
          </div>

          <Button type="submit" variant="warn" block :disabled="joinBusy" class="min-h-11">
            {{ joinBusy ? t('auth.guestLoading') : t('room.directory.joinSubmit') }}
          </Button>
        </form>
      </div>
    </div>

    <RoomLobbyPanel
      v-else-if="room && room.status === 'waiting'"
      @left="router.push(ROUTE_PATHS.ROOM_DIRECTORY)"
    />

    <MultiplayerArenaPanel
      v-else-if="room && room.status === 'playing'"
    />

    <RoomResultPanel
      v-else-if="room && room.status === 'completed' && roomStore.lastResult"
      :result="roomStore.lastResult"
    />
  </section>
</template>
