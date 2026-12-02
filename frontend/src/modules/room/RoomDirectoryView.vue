<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Globe, KeyRound, Lock, RefreshCw, Users, Wifi } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberEmptyState from '@/shared/components/CyberEmptyState.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { buildRoomPath } from '@/shared/constants/routes'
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
    await router.push(buildRoomPath(res.room.room.code))
  } catch {
    playError()
    joinError.value = roomStore.errorMessage
  } finally {
    joinBusy.value = false
  }
}
</script>

<template>
  <section class="space-y-6">
    <header class="cb-dialog p-5 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex items-center gap-3.5">
          <span
            class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-header)] shadow-[2px_2px_0_var(--cb-px-border-lo)]"
          >
            <PixelIcon name="controller" size="md" />
          </span>
          <div>
            <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-3xl">
              {{ t('room.directory.title') }}
            </h1>
            <p class="mt-0.5 text-sm text-[var(--cb-px-muted)]">{{ t('room.directory.subtitle') }}</p>
          </div>
        </div>

        <button type="button" class="cb-btn cb-btn-secondary min-h-11" @click="playNav(); refreshDirectory()">
          <RefreshCw class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.directory.refreshBtn') }}</span>
        </button>
      </div>
    </header>

    <div class="grid gap-6 lg:grid-cols-3">
      <div class="cb-panel h-fit p-5 lg:sticky lg:top-0 lg:col-span-1">
        <h2 class="mb-4 flex items-center gap-2 text-lg font-extrabold text-[var(--cb-px-text)]">
          <KeyRound class="h-5 w-5 text-[var(--cb-px-amber)]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.directory.joinCardTitle') }}</span>
        </h2>

        <div v-if="joinError" role="alert" class="cb-alert-error mb-4 p-3 text-sm font-medium">
          {{ joinError }}
        </div>

        <form class="space-y-3.5" @submit.prevent="handleJoin()">
          <div>
            <label for="dir-code" class="mb-1 block text-xs font-bold text-[var(--cb-px-text)]">
              {{ t('room.directory.codeLabel') }}
            </label>
            <input
              id="dir-code"
              v-model="joinCode"
              type="text"
              required
              maxlength="10"
              :placeholder="t('room.directory.codePlaceholder')"
              class="cb-input cb-hud text-lg font-extrabold uppercase tracking-widest placeholder:font-sans placeholder:text-sm placeholder:font-normal placeholder:normal-case placeholder:tracking-normal"
            />
          </div>

          <div>
            <label for="dir-nick" class="mb-1 block text-xs font-bold text-[var(--cb-px-text)]">
              {{ t('room.directory.nicknameLabel') }}
            </label>
            <input
              id="dir-nick"
              v-model="joinNickname"
              type="text"
              maxlength="50"
              :required="!authStore.isAuthenticated || authStore.isGuest"
              :placeholder="t('room.directory.nicknamePlaceholder')"
              class="cb-input"
            />
          </div>

          <div>
            <label for="dir-pass" class="mb-1 block text-xs font-bold text-[var(--cb-px-text)]">
              {{ t('room.directory.passcodeLabel') }}
            </label>
            <input
              id="dir-pass"
              v-model="joinPasscode"
              type="password"
              maxlength="32"
              :placeholder="t('room.directory.passcodePlaceholder')"
              class="cb-input"
            />
          </div>

          <button type="submit" :disabled="joinBusy" class="cb-btn cb-btn-amber min-h-11 w-full">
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
            class="cb-tab min-h-10"
            :class="statusFilter === tab ? 'cb-tab-active' : 'cb-tab-inactive'"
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

        <CyberSkeleton v-if="roomStore.loading && roomStore.directory.items.length === 0" :rows="4" />

        <CyberEmptyState
          v-else-if="roomStore.directory.items.length === 0"
          :title="t('room.directory.empty')"
          icon="controller"
        />

        <div v-else class="grid gap-4 sm:grid-cols-2">
          <article
            v-for="item in roomStore.directory.items"
            :key="item.id"
            class="cb-card flex flex-col justify-between p-4"
          >
            <div class="space-y-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="cb-panel-muted cb-hud px-2.5 py-0.5 text-base font-extrabold tracking-widest text-[var(--cb-px-cyan)]">
                  {{ item.code }}
                </span>
                <span
                  class="cb-badge"
                  :class="item.status === 'waiting' ? 'cb-badge-emerald' : 'cb-badge-amber'"
                >
                  {{ t(`room.status.${item.status}`) }}
                </span>
              </div>

              <div>
                <h3 class="text-base font-extrabold text-[var(--cb-px-text)]">{{ item.quizTitle }}</h3>
                <p class="mt-0.5 text-xs text-[var(--cb-px-muted)]">
                  {{ t('room.directory.hostName', { name: item.hostName }) }} · {{ t(`room.mode.${item.mode}`) }}
                </p>
              </div>

              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="cb-badge"
                  :class="item.networkMode === 'public' ? 'cb-badge-amber' : 'cb-badge-emerald'"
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
                <span class="cb-badge cb-badge-neutral cb-hud">
                  <Users class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('room.directory.playersCount', { count: item.memberCount, max: item.maxPlayers }) }}</span>
                </span>
                <span v-if="item.hasPasscode" class="cb-badge cb-badge-amber">
                  <Lock class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                  <span>{{ t('room.directory.passcodeProtected') }}</span>
                </span>
                <span v-if="item.allowLateJoin" class="cb-badge cb-badge-cyan">
                  {{ t('room.directory.lateJoinAllowed') }}
                </span>
              </div>
            </div>

            <div class="mt-4 border-t-2 border-[var(--cb-px-border-steel)] pt-3">
              <button
                type="button"
                class="cb-btn cb-btn-primary min-h-11 w-full"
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
