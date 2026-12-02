<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import { KeyRound, ShieldAlert } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import RoomLobbyPanel from './components/RoomLobbyPanel.vue'
import MultiplayerArenaPanel from './components/MultiplayerArenaPanel.vue'
import RoomResultPanel from './components/RoomResultPanel.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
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
  <section class="mx-auto max-w-6xl space-y-5 px-4 py-8 sm:px-6">
    <div v-if="roomStore.kickedBanner" role="alert" class="gba-alert-error flex items-center justify-between gap-3 p-4 text-sm font-bold">
      <div class="flex items-center gap-2">
        <ShieldAlert class="h-5 w-5 shrink-0" />
        <span>{{ roomStore.kickedBanner }}</span>
      </div>
      <RouterLink to="/rooms" class="gba-btn gba-btn-secondary gba-btn-compact">
        {{ t('room.result.backToDirectory') }}
      </RouterLink>
    </div>

    <div v-if="initialLoading && !snap" class="gba-panel p-8 text-center font-pixel text-xl text-[#475569]">
      {{ t('room.arena.wsConnecting') }}
    </div>

    <div v-else-if="!snap && roomStore.errorMessage" role="alert" class="gba-dialog space-y-4 p-6 text-center">
      <p class="font-bold text-[#DC2626]">{{ roomStore.errorMessage }}</p>
      <RouterLink to="/rooms" class="gba-btn gba-btn-primary">
        {{ t('room.result.backToDirectory') }}
      </RouterLink>
    </div>

    <!-- Visitor arrives via QR/direct link before joining -->
    <div v-else-if="snap && !snap.currentMember" class="mx-auto max-w-md">
      <div class="gba-dialog space-y-4 p-6">
        <div class="flex items-center gap-3">
          <span class="flex h-11 w-11 items-center justify-center border-[3px] border-[#1E293B] bg-[#F59E0B]">
            <PixelIcon name="bolt" size="md" />
          </span>
          <div>
            <h1 class="font-pixel text-2xl font-extrabold text-[#1E293B]">
              {{ t('room.lobby.joinGateTitle', { code: snap.room.code }) }}
            </h1>
            <p class="text-xs text-[#475569]">
              {{ t('room.lobby.joinGateSubtitle', { quiz: snap.room.quizTitle, mode: t(`room.mode.${snap.room.mode}`) }) }}
            </p>
          </div>
        </div>

        <div v-if="joinError" role="alert" class="gba-alert-error p-3 text-sm font-medium">
          {{ joinError }}
        </div>

        <form class="space-y-3" @submit.prevent="handleJoinDirect">
          <div>
            <label for="gate-nick" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.directory.nicknameLabel') }}
            </label>
            <input
              id="gate-nick"
              v-model="nickname"
              type="text"
              maxlength="50"
              :required="!authStore.isAuthenticated || authStore.isGuest"
              :placeholder="t('room.directory.nicknamePlaceholder')"
              class="gba-input"
            />
          </div>

          <div v-if="snap.requiresPasscode || snap.room.hasPasscode">
            <label for="gate-pass" class="mb-1 block text-xs font-bold text-[#1E293B]">
              <KeyRound class="mr-1 inline h-3.5 w-3.5" />
              {{ t('room.directory.passcodeLabel') }}
            </label>
            <input
              id="gate-pass"
              v-model="passcode"
              type="password"
              required
              maxlength="32"
              class="gba-input"
            />
          </div>

          <button type="submit" :disabled="joinBusy" class="gba-btn gba-btn-gold w-full">
            {{ joinBusy ? t('auth.guestLoading') : t('room.directory.joinSubmit') }}
          </button>
        </form>
      </div>
    </div>

    <!-- Active Member Stage -->
    <RoomLobbyPanel
      v-else-if="room && room.status === 'waiting'"
      @left="router.push('/rooms')"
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
