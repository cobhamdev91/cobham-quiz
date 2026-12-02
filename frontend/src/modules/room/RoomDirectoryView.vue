<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Globe, KeyRound, Lock, RefreshCw, Users, Wifi } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import { t } from '@/shared/i18n/vi'

const router = useRouter()
const authStore = useAuthStore()
const roomStore = useRoomStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()

const statusFilter = ref<'all' | 'waiting' | 'playing'>('all')
const joinCode = ref('')
const joinNickname = ref(authStore.user?.username ?? authStore.user?.guestName ?? '')
const joinPasscode = ref('')
const joinBusy = ref(false)
const joinError = ref<string | null>(null)

async function refreshDirectory(): Promise<void> {
  const status = statusFilter.value === 'all' ? '' : statusFilter.value
  await roomStore.fetchDirectory(status).catch(() => undefined)
}

onMounted(() => {
  void refreshDirectory()
})

function selectFilter(next: 'all' | 'waiting' | 'playing'): void {
  playSelect()
  statusFilter.value = next
  void refreshDirectory()
}

async function handleJoin(codeOverride?: string): Promise<void> {
  const code = (codeOverride ?? joinCode.value).trim().toUpperCase()
  if (!code || joinBusy.value) return
  joinBusy.value = true
  joinError.value = null
  try {
    const res = await roomStore.joinRoom({
      code,
      nickname: joinNickname.value.trim() || undefined,
      passcode: joinPasscode.value.trim() || undefined,
    })
    playSuccess()
    await router.push(`/rooms/${res.room.room.code}`)
  } catch {
    playError()
    joinError.value = roomStore.errorMessage
  } finally {
    joinBusy.value = false
  }
}
</script>

