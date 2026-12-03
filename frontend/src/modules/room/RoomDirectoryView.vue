<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Alert, Badge, Button, Card, EmptyState, Input, PixelIcon, Skeleton } from '@cobham/ui-vue'
import { Globe, KeyRound, Lock, RefreshCw, Users, Wifi } from 'lucide-vue-next'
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
            class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-info-border)] bg-[var(--cb-bg-header)] shadow-[2px_2px_0_var(--cb-border-lo)]"
          >
            <PixelIcon name="controller" :size="24" />
          </span>
          <div>
            <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-3xl">
              {{ t('room.directory.title') }}
            </h1>
            <p class="mt-0.5 text-sm text-[var(--cb-muted)]">{{ t('room.directory.subtitle') }}</p>
          </div>
        </div>

        <Button variant="secondary" class="min-h-11" @click="playNav(); refreshDirectory()">
          <RefreshCw class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.directory.refreshBtn') }}</span>
        </Button>
      </div>
    </header>

    <div class="grid gap-6 lg:grid-cols-3">
      <div class="cb-panel h-fit p-5 lg:sticky lg:top-0 lg:col-span-1">
        <h2 class="mb-4 flex items-center gap-2 text-lg font-extrabold text-[var(--cb-text)]">
          <KeyRound class="h-5 w-5 text-[var(--cb-warn-fg)]" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('room.directory.joinCardTitle') }}</span>
        </h2>

        <Alert v-if="joinError" tone="danger" class="mb-4 text-sm font-medium">
          {{ joinError }}
        </Alert>

        <form class="space-y-3.5" @submit.prevent="handleJoin()">
          <div>
            <label for="dir-code" class="mb-1 block text-xs font-bold text-[var(--cb-text)]">
              {{ t('room.directory.codeLabel') }}
            </label>
            <Input
              id="dir-code"
              v-model="joinCode"
              type="text"
              required
              maxlength="10"
              mono
              :placeholder="t('room.directory.codePlaceholder')"
              class="text-lg font-extrabold uppercase tracking-widest placeholder:font-sans placeholder:text-sm placeholder:font-normal placeholder:normal-case placeholder:tracking-normal"
            />
          </div>

          <div>
            <label for="dir-nick" class="mb-1 block text-xs font-bold text-[var(--cb-text)]">
              {{ t('room.directory.nicknameLabel') }}
            </label>
            <Input
              id="dir-nick"
              v-model="joinNickname"
              type="text"
              maxlength="50"
              :required="!authStore.isAuthenticated || authStore.isGuest"
              :placeholder="t('room.directory.nicknamePlaceholder')"
            />
          </div>

          <div>
            <label for="dir-pass" class="mb-1 block text-xs font-bold text-[var(--cb-text)]">
              {{ t('room.directory.passcodeLabel') }}
            </label>
            <Input
              id="dir-pass"
              v-model="joinPasscode"
              type="password"
              maxlength="32"
              :placeholder="t('room.directory.passcodePlaceholder')"
            />
          </div>

          <Button type="submit" variant="warn" block :disabled="joinBusy" class="min-h-11">
            {{ joinBusy ? t('auth.guestLoading') : t('room.directory.joinSubmit') }}
          </Button>
        </form>
      </div>

      <div class="space-y-4 lg:col-span-2">
        <div class="flex flex-wrap items-center gap-2">
          <button
            v-for="tab in (['all', 'waiting', 'playing'] as const)"
            :key="tab"
            type="button"
            class="cb-tab min-h-10"
            :class="statusFilter === tab ? 'cb-tab-active' : ''"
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

        <div v-if="roomStore.loading && roomStore.directory.items.length === 0" class="cb-panel space-y-3 p-4" aria-hidden="true">
          <Skeleton width="35%" height="1rem" />
          <Skeleton width="90%" height="0.75rem" />
          <Skeleton width="80%" height="0.75rem" />
          <Skeleton width="65%" height="0.75rem" />
        </div>

        <EmptyState
          v-else-if="roomStore.directory.items.length === 0"
          :title="t('room.directory.empty')"
          description=""
          icon="controller"
        />

        <div v-else class="grid gap-4 sm:grid-cols-2">
          <Card
            v-for="item in roomStore.directory.items"
            :key="item.id"
            flush
          >
            <div class="flex h-full flex-col justify-between p-4">
              <div class="space-y-2.5">
                <div class="flex items-center justify-between gap-2">
                  <span class="cb-panel-recessed cb-mono px-2.5 py-0.5 text-base font-extrabold tracking-widest text-[var(--cb-info-fg)]">
                    {{ item.code }}
                  </span>
                  <Badge :variant="item.status === 'waiting' ? 'primary' : 'warn'">
                    {{ t(`room.status.${item.status}`) }}
                  </Badge>
                </div>

                <div>
                  <h3 class="text-base font-extrabold text-[var(--cb-text)]">{{ item.quizTitle }}</h3>
                  <p class="mt-0.5 text-xs text-[var(--cb-muted)]">
                    {{ t('room.directory.hostName', { name: item.hostName }) }} · {{ t(`room.mode.${item.mode}`) }}
                  </p>
                </div>

                <div class="flex flex-wrap items-center gap-1.5">
                  <Badge :variant="item.networkMode === 'public' ? 'warn' : 'primary'">
                    <Globe v-if="item.networkMode === 'public'" class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                    <Wifi v-else class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                    <span>
                      {{
                        item.networkMode === 'public'
                          ? t('room.network.wanEnabledBadge')
                          : t('room.network.lanOnlyBadge')
                      }}
                    </span>
                  </Badge>
                  <Badge variant="neutral" class="cb-mono">
                    <Users class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                    <span>{{ t('room.directory.playersCount', { count: item.memberCount, max: item.maxPlayers }) }}</span>
                  </Badge>
                  <Badge v-if="item.hasPasscode" variant="warn">
                    <Lock class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
                    <span>{{ t('room.directory.passcodeProtected') }}</span>
                  </Badge>
                  <Badge v-if="item.allowLateJoin" variant="info">
                    {{ t('room.directory.lateJoinAllowed') }}
                  </Badge>
                </div>
              </div>

              <div class="mt-4 border-t-2 border-[var(--cb-border-steel)] pt-3">
                <Button
                  variant="primary"
                  block
                  class="min-h-11"
                  @click="item.hasPasscode ? (joinCode = item.code) : handleJoin(item.code)"
                >
                  {{ t('room.directory.joinSubmit') }}
                </Button>
              </div>
            </div>
          </Card>
        </div>
      </div>
    </div>
  </section>
</template>