<template>
  <section class="mx-auto max-w-6xl space-y-6 px-4 py-8 sm:px-6">
    <div class="gba-dialog p-6">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex items-center gap-3">
          <span
            class="flex h-12 w-12 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#2563EB] text-white shadow-[2px_2px_0_#1E293B]"
          >
            <PixelIcon name="controller" size="md" />
          </span>
          <div>
            <h1 class="font-pixel text-3xl font-extrabold tracking-[0.02em] text-[#1E293B]">
              {{ t('room.directory.title') }}
            </h1>
            <p class="text-sm text-[#475569]">{{ t('room.directory.subtitle') }}</p>
          </div>
        </div>

        <button type="button" class="gba-btn gba-btn-secondary" @click="playNav(); refreshDirectory()">
          <RefreshCw class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.directory.refreshBtn') }}</span>
        </button>
      </div>
    </div>

    <div class="grid gap-6 lg:grid-cols-3">
      <div class="gba-panel h-fit p-5 lg:col-span-1">
        <h2 class="mb-4 flex items-center gap-2 font-pixel text-2xl font-bold text-[#1E293B]">
          <KeyRound class="h-5 w-5 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.directory.joinCardTitle') }}</span>
        </h2>

        <div v-if="joinError" role="alert" class="gba-alert-error mb-4 p-3 text-sm font-medium">
          {{ joinError }}
        </div>

        <form class="space-y-3.5" @submit.prevent="handleJoin()">
          <div>
            <label for="dir-code" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.directory.codeLabel') }}
            </label>
            <input
              id="dir-code"
              v-model="joinCode"
              type="text"
              required
              maxlength="10"
              :placeholder="t('room.directory.codePlaceholder')"
              class="gba-input font-pixel text-xl uppercase tracking-[0.12em] placeholder:font-sans placeholder:text-sm placeholder:normal-case placeholder:tracking-normal"
            />
          </div>

          <div>
            <label for="dir-nick" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.directory.nicknameLabel') }}
            </label>
            <input
              id="dir-nick"
              v-model="joinNickname"
              type="text"
              maxlength="50"
              :required="!authStore.isAuthenticated || authStore.isGuest"
              :placeholder="t('room.directory.nicknamePlaceholder')"
              class="gba-input"
            />
          </div>

          <div>
            <label for="dir-pass" class="mb-1 block text-xs font-bold text-[#1E293B]">
              {{ t('room.directory.passcodeLabel') }}
            </label>
            <input
              id="dir-pass"
              v-model="joinPasscode"
              type="password"
              maxlength="32"
              :placeholder="t('room.directory.passcodePlaceholder')"
              class="gba-input"
            />
          </div>

          <button type="submit" :disabled="joinBusy" class="gba-btn gba-btn-gold w-full">
            {{ joinBusy ? t('auth.guestLoading') : t('room.directory.joinSubmit') }}
          </button>
        </form>
      </div>

      <div class="space-y-4 lg:col-span-2">
        <div class="flex flex-wrap items-center gap-2">
          <button
            v-for="tab in (['all', 'waiting', 'playing'] as const)"
            :key="tab"
            type="button"
            class="gba-tab"
            :class="statusFilter === tab ? 'gba-tab-active' : 'gba-tab-inactive'"
            @click="selectFilter(tab)"
          >
            {{
              tab === 'all'
                ? t('room.directory.filterAll')
                : tab === 'waiting'
                  ? t('room.directory.filterWaiting')
                  : t('room.directory.filterPlaying')
            }}
          </button>
        </div>

        <div
          v-if="!roomStore.loading && roomStore.directory.items.length === 0"
          class="border-[3px] border-dashed border-[#1E293B] bg-[#FFFDF5] p-8 text-center text-sm text-[#475569]"
        >
          {{ t('room.directory.empty') }}
        </div>

        <div v-else class="grid gap-4 sm:grid-cols-2">
          <article
            v-for="item in roomStore.directory.items"
            :key="item.id"
            class="gba-panel flex flex-col justify-between p-4"
          >
            <div class="space-y-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="border-2 border-[#1E293B] bg-[#FEF9E7] px-2.5 py-0.5 font-pixel text-lg font-extrabold tracking-[0.08em] text-[#1E293B]">
                  {{ item.code }}
                </span>
                <span
                  class="gba-badge"
                  :class="item.status === 'waiting' ? 'gba-badge-emerald' : 'gba-badge-gold'"
                >
                  {{ t(`room.status.${item.status}`) }}
                </span>
              </div>

              <div>
                <h3 class="font-sans text-base font-bold text-[#1E293B]">{{ item.quizTitle }}</h3>
                <p class="mt-0.5 text-xs text-[#475569]">
                  {{ t('room.directory.hostName', { name: item.hostName }) }} · {{ t(`room.mode.${item.mode}`) }}
                </p>
              </div>

              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="gba-badge"
                  :class="item.networkMode === 'public' ? 'gba-badge-gold' : 'gba-badge-emerald'"
                >
                  <Globe v-if="item.networkMode === 'public'" class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                  <Wifi v-else class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                  <span>
                    {{
                      item.networkMode === 'public'
                        ? t('room.network.wanEnabledBadge')
                        : t('room.network.lanOnlyBadge')
                    }}
                  </span>
                </span>
                <span class="gba-badge gba-badge-neutral">
                  <Users class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('room.directory.playersCount', { count: item.memberCount, max: item.maxPlayers }) }}</span>
                </span>
                <span v-if="item.hasPasscode" class="gba-badge gba-badge-gold">
                  <Lock class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('room.directory.passcodeProtected') }}</span>
                </span>
                <span v-if="item.allowLateJoin" class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">
                  {{ t('room.directory.lateJoinAllowed') }}
                </span>
              </div>
            </div>

            <div class="mt-4 border-t-2 border-[#E7DEC0] pt-3">
              <button
                type="button"
                class="gba-btn gba-btn-primary w-full"
                @click="item.hasPasscode ? (joinCode = item.code) : handleJoin(item.code)"
              >
                {{ t('room.directory.joinSubmit') }}
              </button>
            </div>
          </article>
        </div>
      </div>
    </div>
  </section>
</template>
